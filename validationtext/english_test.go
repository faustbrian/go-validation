package validationtext_test

import (
	"testing"

	validation "github.com/faustbrian/go-validation/v3"
	"github.com/faustbrian/go-validation/v3/rules"
	"github.com/faustbrian/go-validation/v3/validationtext"
)

func TestEnglishCatalogRendersBuiltInFindings(t *testing.T) {
	t.Parallel()

	ctx, err := validation.NewContext(validation.DefaultLimits(), validation.WithLocale("de"))
	if err != nil {
		t.Fatal(err)
	}
	report := rules.ByteLength(2, 4).Validate(ctx, "x").
		Merge(rules.Required[string]().Validate(ctx, validation.Missing[string]())).
		Merge(rules.FieldsEqual("password", "confirmation",
			func(pair [2]string) string { return pair[0] },
			func(pair [2]string) string { return pair[1] }).Validate(ctx, [2]string{"a", "b"}))
	messages := validationtext.Messages(ctx, report, validationtext.English())
	want := []validationtext.Message{
		{Code: "byte_length", Text: "This field must be between 2 and 4 bytes long."},
		{Code: "required", Text: "This field is required."},
		{Path: "confirmation", Code: "equal", Text: "This field must match password."},
	}
	if len(messages) != len(want) {
		t.Fatalf("messages = %#v, want %#v", messages, want)
	}
	for index := range want {
		if messages[index] != want[index] {
			t.Errorf("message %d = %#v, want %#v", index, messages[index], want[index])
		}
	}
}

func TestEnglishCatalogUsesPlainTextWhenParametersAreMissing(t *testing.T) {
	t.Parallel()

	catalog := validationtext.English()
	text, found := catalog.Lookup("en", "byte_length", map[string]string{"minimum": "2"})
	if !found || text != "This field has an invalid length in bytes." {
		t.Fatalf("Lookup(byte_length, partial parameters) = %q, %v", text, found)
	}
	text, found = catalog.Lookup("en", "precision", map[string]string{"places": "2"})
	if !found || text != "This field must have at most 2 decimal places." {
		t.Fatalf("Lookup(precision) = %q, %v", text, found)
	}
}

func TestEnglishCatalogLeavesCustomCodesUntranslated(t *testing.T) {
	t.Parallel()

	if text, found := validationtext.English().Lookup("en", "application_code", nil); found || text != "" {
		t.Fatalf("Lookup(custom code) = %q, %v, want not found", text, found)
	}
}
