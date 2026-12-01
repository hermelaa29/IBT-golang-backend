package main

import (
	"fmt"
	"strings"
)

// SantimPerBirr is the number of santim in one Ethiopian Birr (ETB).
const SantimPerBirr = 100

// Dish represents a single item on the Addis Eats menu.
type Dish struct {
	Name        string
	PriceSantim int
	Fasting     bool
}

// formatETB converts a price in santim to a formatted ETB string (e.g. "120.00 ETB").
func formatETB(santim int) string {
	birr := santim / SantimPerBirr
	rem := santim % SantimPerBirr
	return fmt.Sprintf("%d.%02d ETB", birr, rem)
}

// fastingLabel returns a human-readable label for the dish's fasting status using a switch.
func fastingLabel(fasting bool) string {
	switch fasting {
	case true:
		return "Fasting (ጾም)"
	default:
		return "Non-Fasting (የፍስክ)"
	}
}

func main() {
	menu := []Dish{
		{Name: "ሽሮ ተጋቢኖ (Shiro Tegabino)", PriceSantim: 14550, Fasting: true},
		{Name: "ዶሮ ወጥ (Doro Wat)", PriceSantim: 38000, Fasting: false},
		{Name: "በያይነቱ (Beyaynetu)", PriceSantim: 19500, Fasting: true},
		{Name: "ክትፎ (Kitfo)", PriceSantim: 35000, Fasting: false},
		{Name: "ጥብስ (Beef Tibs)", PriceSantim: 31000, Fasting: false},
		{Name: "ምስር ወጥ (Misir Wat)", PriceSantim: 13000, Fasting: true},
		{Name: "ፍርፍር (Special Firfir)", PriceSantim: 16500, Fasting: true},
		{Name: "ጎመን በስጋ (Gomen Besiga)", PriceSantim: 26000, Fasting: false},
	}

	fmt.Println("================================================================")
	fmt.Println("               Addis Eats — Menu Report (Day 52)")
	fmt.Println("================================================================")
	fmt.Printf("%-32s %-14s %s\n", "DISH", "PRICE", "TYPE")
	fmt.Println(strings.Repeat("-", 64))

	cheapest := menu[0]
	mostExpensive := menu[0]
	totalSantim := 0
	fastingCount := 0
	nonFastingCount := 0

	for _, dish := range menu {
		fmt.Printf("%-32s %-14s %s\n", dish.Name, formatETB(dish.PriceSantim), fastingLabel(dish.Fasting))

		if dish.PriceSantim < cheapest.PriceSantim {
			cheapest = dish
		}
		if dish.PriceSantim > mostExpensive.PriceSantim {
			mostExpensive = dish
		}

		totalSantim += dish.PriceSantim

		switch dish.Fasting {
		case true:
			fastingCount++
		case false:
			nonFastingCount++
		}
	}

	// Integer division truncates the average price to the santim.
	avgSantim := totalSantim / len(menu)

	fmt.Println(strings.Repeat("-", 64))
	fmt.Println("Summary:")
	fmt.Printf("  Total Dishes      : %d\n", len(menu))
	fmt.Printf("  Cheapest Dish     : %s (%s)\n", cheapest.Name, formatETB(cheapest.PriceSantim))
	fmt.Printf("  Most Expensive    : %s (%s)\n", mostExpensive.Name, formatETB(mostExpensive.PriceSantim))
	fmt.Printf("  Average Price     : %s (%d santim, truncated)\n", formatETB(avgSantim), avgSantim)
	fmt.Printf("  Fasting Dishes    : %d\n", fastingCount)
	fmt.Printf("  Non-Fasting Dishes: %d\n", nonFastingCount)
	fmt.Println("================================================================")
}
