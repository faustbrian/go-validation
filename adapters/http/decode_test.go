package validationhttp_test

import (
	"errors"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/iotest"

	validation "github.com/faustbrian/go-validation/v3"
	validationhttp "github.com/faustbrian/go-validation/v3/adapters/http"
	"github.com/faustbrian/go-validation/v3/rules"
	"github.com/faustbrian/go-validation/v3/structplan"
	"github.com/faustbrian/go-validation/v3/validationtext"
)

type signup struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Tags  struct {
		Team string `json:"team"`
	} `json:"tags"`
}

func signupPlan(t *testing.T) *structplan.Plan[signup] {
	t.Helper()
	builder := structplan.New[signup](validation.DefaultLimits())
	if err := structplan.Add(builder, "name", func(value signup) string { return value.Name },
		rules.RuneLength(2, 20)); err != nil {
		t.Fatal(err)
	}
	if err := structplan.Add(builder, "email", func(value signup) string { return value.Email },
		rules.Email()); err != nil {
		t.Fatal(err)
	}
	plan, err := builder.Compile()
	if err != nil {
		t.Fatal(err)
	}
	return plan
}

func jsonRequest(t *testing.T, body io.Reader) *http.Request {
	t.Helper()
	return httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/signup", body)
}

func TestDecodeJSONReturnsValidValue(t *testing.T) {
	t.Parallel()

	value, report, err := validationhttp.DecodeJSON(
		jsonRequest(t, strings.NewReader(`{"name":"Ada","email":"ada@example.com","tags":{"team":"core"}}`)),
		signupPlan(t), validationhttp.DecodeOptions{})
	if err != nil || !report.Empty() {
		t.Fatalf("DecodeJSON() report = %v, error = %v", report, err)
	}
	if value.Name != "Ada" || value.Email != "ada@example.com" || value.Tags.Team != "core" {
		t.Fatalf("DecodeJSON() value = %#v", value)
	}
}

func TestDecodeJSONReturnsValidationFailureWithReport(t *testing.T) {
	t.Parallel()

	value, report, err := validationhttp.DecodeJSON(
		jsonRequest(t, strings.NewReader(`{"name":"A","email":"nope"}`)),
		signupPlan(t), validationhttp.DecodeOptions{})
	var invalid *validation.InvalidError
	if !errors.As(err, &invalid) || !errors.Is(err, validation.ErrInvalid) {
		t.Fatalf("DecodeJSON() error = %v, want *validation.InvalidError", err)
	}
	if !report.HasCode("rune_length") || !report.HasCode("email") || value.Name != "A" {
		t.Fatalf("DecodeJSON() value = %#v, report = %v", value, report)
	}
	var decodeError *validationhttp.DecodeError
	if errors.As(err, &decodeError) {
		t.Fatal("validation failure reported as a decode failure")
	}
}

