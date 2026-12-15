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
	"github.com/faustbrian/go-validation/v3/structplan"
	"github.com/faustbrian/go-validation/v3/validationtext"
)

type Signup struct {
	Name  string `json:"name" validate:"required,min=2,max=20"`
	Email string `json:"email" validate:"required,email"`
}

func ExampleDecodeJSON() {
	plan, err := structplan.CompileTags[Signup](validation.DefaultLimits())
	if err != nil {
		panic(err)
	}
	handler := http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		value, report, err := validationhttp.DecodeJSON(request, plan,
			validationhttp.DecodeOptions{MaxBytes: 64 << 10})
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
		handler.ServeHTTP(recorder, httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/signup", strings.NewReader(body)))
		fmt.Print(recorder.Code, " ", recorder.Body.String())
	}
	// Output:
	// 200 welcome Ada
	// 422 {"type":"about:blank","title":"Unprocessable Content","status":422,"errors":[{"path":"Email","code":"email","severity":"error","message":"This field must be a valid email address."}]}
	// 400 request body has unknown field
}
