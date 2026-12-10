package user

import "addis-eats-api/internal/validator"

// User represents an authenticated Addis Eats account.
type User struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	Phone        validator.Phone `json:"phone"`
	Role         string          `json:"role"`
	PasswordHash []byte          `json:"-"`
}
