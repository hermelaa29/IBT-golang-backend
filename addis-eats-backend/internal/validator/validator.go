package validator

import (
	"log/slog"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Phone represents a normalized Ethiopian phone number that redacts itself in structured logs.
type Phone string

// LogValue implements slog.LogValuer so phone numbers never appear in log output.
func (p Phone) LogValue() slog.Value {
	return slog.StringValue("[REDACTED]")
}

// Validator collects field-level validation errors keyed by JSON field name.
type Validator struct {
	Errors map[string]string
}

// New returns an initialized Validator.
func New() *Validator {
	return &Validator{Errors: make(map[string]string)}
}

// ValidationError represents a collection of field-level validation failures.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return "validation failed"
}

// Valid reports whether no validation errors have been recorded.
func (v *Validator) Valid() bool {
	return len(v.Errors) == 0
}

// Err returns a *ValidationError when any field errors exist, or nil otherwise.
func (v *Validator) Err() error {
	if v.Valid() {
		return nil
	}
	return &ValidationError{Fields: v.Errors}
}

// AddError records an error message for key if one is not already present.
func (v *Validator) AddError(key, message string) {
	if _, exists := v.Errors[key]; !exists {
		v.Errors[key] = message
	}
}

// Check records an error message for key when ok is false.
func (v *Validator) Check(ok bool, key, message string) {
	if !ok {
		v.AddError(key, message)
	}
}

// NotBlank reports whether value contains at least one non-whitespace character.
func NotBlank(value string) bool {
	return strings.TrimSpace(value) != ""
}

// MinRunes reports whether value has at least n Unicode runes.
func MinRunes(value string, n int) bool {
	return utf8.RuneCountInString(value) >= n
}

// MaxRunes reports whether value has at most n Unicode runes.
func MaxRunes(value string, n int) bool {
	return utf8.RuneCountInString(value) <= n
}

// PermittedValue reports whether value is present in permittedValues.
func PermittedValue[T comparable](value T, permittedValues ...T) bool {
	return slices.Contains(permittedValues, value)
}

// Unique reports whether all elements in values are distinct.
func Unique[T comparable](values []T) bool {
	seen := make(map[T]struct{}, len(values))
	for _, v := range values {
		if _, exists := seen[v]; exists {
			return false
		}
		seen[v] = struct{}{}
	}
	return true
}

// NormalizePhone strips formatting characters and normalizes Ethiopian mobile numbers
// (09xxxxxxxx, 07xxxxxxxx, 9xxxxxxxx, 7xxxxxxxx, 251..., +251...) to +2519xxxxxxxx or +2517xxxxxxxx.
func NormalizePhone(raw string) (string, bool) {
	var digits strings.Builder
	for _, r := range strings.TrimSpace(raw) {
		if unicode.IsDigit(r) {
			digits.WriteRune(r)
		} else if r == ' ' || r == '-' || r == '(' || r == ')' || r == '+' {
			continue
		} else {
			return "", false
		}
	}

	d := digits.String()
	switch {
	case len(d) == 10 && (strings.HasPrefix(d, "09") || strings.HasPrefix(d, "07")):
		return "+251" + d[1:], true
	case len(d) == 9 && (strings.HasPrefix(d, "9") || strings.HasPrefix(d, "7")):
		return "+251" + d, true
	case len(d) == 12 && (strings.HasPrefix(d, "2519") || strings.HasPrefix(d, "2517")):
		return "+" + d, true
	default:
		return "", false
	}
}

// NormalizeArea trims, collapses internal whitespace, and title-cases each word.
func NormalizeArea(raw string) string {
	fields := strings.Fields(raw)
	if len(fields) == 0 {
		return ""
	}
	for i, w := range fields {
		runes := []rune(strings.ToLower(w))
		runes[0] = unicode.ToUpper(runes[0])
		fields[i] = string(runes)
	}
	return strings.Join(fields, " ")
}
