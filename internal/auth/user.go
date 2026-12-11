package auth

import "time"

// User is the public account representation. It deliberately has no password field.
type User struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}
