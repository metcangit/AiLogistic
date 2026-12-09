package auth

import (
	"time"

	"github.com/golang-jwt/jwt/v5"

	"logistics/internal/modules/users"
	"logistics/internal/shared/basemodel"
)

type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type UserProfile struct {
	Code     string `json:"code"`
	Username string `json:"username"`
	Email    string `json:"email"`
	FullName string `json:"full_name"`
	Role     string `json:"role"`
}

func profile(user users.User) UserProfile {
	return UserProfile{Code: user.Code, Username: user.Username, Email: user.Email, FullName: user.FullName, Role: user.Role}
}

type LoginResult struct {
	AccessToken  string      `json:"access_token"`
	ExpiresIn    int64       `json:"expires_in"`
	User         UserProfile `json:"user"`
	RefreshToken string      `json:"-"`
}

type refreshSession struct {
	basemodel.Base
	TokenHash  string
	FamilyCode string
	ExpiresAt  time.Time
}

type storedRefreshSession struct {
	User       UserProfile
	FamilyCode string
	ExpiresAt  time.Time
	UserActive bool
	Revoked    bool
}

type accessClaims struct {
	Username string `json:"username"`
	Role     string `json:"role"`
	jwt.RegisteredClaims
}
