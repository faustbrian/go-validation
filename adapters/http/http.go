// Package validationhttp provides router-neutral HTTP report projection and a
// bounded decode-and-validate helper.
//
// A handler decodes and validates a JSON body in one call with a plan
// compiled once at startup, then maps the typed failures to responses. Build
// the plan with structplan.New and structplan.Add, naming each field after its
// JSON member so finding paths match the body; tag plans report Go field
// names instead:
//
//	// At startup: structplan.Add(builder, "email", emailOf, rules.Email()),
//	// one Add per JSON member, then plan, err := builder.Compile().
//
//	func signup(writer http.ResponseWriter, request *http.Request) {
//		value, report, err := validationhttp.DecodeJSON(request, plan,
//			validationhttp.DecodeOptions{MaxBytes: 64 << 10, RequireJSON: true})
//		var decodeError *validationhttp.DecodeError
//		switch {
//		case errors.As(err, &decodeError):
//			http.Error(writer, decodeError.Error(), decodeError.Status())
//			return
//		case err != nil:
//			_ = validationhttp.WriteProblem(writer, validationhttp.FromReportWithOptions(
//				report, validationhttp.ProblemOptions{Catalog: validationtext.English()}))
//			return
//		}
//		// value is decoded and valid.
//	}
//
// DecodeJSON rejects oversized bodies, unknown fields, malformed JSON and
// trailing data with a *DecodeError before validation runs. Without
// RequireJSON it does not check the Content-Type, so a cookie-authenticated
// handler then needs separate CSRF protection. A context-terminal
// report also returns a non-nil error; route it before projecting when the
// application distinguishes cancellation.
package validationhttp

import (
	"encoding/json"
	"fmt"
	"net/http"

	validation "github.com/faustbrian/go-validation/v3"
	"github.com/faustbrian/go-validation/v3/validationtext"
)

// Problem is RFC 9457-inspired, with package extensions; it is not complete.
type Problem struct {
	// Type is an application-overridable problem URI; FromReport uses the package fixed type.
	Type string `json:"type"`
	// Title is mutable public prose; FromReport selects warnings or failure text.
	Title string `json:"title"`
	// Status is the projected 200/422 status; WriteProblem accepts manually supplied statuses only within 100..999.
	Status int `json:"status"`
	// Errors is a detached ordered finding slice; causes/terminal context are not included.
	Errors []Error `json:"errors"`
	// Truncated reports whether findings were omitted by MaxViolations.
	Truncated bool `json:"truncated,omitempty"`
}

// Error is one safe HTTP validation finding.
type Error struct {
	// Path is the human display path, which may contain application names.
	Path string `json:"path"`
	// Code is the stable machine identity.
	Code string `json:"code"`
	// Parameters is a defensive copy of application-asserted public-safe rule parameters.
	Parameters map[string]string `json:"parameters,omitempty"`
	// Severity is error or warning from the source finding.
	Severity string `json:"severity"`
	// Message is HTML-escaped catalog prose, set only by FromReportWithOptions
	// with a Catalog that has text for the finding.
	Message string `json:"message,omitempty"`
}

// DefaultProblemType is the RFC 9457 type FromReportWithOptions uses when
// ProblemOptions.Type is empty. FromReport keeps its fixed legacy type.
const DefaultProblemType = "about:blank"

// ProblemOptions configures FromReportWithOptions.
type ProblemOptions struct {
	// Type is the problem type URI; empty selects DefaultProblemType.
	Type string
	// Catalog supplies Error.Message through validationtext.Messages; nil
	// leaves every Message empty. validationtext.English covers every
	// built-in rule code.
	Catalog validationtext.Catalog
	// Context supplies the catalog locale and text limits; the zero Context
	// uses default limits and an empty locale.
	Context validation.Context
}

// FromReport projects validation findings into an unprocessable-content
// problem. Applications must route context termination before calling it.
func FromReport(report validation.Report) Problem {
	violations := report.Violations()
	errors := make([]Error, 0, len(violations))
	for _, violation := range violations {
		errors = append(errors, Error{Path: violation.Path().String(),
			Code: violation.Code(), Parameters: violation.Parameters(),
			Severity: severity(violation.Severity())})
	}
	status := http.StatusOK
	title := "Validation warnings"
	if report.HasErrors() {
		status = http.StatusUnprocessableEntity
		title = "Validation failed"
	}
	return Problem{Type: "https://validation.invalid/problem", Title: title,
		Status: status, Errors: errors, Truncated: report.Truncated()}
}

// FromReportWithOptions projects like FromReport, with a configurable problem
// type defaulting to about:blank and optional per-finding catalog messages.
// With the about:blank type the title is the RFC 9110 status phrase, OK or
// Unprocessable Content, as RFC 9457 Section 4.2.1 recommends; another type
// keeps FromReport's titles.
// Catalog lookups run synchronously with validationtext's panic containment
// and text checks; codes, paths and parameters are unchanged.
func FromReportWithOptions(report validation.Report, options ProblemOptions) Problem {
	problem := FromReport(report)
	problem.Type = options.Type
	if problem.Type == "" {
		problem.Type = DefaultProblemType
	}
	if problem.Type == DefaultProblemType {
		// RFC 9457 Section 4.2.1: an about:blank title is the status phrase.
		problem.Title = statusPhrase(problem.Status)
	}
	if options.Catalog != nil {
		messages := validationtext.Messages(options.Context, report, options.Catalog)
		for index := range problem.Errors {
			problem.Errors[index].Message = messages[index].Text
		}
	}
	return problem
}

// statusPhrase returns the RFC 9110 reason phrase for the two statuses
// FromReport produces.
func statusPhrase(status int) string {
	if status == http.StatusUnprocessableEntity {
		return "Unprocessable Content"
	}
	return "OK"
}

func severity(value validation.Severity) string {
	if value == validation.Warning {
		return "warning"
	}
	return "error"
}

// WriteProblem writes caller-owned problem data without routing or binding.
// Invalid status rejects before touching writer. For valid status it sets the
// content type and writes headers before encoding; failure can leave a partial
// response. Writer/encoder panics are not contained; encoder errors are returned
// unchanged.
// Nil writer rejects only through ordinary Go panic, not a typed check.
func WriteProblem(writer http.ResponseWriter, problem Problem) error {
	if problem.Status < 100 || problem.Status > 999 {
		return fmt.Errorf("%w: HTTP problem status", validation.ErrInvalidViolation)
	}
	writer.Header().Set("Content-Type", "application/problem+json")
	writer.WriteHeader(problem.Status)
	return json.NewEncoder(writer).Encode(problem)
}

// Hook is a transport integration seam that does not own routing or binding.
type Hook[T any] func(*http.Request, T) validation.Report

// Validate borrows request/value and invokes the hook synchronously with core
// panic containment/default validation limits. Nil hooks produce panic findings;
// nil requests are forwarded. Mutation, request-body ownership, cancellation
// handling and latency remain application obligations; no body is read/closed.
func (hook Hook[T]) Validate(request *http.Request, value T) validation.Report {
	return validation.ValidatorFunc[T](func(_ validation.Context, value T) validation.Report {
		return hook(request, value)
	}).Validate(validation.Context{}, value)
}
