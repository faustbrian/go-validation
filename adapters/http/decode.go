package validationhttp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"

	validation "github.com/faustbrian/go-validation/v3"
)

// DefaultMaxBodyBytes is the body bound DecodeJSON uses when
// DecodeOptions.MaxBytes is zero.
const DefaultMaxBodyBytes int64 = 1 << 20

var (
	// ErrBodyTooLarge marks a request body longer than the decode bound.
	ErrBodyTooLarge = errors.New("request body too large")
	// ErrEmptyBody marks a request without a JSON value.
	ErrEmptyBody = errors.New("request body empty")
	// ErrMalformedBody marks invalid JSON or JSON that does not fit the target type.
	ErrMalformedBody = errors.New("request body malformed")
	// ErrUnknownField marks a JSON object member the target type does not declare.
	ErrUnknownField = errors.New("request body has unknown field")
	// ErrTrailingData marks data after the first JSON value.
	ErrTrailingData = errors.New("request body has trailing data")
	// ErrReadBody marks a failure reading the request body itself.
	ErrReadBody = errors.New("request body unreadable")
	// ErrUnsupportedMediaType marks a non-JSON Content-Type when
	// DecodeOptions.RequireJSON is set.
	ErrUnsupportedMediaType = errors.New("request body media type unsupported")
	// ErrInvalidDecode marks a nil request, nil plan or negative MaxBytes.
	ErrInvalidDecode = errors.New("invalid decode arguments")
)

// DecodeOptions configures DecodeJSON.
type DecodeOptions struct {
	// MaxBytes bounds the body read; zero selects DefaultMaxBodyBytes and a
	// negative value is rejected.
	MaxBytes int64
	// Context supplies validation limits, locale and path; the zero Context
	// uses default limits.
	Context validation.Context
	// RequireJSON rejects, before reading, a request whose Content-Type is not
	// application/json or an application/*+json type, with a 415 DecodeError.
	// Without it, a cookie-authenticated handler needs separate CSRF
	// protection: a cross-site form can post a JSON body as text/plain.
	RequireJSON bool
}

// DecodeError is a typed body failure from DecodeJSON. Its message is fixed
// per kind and never contains request content; Unwrap returns the kind
// sentinel, such as ErrBodyTooLarge or ErrUnknownField.
type DecodeError struct {
	kind error
}

// decodeFailed is the text of a DecodeError built without a kind.
const decodeFailed = "request body decode failed"

// Error returns the fixed kind text, or a generic text for a zero DecodeError.
func (err *DecodeError) Error() string {
	if err.kind == nil {
		return decodeFailed
	}
	return err.kind.Error()
}

// Unwrap returns the kind sentinel for errors.Is.
func (err *DecodeError) Unwrap() error { return err.kind }

// Status returns 413 for an oversized body, 415 for a rejected media type and
// 400 for other body failures, including a zero DecodeError.
func (err *DecodeError) Status() int {
	switch {
	case errors.Is(err.kind, ErrBodyTooLarge):
		return http.StatusRequestEntityTooLarge
	case errors.Is(err.kind, ErrUnsupportedMediaType):
		return http.StatusUnsupportedMediaType
	default:
		return http.StatusBadRequest
	}
}

// DecodeJSON reads at most MaxBytes of the request body, decodes exactly one
// JSON value into T with unknown object fields rejected, and validates it with
// the caller's compiled plan, panic-contained. It reflects only through
// encoding/json; there is no registry or binding beyond plan.
//
// A body failure returns the zero T, an empty report and a *DecodeError. A
// decoded value returns T, the plan's report and report.Err(), so a nil error
// is complete success and a non-nil one is a *validation.InvalidError or
// *validation.ContextError carrying the report for FromReport. Invalid
// arguments return an error wrapping ErrInvalidDecode before reading. The body
// is read but not closed; the server owns closing it. An upstream
// http.MaxBytesReader limit is reported as ErrBodyTooLarge.
func DecodeJSON[T any](request *http.Request, plan validation.Validator[T],
	options DecodeOptions,
) (T, validation.Report, error) {
	var value T
	empty := validation.NewReport(options.Context.Limits())
	switch {
	case request == nil:
		return value, empty, fmt.Errorf("%w: nil request", ErrInvalidDecode)
	case plan == nil:
		return value, empty, fmt.Errorf("%w: nil plan", ErrInvalidDecode)
	case options.MaxBytes < 0:
		return value, empty, fmt.Errorf("%w: negative MaxBytes", ErrInvalidDecode)
	}
	maximum := options.MaxBytes
	if maximum == 0 {
		maximum = DefaultMaxBodyBytes
	}
	if options.RequireJSON && !jsonMediaType(request.Header.Get("Content-Type")) {
		return value, empty, &DecodeError{kind: ErrUnsupportedMediaType}
	}
	if err := decodeBody(request.Body, maximum, &value); err != nil {
		var zero T
		return zero, empty, err
	}
	report := validation.IsolatePanics(plan).Validate(options.Context, value)
	return value, report, report.Err()
}

func decodeBody(body io.Reader, maximum int64, target any) error {
	if body == nil || body == http.NoBody {
		return &DecodeError{kind: ErrEmptyBody}
	}
	// Read maximum bytes, then probe for one more, so a maximum of
	// math.MaxInt64 cannot overflow the limit.
	data, err := io.ReadAll(io.LimitReader(body, maximum))
	if err != nil {
		return &DecodeError{kind: readErrorKind(err)}
	}
	var probe [1]byte
	switch count, err := io.ReadFull(body, probe[:]); {
	case count > 0:
		return &DecodeError{kind: ErrBodyTooLarge}
	case err != nil && !errors.Is(err, io.EOF):
		return &DecodeError{kind: readErrorKind(err)}
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return &DecodeError{kind: classifyDecodeError(err)}
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return &DecodeError{kind: ErrTrailingData}
	}
	return nil
}

// readErrorKind reports an upstream http.MaxBytesReader limit as an oversized
// body and every other read failure as unreadable.
func readErrorKind(err error) error {
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return ErrBodyTooLarge
	}
	return ErrReadBody
}

// jsonMediaType accepts application/json and application/*+json, with any
// parameters.
func jsonMediaType(contentType string) bool {
	mediaType, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		return false
	}
	return mediaType == "application/json" ||
		strings.HasPrefix(mediaType, "application/") && strings.HasSuffix(mediaType, "+json")
}

// unknownFieldPrefix starts the untyped error encoding/json returns for a
// member rejected by DisallowUnknownFields; the package exports no type for it.
const unknownFieldPrefix = "json: unknown field "

func classifyDecodeError(err error) error {
	switch {
	case errors.Is(err, io.EOF):
		return ErrEmptyBody
	case strings.HasPrefix(err.Error(), unknownFieldPrefix):
		return ErrUnknownField
	default:
		return ErrMalformedBody
	}
}
