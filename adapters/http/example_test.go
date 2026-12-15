package validationhttp_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"

	validation "github.com/faustbrian/go-validation/v3"
	validationhttp "github.com/faustbrian/go-validation/v3/adapters/http"
	"github.com/faustbrian/go-validation/v3/rules"
	"github.com/faustbrian/go-validation/v3/structplan"
	"github.com/faustbrian/go-validation/v3/validationtext"
)

type Signup struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// exampleSignupPlan names each field after its JSON member, so finding paths match
// the request body. Tag plans report Go field names instead.
func exampleSignupPlan() *structplan.Plan[Signup] {
	builder := structplan.New[Signup](validation.DefaultLimits())
	if err := structplan.Add(builder, "name", func(value Signup) string { return value.Name },
		rules.RuneLength(2, 20)); err != nil {
		panic(err)
	}
	if err := structplan.Add(builder, "email", func(value Signup) string { return value.Email },
		rules.Email()); err != nil {
		panic(err)
	}
	plan, err := builder.Compile()
	if err != nil {
		panic(err)
	}
	return plan
}

func ExampleDecodeJSON() {
	plan := exampleSignupPlan()
	handler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		value, report, err := validationhttp.DecodeJSON(request, plan,
			validationhttp.DecodeOptions{MaxBytes: 64 << 10, RequireJSON: true})
		var decodeError *validationhttp.DecodeError
		switch {
		case errors.As(err, &decodeError):
			http.Error(writer, decodeError.Error(), decodeError.Status())
			return
		case err != nil:
			_ = validationhttp.WriteProblem(writer, validationhttp.FromReportWithOptions(
				report, validationhttp.ProblemOptions{Catalog: validationtext.English()}))
			return
		}
		if _, err := fmt.Fprintf(writer, "welcome %s\n", value.Name); err != nil {
			http.Error(writer, "write failed", http.StatusInternalServerError)
		}
	})

	for _, body := range []string{
		`{"name":"Ada","email":"ada@example.com"}`,
		`{"name":"Ada","email":"not-an-address"}`,
		`{"name":"Ada","email":"ada@example.com","admin":true}`,
	} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/signup", strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		handler.ServeHTTP(recorder, request)
		fmt.Print(recorder.Code, " ", recorder.Body.String())
	}
	// Output:
	// 200 welcome Ada
	// 422 {"type":"about:blank","title":"Unprocessable Content","status":422,"errors":[{"path":"email","code":"email","severity":"error","message":"This field must be a valid email address."}]}
	// 400 request body has unknown field
}