func TestDecodeJSONRejectsBodyFailuresWithTypedErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		body     io.Reader
		maxBytes int64
		want     error
		status   int
	}{
		{"oversized", strings.NewReader(`{"name":"Ada"}`), 13, validationhttp.ErrBodyTooLarge, http.StatusRequestEntityTooLarge},
		{"unknown field", strings.NewReader(`{"name":"Ada","admin":true}`), 0, validationhttp.ErrUnknownField, http.StatusBadRequest},
		{"nested unknown field", strings.NewReader(`{"tags":{"team":"x","role":"y"}}`), 0, validationhttp.ErrUnknownField, http.StatusBadRequest},
		{"empty", strings.NewReader(""), 0, validationhttp.ErrEmptyBody, http.StatusBadRequest},
		{"whitespace only", strings.NewReader(" \n"), 0, validationhttp.ErrEmptyBody, http.StatusBadRequest},
		{"no body", http.NoBody, 0, validationhttp.ErrEmptyBody, http.StatusBadRequest},
		{"syntax", strings.NewReader(`{"name":`), 0, validationhttp.ErrMalformedBody, http.StatusBadRequest},
		{"wrong type", strings.NewReader(`{"name":42}`), 0, validationhttp.ErrMalformedBody, http.StatusBadRequest},
		{"trailing value", strings.NewReader(`{"name":"Ada"} {}`), 0, validationhttp.ErrTrailingData, http.StatusBadRequest},
		{"trailing garbage", strings.NewReader(`{"name":"Ada"}x`), 0, validationhttp.ErrTrailingData, http.StatusBadRequest},
		{"read failure", iotest.ErrReader(errors.New("connection reset")), 0, validationhttp.ErrReadBody, http.StatusBadRequest},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			value, report, err := validationhttp.DecodeJSON(jsonRequest(t, test.body),
				signupPlan(t), validationhttp.DecodeOptions{MaxBytes: test.maxBytes})
			var decodeError *validationhttp.DecodeError
			if !errors.As(err, &decodeError) || !errors.Is(err, test.want) {
				t.Fatalf("DecodeJSON() error = %v, want *DecodeError wrapping %v", err, test.want)
			}
			if decodeError.Status() != test.status {
				t.Errorf("Status() = %d, want %d", decodeError.Status(), test.status)
			}
			if err.Error() != test.want.Error() {
				t.Errorf("Error() = %q, want the fixed kind text %q", err.Error(), test.want.Error())
			}
			if value != (signup{}) || !report.Empty() {
				t.Errorf("DecodeJSON() value = %#v, report = %v, want zero value and empty report", value, report)
			}
		})
	}
}

func TestDecodeJSONAcceptsBodyAtExactlyMaxBytes(t *testing.T) {
	t.Parallel()

	body := `{"name":"Ada","email":"ada@example.com"}`
	_, _, err := validationhttp.DecodeJSON(jsonRequest(t, strings.NewReader(body)),
		signupPlan(t), validationhttp.DecodeOptions{MaxBytes: int64(len(body))})
	if err != nil {
		t.Fatalf("DecodeJSON(body of exactly MaxBytes) error = %v", err)
	}
}

func TestDecodeJSONDefaultBoundRejectsOversizedBodies(t *testing.T) {
	t.Parallel()

	body := `{"name":"` + strings.Repeat("a", int(validationhttp.DefaultMaxBodyBytes)) + `"}`
	_, _, err := validationhttp.DecodeJSON(jsonRequest(t, strings.NewReader(body)),
		signupPlan(t), validationhttp.DecodeOptions{})
	if !errors.Is(err, validationhttp.ErrBodyTooLarge) {
		t.Fatalf("DecodeJSON(over default bound) error = %v, want ErrBodyTooLarge", err)
	}
}

func TestDecodeJSONRejectsInvalidArgumentsBeforeReading(t *testing.T) {
	t.Parallel()

	plan := signupPlan(t)
	tests := []struct {
		name    string
		request func() (*http.Request, *countingReader)
		plan    validation.Validator[signup]
		options validationhttp.DecodeOptions
	}{
		{"nil request", func() (*http.Request, *countingReader) { return nil, &countingReader{} }, plan, validationhttp.DecodeOptions{}},
		{"nil plan", func() (*http.Request, *countingReader) {
			reader := &countingReader{}
			return jsonRequest(t, reader), reader
		}, nil, validationhttp.DecodeOptions{}},
		{"negative MaxBytes", func() (*http.Request, *countingReader) {
			reader := &countingReader{}
			return jsonRequest(t, reader), reader
		}, plan, validationhttp.DecodeOptions{MaxBytes: -1}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			request, reader := test.request()
			_, _, err := validationhttp.DecodeJSON(request, test.plan, test.options)
			if !errors.Is(err, validationhttp.ErrInvalidDecode) {
				t.Fatalf("DecodeJSON() error = %v, want ErrInvalidDecode", err)
			}
			if reader.reads != 0 {
				t.Fatalf("DecodeJSON() read the body %d times before rejecting arguments", reader.reads)
			}
		})
	}
}

