package users

import "logistics/internal/shared/basemodel"

type User struct {
	basemodel.Base
	ID           string  `json:"-"`
	Username     string  `json:"username"`
	Email        string  `json:"email"`
	PasswordHash string  `json:"-"`
	FullName     string  `json:"full_name"`
	Role         string  `json:"role"`
	IsActive     bool    `json:"is_active"`
	CityCode     *string `json:"city_code"`
}

type CreateUserInput struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
	FullName string `json:"full_name"`
	Role     string `json:"role"`
}

type UpdateUserInput struct {
	Username *string `json:"username"`
	Email    *string `json:"email"`
	Password *string `json:"password"`
	FullName *string `json:"full_name"`
	Role     *string `json:"role"`
	IsActive *bool   `json:"is_active"`
}

type UserChanges struct {
	Username     *string
	Email        *string
	PasswordHash *string
	FullName     *string
	Role         *string
	IsActive     *bool
}

type UserPage struct {
	Users  []User `json:"users"`
	Total  int64  `json:"total"`
	Limit  int    `json:"limit"`
	Offset int    `json:"offset"`
}
