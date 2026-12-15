package validationtext

import "fmt"

// englishMessage renders one built-in code. Parameterized codes fall back to
// their parameter-free sentence when a custom finding reuses the code without
// the parameters the built-in rule sets.
type englishMessage func(parameters map[string]string) string

func fixed(text string) englishMessage {
	return func(map[string]string) string { return text }
}

func bounded(format, without string, names ...string) englishMessage {
	return func(parameters map[string]string) string {
		values := make([]any, 0, len(names))
		for _, name := range names {
			value, found := parameters[name]
			if !found {
				return without
			}
			values = append(values, value)
		}
		return fmt.Sprintf(format, values...)
	}
}

// englishMessages covers every code the module's built-in rules, compositors,
// typed and tag plans, adapters and limits emit. The catalog test fails when
// the source gains a code that has no entry here.
var englishMessages = map[string]englishMessage{
	// Presence.
	"required":   fixed("This field is required."),
	"present":    fixed("This field must be present."),
	"omitted":    fixed("This field must be omitted."),
	"prohibited": fixed("This field is prohibited."),
	"empty":      fixed("This field must be empty."),
	"zero":       fixed("This field must be the zero value."),
	// Strings.
	"byte_length": bounded("This field must be between %s and %s bytes long.",
		"This field has an invalid length in bytes.", "minimum", "maximum"),
	"rune_length": bounded("This field must be between %s and %s characters long.",
		"This field has an invalid length in characters.", "minimum", "maximum"),
	"pattern": fixed("This field has an invalid format."),
	"prefix":  fixed("This field does not start with the required prefix."),
	"suffix":  fixed("This field does not end with the required suffix."),
	"one_of":  fixed("This field must be one of the allowed values."),
	// Numbers and durations.
	"range":        fixed("This field is outside the allowed range."),
	"greater_than": fixed("This field must be greater than the allowed minimum."),
	"less_than":    fixed("This field must be less than the allowed maximum."),
	"finite":       fixed("This field must be a finite number."),
	"precision": bounded("This field must have at most %s decimal places.",
		"This field has too many decimal places.", "places"),
	"multiple_of": fixed("This field must be a multiple of the allowed step."),
	// Collections.
	"size": bounded("This field must contain between %s and %s items.",
		"This field has an invalid number of items.", "minimum", "maximum"),
	"unique": fixed("This item is a duplicate."),
	"key":    fixed("This field contains a key that cannot be validated."),
	// Time.
	"time_range":     fixed("This time is outside the allowed range."),
	"before":         fixed("This time must be before the allowed limit."),
	"after":          fixed("This time must be after the allowed limit."),
	"future":         fixed("This time must be in the future."),
	"past":           fixed("This time must be in the past."),
	"date":           fixed("This field must be a valid date."),
	"interval_order": fixed("The end must not be before the start."),
	// Cross-field.
	"equal": bounded("This field must match %s.",
		"This field must match the related field.", "other"),
	"ordered": bounded("This field must not be less than %s.",
		"This field must not be less than the related field.", "other"),
	"excluded": fixed("This field must be omitted here."),
	// Primitives.
	"url":        fixed("This field must be an absolute HTTP or HTTPS URL."),
	"hostname":   fixed("This field must be a valid hostname."),
	"ip":         fixed("This field must be a valid IP address."),
	"cidr":       fixed("This field must be a valid CIDR prefix."),
	"email":      fixed("This field must be a valid email address."),
	"uuid":       fixed("This field must be a valid UUID."),
	"identifier": fixed("This field must be a valid identifier."),
	// Tag plans.
	"min":   fixed("This field is below the allowed minimum."),
	"max":   fixed("This field is above the allowed maximum."),
	"cycle": fixed("This field contains a circular reference."),
	// Composition.
	"any": fixed("This field does not match any allowed alternative."),
	"not": fixed("This field matches a disallowed rule."),
	// Limits and containment.
	"string_limit":     fixed("This field is too long to validate."),
	"collection_limit": fixed("This field has too many items to validate."),
	"path_limit":       fixed("The location of this field is too long to report."),
	"validator_panic":  fixed("This field could not be validated."),
	// Diagnostics whose own code, path or parameters break the limits.
	"invalid_violation": fixed("This field failed validation with an unreportable diagnostic."),
}

// English returns the default English catalog for every built-in rule code.
// It answers for every locale, so use it as the default or wrap it to select
// another catalog by locale. Custom codes are not found and keep empty Text.
// It is immutable and safe for concurrent use.
func English() Catalog { return englishCatalog{} }

type englishCatalog struct{}

func (englishCatalog) Lookup(_, code string,
	parameters map[string]string,
) (string, bool) {
	message, found := englishMessages[code]
	if !found {
		return "", false
	}
	return message(parameters), true
}