func TestDecodeJSONContainsPlanPanics(t *testing.T) {
	t.Parallel()

	plan := validation.Validator[signup](panickingValidator{})
	_, report, err := validationhttp.DecodeJSON(jsonRequest(t, strings.NewReader(`{}`)),
		plan, validationhttp.DecodeOptions{})
	if !errors.Is(err, validation.ErrInvalid) || !report.HasCode("validator_panic") {
		t.Fatalf("DecodeJSON(panicking plan) report = %v, error = %v", report, err)
	}
}

func TestFromReportWithOptionsSetsTypeAndCatalogMessages(t *testing.T) {
	t.Parallel()

	_, report, _ := validationhttp.DecodeJSON(
		jsonRequest(t, strings.NewReader(`{"name":"A","email":"ada@example.com"}`)),
		signupPlan(t), validationhttp.DecodeOptions{})
	problem := validationhttp.FromReportWithOptions(report, validationhttp.ProblemOptions{
		Catalog: validationtext.English(),
	})
	if problem.Type != "about:blank" || problem.Title != "Unprocessable Content" ||
		problem.Status != http.StatusUnprocessableEntity {
		t.Fatalf("problem = %#v", problem)
	}
	if len(problem.Errors) != 1 || problem.Errors[0].Code != "rune_length" ||
		problem.Errors[0].Message != "This field must be between 2 and 20 characters long." {
		t.Fatalf("problem errors = %#v", problem.Errors)
	}

	custom := validationhttp.FromReportWithOptions(report,
		validationhttp.ProblemOptions{Type: "https://example.com/problems/validation"})
	if custom.Type != "https://example.com/problems/validation" || custom.Title != "Validation failed" ||
		custom.Errors[0].Message != "" {
		t.Fatalf("problem without catalog = %#v", custom)
	}
	warnings := validation.NewReport(validation.DefaultLimits()).Add(
		validation.NewViolation(validation.RootPath(), "deprecated_field", validation.Warning, nil, nil))
	if problem := validationhttp.FromReportWithOptions(warnings, validationhttp.ProblemOptions{}); problem.Status != http.StatusOK ||
		problem.Title != "OK" || problem.Errors[0].Message != "" {
		t.Fatalf("warning problem = %#v", problem)
	}
	if legacy := validationhttp.FromReport(report); legacy.Type != "https://validation.invalid/problem" {
		t.Fatalf("FromReport type = %q, want the unchanged legacy default", legacy.Type)
	}
}

type countingReader struct{ reads int }

func (reader *countingReader) Read([]byte) (int, error) {
	reader.reads++
	return 0, io.EOF
}

type panickingValidator struct{}

func (panickingValidator) Validate(validation.Context, signup) validation.Report {
	panic("plan failure")
}

func TestDecodeJSONAcceptsTheLargestMaxBytes(t *testing.T) {
	t.Parallel()

	value, _, err := validationhttp.DecodeJSON(
		jsonRequest(t, strings.NewReader(`{"name":"Ada","email":"ada@example.com"}`)),
		signupPlan(t), validationhttp.DecodeOptions{MaxBytes: math.MaxInt64})
	if err != nil || value.Name != "Ada" {
		t.Fatalf("DecodeJSON(MaxBytes=MaxInt64) = %#v, %v, want the decoded body", value, err)
	}
}

func TestDecodeJSONMapsAnUpstreamMaxBytesReaderTo413(t *testing.T) {
	t.Parallel()

	request := jsonRequest(t, strings.NewReader(`{"name":"Ada","email":"ada@example.com"}`))
	request.Body = http.MaxBytesReader(httptest.NewRecorder(), request.Body, 8)
	_, _, err := validationhttp.DecodeJSON(request, signupPlan(t), validationhttp.DecodeOptions{})
	var decodeError *validationhttp.DecodeError
	if !errors.As(err, &decodeError) || !errors.Is(err, validationhttp.ErrBodyTooLarge) ||
		decodeError.Status() != http.StatusRequestEntityTooLarge {
		t.Fatalf("DecodeJSON(upstream MaxBytesReader) error = %v, want 413 ErrBodyTooLarge", err)
	}

	// The probe byte past our own bound also meets the upstream limit.
	exact := jsonRequest(t, strings.NewReader(`{"name":"Ada"}x`))
	exact.Body = http.MaxBytesReader(httptest.NewRecorder(), exact.Body, 14)
	_, _, err = validationhttp.DecodeJSON(exact, signupPlan(t), validationhttp.DecodeOptions{MaxBytes: 14})
	if !errors.Is(err, validationhttp.ErrBodyTooLarge) {
		t.Fatalf("DecodeJSON(probe meets upstream limit) error = %v, want ErrBodyTooLarge", err)
	}
}

