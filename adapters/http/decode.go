package validationhttp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
}

// DecodeError is a typed body failure from DecodeJSON. Its message is fixed
// per kind and never contains request content; Unwrap returns the kind
// sentinel, such as ErrBodyTooLarge or ErrUnknownField.
type DecodeError struct {
	kind error
}

// Error returns the fixed kind text.
func (err *DecodeError) Error() string { return err.kind.Error() }

// Unwrap returns the kind sentinel for errors.Is.
func (err *DecodeError) Unwrap() error { return err.kind }

// Status returns 413 for an oversized body and 400 for other body failures.
func (err *DecodeError) Status() int {
	if errors.Is(err.kind, ErrBodyTooLarge) {
		return http.StatusRequestEntityTooLarge
	}
	return http.StatusBadRequest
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
// is read but not closed; the server owns closing it.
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
	data, err := io.ReadAll(io.LimitReader(body, maximum+1))
	if err != nil {
		return &DecodeError{kind: ErrReadBody}
	}
	if int64(len(data)) > maximum {
		return &DecodeError{kind: ErrBodyTooLarge}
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
