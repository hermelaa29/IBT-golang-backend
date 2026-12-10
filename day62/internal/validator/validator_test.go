package validator

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"strings"
	"testing"
)

func TestValidatorCheckAndValid(t *testing.T) {
	v := New()
	if !v.Valid() {
		t.Fatal("expected new validator to be valid")
	}

	v.Check(false, "customer", "must not be blank")
	v.Check(false, "customer", "duplicate message should be ignored")
	v.Check(true, "area", "should not be recorded")

	if v.Valid() {
		t.Fatal("expected validator to be invalid")
	}
	if len(v.Errors) != 1 {
		t.Fatalf("got %d errors, want 1", len(v.Errors))
	}
	if v.Errors["customer"] != "must not be blank" {
		t.Errorf("customer error = %q, want 'must not be blank'", v.Errors["customer"])
	}
}

func TestStringAndSlicePredicates(t *testing.T) {
	if NotBlank("   ") {
		t.Error("expected whitespace-only string to fail NotBlank")
	}
	if !NotBlank("  Abebe ") {
		t.Error("expected non-empty string to pass NotBlank")
	}
	if !MinRunes("አበበ", 3) || MinRunes("አበ", 3) {
		t.Error("MinRunes failed on multi-byte runes")
	}
	if !MaxRunes("አበበ", 3) || MaxRunes("አበበበ", 3) {
		t.Error("MaxRunes failed on multi-byte runes")
	}
	if !PermittedValue("confirmed", "confirmed", "cancelled") {
		t.Error("expected PermittedValue to match")
	}
	if PermittedValue("bogus", "confirmed", "cancelled") {
		t.Error("expected PermittedValue to reject bogus")
	}
	if !Unique([]int{1, 2, 3}) || Unique([]int{1, 2, 1}) {
		t.Error("Unique predicate failed")
	}
}

func TestNormalizePhone(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"0911223344", "+251911223344", true},
		{"0711-22-33-44", "+251711223344", true},
		{"+251 911 223 344", "+251911223344", true},
		{"251911223344", "+251911223344", true},
		{"911223344", "+251911223344", true},
		{"0811223344", "", false},
		{"12345", "", false},
		{"abc", "", false},
	}

	for _, tc := range cases {
		got, ok := NormalizePhone(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("NormalizePhone(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestNormalizeArea(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"  bole   medhanialem  ", "Bole Medhanialem"},
		{"KAZANCHIS", "Kazanchis"},
		{"   ", ""},
	}
	for _, tc := range cases {
		if got := NormalizeArea(tc.in); got != tc.want {
			t.Errorf("NormalizeArea(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestPhoneLogValueRedaction(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	phone := Phone("+251911223344")

	logger.Info("order created", "phone", phone)

	out := buf.String()
	if strings.Contains(out, "251911223344") || strings.Contains(out, "0911223344") {
		t.Fatalf("log output leaked phone number: %s", out)
	}
	var parsed map[string]any
	if err := json.Unmarshal(buf.Bytes(), &parsed); err != nil {
		t.Fatalf("expected valid JSON log line, got error: %v", err)
	}
	if parsed["phone"] != "[REDACTED]" {
		t.Errorf("phone log value = %v, want '[REDACTED]'", parsed["phone"])
	}
}
