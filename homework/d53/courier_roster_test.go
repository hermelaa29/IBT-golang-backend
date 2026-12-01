package main

import (
	"errors"
	"testing"
)

func TestCourierLabel(t *testing.T) {
	c := Courier{
		Person:  Person{Name: "Abebe Kebede", Phone: "0911223344"},
		Vehicle: "Motorcycle",
	}

	want := "Abebe Kebede (Motorcycle)"
	if got := c.Label(); got != want {
		t.Errorf("Label() = %q, want %q", got, want)
	}
}

func TestValidatePhone(t *testing.T) {
	tests := []struct {
		name      string
		phone     string
		shouldErr bool
	}{
		{name: "Reject short number (0911)", phone: "0911", shouldErr: true},
		{name: "Reject long number (09112233445)", phone: "09112233445", shouldErr: true},
		{name: "Accept valid number (0911223344)", phone: "0911223344", shouldErr: false},
		{name: "Reject non-09 prefix (0711223344)", phone: "0711223344", shouldErr: true},
		{name: "Reject non-digit (091122334a)", phone: "091122334a", shouldErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := Courier{Person: Person{Name: "Tester", Phone: tt.phone}}
			err := c.ValidatePhone()
			if (err != nil) != tt.shouldErr {
				t.Errorf("ValidatePhone(%q) error = %v, shouldErr = %v", tt.phone, err, tt.shouldErr)
			}
			if tt.shouldErr && !errors.Is(err, ErrInvalidPhone) {
				t.Errorf("ValidatePhone(%q) expected ErrInvalidPhone, got %v", tt.phone, err)
			}
		})
	}
}

func TestAssignTo(t *testing.T) {
	c, err := AssignTo("Bole")
	if err != nil {
		t.Fatalf("AssignTo(Bole) unexpected error: %v", err)
	}
	if c.Name != "Abebe Kebede" {
		t.Errorf("AssignTo(Bole) = %s, want Abebe Kebede", c.Name)
	}

	_, err = AssignTo("Piassa")
	if !errors.Is(err, ErrNoCourierAvailable) {
		t.Errorf("AssignTo(Piassa) expected ErrNoCourierAvailable, got %v", err)
	}
}

func TestRosterComposition(t *testing.T) {
	if len(Roster) != 6 {
		t.Errorf("len(Roster) = %d, want 6", len(Roster))
	}
	areas := make(map[string]int)
	for _, c := range Roster {
		areas[c.Area]++
		if err := c.ValidatePhone(); err != nil {
			t.Errorf("courier %s invalid phone: %v", c.Name, err)
		}
	}
	for _, area := range []string{"Bole", "Kazanchis", "Piassa", "Megenagna"} {
		if areas[area] == 0 {
			t.Errorf("expected at least one courier in %s", area)
		}
	}
}