func TestDecodeJSONRequireJSONRejectsOtherMediaTypesBeforeReading(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		contentType string
		accepted    bool
	}{
		{"application/json", true},
		{"application/json; charset=utf-8", true},
		{"application/problem+json", true},
		{"APPLICATION/JSON", true},
		{"", false},
		{"text/plain", false},
		{"application/x-www-form-urlencoded", false},
		{"multipart/form-data; boundary=x", false},
		{"application/jsonx", false},
		{"text/+json", false},
		{"application/json; =broken", false},
	} {
		reader := &countingReader{}
		request := jsonRequest(t, reader)
		if test.accepted {
			request = jsonRequest(t, strings.NewReader(`{"name":"Ada","email":"ada@example.com"}`))
		}
		request.Header.Set("Content-Type", test.contentType)
		_, _, err := validationhttp.DecodeJSON(request, signupPlan(t),
			validationhttp.DecodeOptions{RequireJSON: true})
		if test.accepted {
			if err != nil {
				t.Errorf("Content-Type %q: error = %v, want accepted", test.contentType, err)
			}
			continue
		}
		var decodeError *validationhttp.DecodeError
		if !errors.As(err, &decodeError) || !errors.Is(err, validationhttp.ErrUnsupportedMediaType) ||
			decodeError.Status() != http.StatusUnsupportedMediaType {
			t.Errorf("Content-Type %q: error = %v, want 415 ErrUnsupportedMediaType", test.contentType, err)
		}
		if reader.reads != 0 {
			t.Errorf("Content-Type %q: body read before the media type was rejected", test.contentType)
		}
	}

	// Without RequireJSON the media type is not checked.
	request := jsonRequest(t, strings.NewReader(`{"name":"Ada","email":"ada@example.com"}`))
	request.Header.Set("Content-Type", "text/plain")
	if _, _, err := validationhttp.DecodeJSON(request, signupPlan(t), validationhttp.DecodeOptions{}); err != nil {
		t.Fatalf("DecodeJSON(text/plain, RequireJSON off) error = %v", err)
	}
}

func TestZeroDecodeErrorIsSafeToReport(t *testing.T) {
	t.Parallel()

	var zero validationhttp.DecodeError
	if zero.Error() != "request body decode failed" || zero.Status() != http.StatusBadRequest || zero.Unwrap() != nil {
		t.Fatalf("zero DecodeError = %q, %d, %v", zero.Error(), zero.Status(), zero.Unwrap())
	}
}

func TestFromReportWithOptionsEscapesHostileCatalogParameters(t *testing.T) {
	t.Parallel()

	ctx, err := validation.NewContext(validation.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	hostile := `<script>alert("x")</script>&`
	report := rules.FieldsEqual(hostile, "confirmation",
		func(pair [2]string) string { return pair[0] },
		func(pair [2]string) string { return pair[1] }).Validate(ctx, [2]string{"a", "b"})
	problem := validationhttp.FromReportWithOptions(report,
		validationhttp.ProblemOptions{Catalog: validationtext.English()})
	if len(problem.Errors) != 1 {
		t.Fatalf("problem errors = %#v", problem.Errors)
	}
	message := problem.Errors[0].Message
	want := "This field must match &lt;script&gt;alert(&#34;x&#34;)&lt;/script&gt;&amp;."
	if message != want {
		t.Fatalf("Message = %q, want %q", message, want)
	}
	recorder := httptest.NewRecorder()
	if err := validationhttp.WriteProblem(recorder, problem); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(recorder.Body.String(), "<script>") {
		t.Fatalf("response contains unescaped markup: %s", recorder.Body.String())
	}
}
