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
	Code        string  `json:"code"`
	Username    string  `json:"username"`
	Email       string  `json:"email"`
	FullName    string  `json:"fullName"`
	Role        string  `json:"role"`
	UserType    *string `json:"userType"`
	BranchCode  *string `json:"branchCode"`
	CarrierCode *string `json:"carrierCode"`
}

func profile(user users.User) UserProfile {
	return UserProfile{Code: user.Code, Username: user.Username, Email: user.Email, FullName: user.FullName, Role: user.Role,
		UserType: user.UserType, BranchCode: user.BranchCode, CarrierCode: user.CarrierCode}
}

type BranchProfile struct {
	Code      string  `json:"code"`
	Name      *string `json:"name"`
	CityCode  *string `json:"cityCode"`
	Timezone  *string `json:"timezone"`
	IsDefault bool    `json:"isDefault"`
}

type BranchContext struct {
	Branches          []BranchProfile `json:"branches"`
	DefaultBranchCode *string         `json:"defaultBranchCode"`
}

type MeResult struct {
	User UserProfile `json:"user"`
	BranchContext
}

type LoginResult struct {
	AccessToken  string      `json:"access_token"`
	ExpiresIn    int64       `json:"expires_in"`
	User         UserProfile `json:"user"`
	RefreshToken string      `json:"-"`
	*BranchContext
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
