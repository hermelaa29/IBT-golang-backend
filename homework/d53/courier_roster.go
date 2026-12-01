package main

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

// Sentinel errors for domain-specific failure cases.
var (
	ErrNoCourierAvailable = errors.New("no courier available in area")
	ErrInvalidPhone       = errors.New("invalid phone number")
)

// Person models basic contact information.
type Person struct {
	Name  string
	Phone string
}

// Courier embeds Person and adds operational details for delivery.
type Courier struct {
	Person
	Vehicle   string
	Area      string
	Available bool
}

// Label returns a formatted string combining the courier's name and vehicle.
func (c Courier) Label() string {
	return fmt.Sprintf("%s (%s)", c.Name, c.Vehicle)
}

// ValidatePhone validates that the courier's phone number has exactly
// 10 digits and begins with "09".
func (c Courier) ValidatePhone() error {
	phone := strings.TrimSpace(c.Phone)

	if len(phone) != 10 {
		return fmt.Errorf("%w: phone must have exactly 10 digits, got %d (%q)", ErrInvalidPhone, len(phone), phone)
	}

	if !strings.HasPrefix(phone, "09") {
		return fmt.Errorf("%w: phone must begin with '09', got %q", ErrInvalidPhone, phone)
	}

	for _, ch := range phone {
		if !unicode.IsDigit(ch) {
			return fmt.Errorf("%w: phone must contain digits only, found %q", ErrInvalidPhone, ch)
		}
	}

	return nil
}

// Roster holds the six Addis Eats couriers spread across Bole, Kazanchis, Piassa, and Megenagna.
var Roster = []Courier{
	{
		Person:    Person{Name: "Abebe Kebede", Phone: "0911223344"},
		Vehicle:   "Motorcycle",
		Area:      "Bole",
		Available: true,
	},
	{
		Person:    Person{Name: "Sara Tesfaye", Phone: "0912345678"},
		Vehicle:   "Bicycle",
		Area:      "Bole",
		Available: false,
	},
	{
		Person:    Person{Name: "Dawit Alemu", Phone: "0922334455"},
		Vehicle:   "Motorcycle",
		Area:      "Kazanchis",
		Available: true,
	},
	{
		Person:    Person{Name: "Tigist Haile", Phone: "0933445566"},
		Vehicle:   "Scooter",
		Area:      "Piassa",
		Available: false,
	},
	{
		Person:    Person{Name: "Yohannes Girma", Phone: "0944556677"},
		Vehicle:   "Electric Bike",
		Area:      "Megenagna",
		Available: true,
	},
	{
		Person:    Person{Name: "Bethlehem Tadesse", Phone: "0955667788"},
		Vehicle:   "Van",
		Area:      "Megenagna",
		Available: false,
	},
}

// AssignTo returns the first available courier in the specified area,
// or an error wrapping ErrNoCourierAvailable when nobody is free.
func AssignTo(area string) (Courier, error) {
	for _, c := range Roster {
		if strings.EqualFold(c.Area, area) && c.Available {
			return c, nil
		}
	}
	return Courier{}, fmt.Errorf("%w: %s", ErrNoCourierAvailable, area)
}

func main() {
	fmt.Println("==================================================")
	fmt.Println(" Addis Eats — Delivery Team Courier Roster (Day 53)")
	fmt.Println("==================================================")

	// Worked start: single courier printed with %+v.
	fmt.Println("\n[Single Courier]")
	fmt.Printf("%+v\n", Roster[0])

	// Full 6-courier roster.
	fmt.Println("\n[Active Courier Roster]")
	fmt.Printf("%-20s %-12s %-15s %-12s %-10s\n", "NAME", "PHONE", "VEHICLE", "AREA", "STATUS")
	fmt.Println(strings.Repeat("-", 72))
	for _, c := range Roster {
		status := "Available"
		if !c.Available {
			status = "Busy / Off"
		}
		fmt.Printf("%-20s %-12s %-15s %-12s %-10s\n", c.Name, c.Phone, c.Vehicle, c.Area, status)
	}

	// Courier methods: Label() and ValidatePhone().
	fmt.Println("\n[Courier Methods & Phone Validation]")
	for _, c := range Roster {
		if err := c.ValidatePhone(); err != nil {
			fmt.Printf("%-32s -> INVALID (%v)\n", c.Label(), err)
		} else {
			fmt.Printf("%-32s -> VALID\n", c.Label())
		}
	}

	// Edge-case phone validation checks.
	fmt.Println("\n[Phone Validator Edge Cases]")
	for _, phone := range []string{"0911", "09112233445", "0911223344"} {
		c := Courier{Person: Person{Name: "Check", Phone: phone}}
		if err := c.ValidatePhone(); err != nil {
			if errors.Is(err, ErrInvalidPhone) {
				fmt.Printf("Phone %-14q -> REJECTED (%v)\n", phone, err)
			}
		} else {
			fmt.Printf("Phone %-14q -> ACCEPTED\n", phone)
		}
	}

	// Per-area assignment report in a stable order across runs.
	fmt.Println("\n[Area Assignment Report]")
	areas := []string{"Bole", "Kazanchis", "Piassa", "Megenagna"}
	for _, area := range areas {
		courier, err := AssignTo(area)
		if err != nil {
			if errors.Is(err, ErrNoCourierAvailable) {
				fmt.Printf("Area %-12s : FAILED   -> %v\n", "["+area+"]", err)
			} else {
				fmt.Printf("Area %-12s : ERROR    -> %v\n", "["+area+"]", err)
			}
			continue
		}
		fmt.Printf("Area %-12s : ASSIGNED -> %s\n", "["+area+"]", courier.Label())
	}
}
