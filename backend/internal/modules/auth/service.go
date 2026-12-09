package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"logistics/internal/modules/userbranches"
	"logistics/internal/modules/users"
	"logistics/internal/rbac"
	"logistics/internal/shared/basemodel"
	"logistics/internal/shared/codes"
	"logistics/internal/shared/emailaddr"
	apperrors "logistics/internal/shared/errors"
)

type userLookup interface {
	GetByEmail(context.Context, string) (users.User, error)
	GetByCode(context.Context, string) (users.User, error)
}

type branchContextReader interface {
	BranchContext(context.Context, string) ([]userbranches.AssignedBranch, error)
	ResolveActiveBranch(context.Context, string, string) (code, timezone string, err error)
}

type refreshStore interface {
	createRefreshSession(context.Context, users.User, refreshSession) error
	withRefreshTransaction(context.Context, func(refreshTransaction) error) error
	revokeRefreshToken(context.Context, string) error
	revokeAllRefreshTokens(context.Context, string) error
}

type refreshTransaction interface {
	loadRefreshSession(context.Context, string) (storedRefreshSession, error)
	insertRefreshSession(context.Context, string, refreshSession) error
	revokeRefreshToken(context.Context, string) error
	revokeRefreshFamily(context.Context, string) error
}

type Service struct {
	users      userLookup
	sessions   refreshStore
	jwtKey     []byte
	parser     *jwt.Parser
	accessTTL  time.Duration
	refreshTTL time.Duration
	dummyHash  []byte
	padding    [users.PasswordCost][]byte
	logger     *slog.Logger
	branches   branchContextReader
}

func NewService(accounts userLookup, sessions refreshStore, jwtSecret string, accessTTL, refreshTTL time.Duration, logger *slog.Logger, branches branchContextReader) (*Service, error) {
	// Match the work factor used by the users service.
	dummyHash, err := bcrypt.GenerateFromPassword([]byte("dummy login comparison"), users.PasswordCost)
	if err != nil {
		return nil, fmt.Errorf("prepare dummy bcrypt comparison: %w", err)
	}
	service := &Service{
		users: accounts, sessions: sessions, jwtKey: []byte(jwtSecret),
		parser: jwt.NewParser(
			jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
			jwt.WithExpirationRequired(),
			jwt.WithIssuedAt(),
			jwt.WithStrictDecoding(),
		),
		accessTTL: accessTTL, refreshTTL: refreshTTL, dummyHash: dummyHash, logger: logger, branches: branches,
	}
	// Reuse a valid bcrypt salt and checksum at lower costs for work padding.
	for cost := bcrypt.MinCost; cost < users.PasswordCost; cost++ {
		service.padding[cost] = fmt.Appendf(nil, "%s%02d%s", dummyHash[:4], cost, dummyHash[6:])
	}
	return service, nil
}

func (s *Service) Login(ctx context.Context, input LoginInput) (LoginResult, error) {
	email := emailaddr.Normalize(input.Email)
	if !emailaddr.Valid(email) {
		return LoginResult{}, fmt.Errorf("email must be a valid email address: %w", apperrors.ErrValidation)
	}
	if input.Password == "" {
		return LoginResult{}, fmt.Errorf("password is required: %w", apperrors.ErrValidation)
	}
	if len(input.Password) > 72 {
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, []byte("invalid oversized password"))
		return LoginResult{}, apperrors.ErrUnauthorized
	}

	user, err := s.users.GetByEmail(ctx, email)
	if missingUser(err) {
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, []byte(input.Password))
		return LoginResult{}, apperrors.ErrUnauthorized
	}
	if err != nil {
		return LoginResult{}, fmt.Errorf("look up login user: %w", err)
	}
	if !s.passwordMatches([]byte(user.PasswordHash), []byte(input.Password)) ||
		!user.IsActive || !codes.Validate(codes.USR, user.Code) || !users.IsValidUsername(user.Username) ||
		!rbac.IsValidRole(user.Role) {
		return LoginResult{}, apperrors.ErrUnauthorized
	}

	branches, err := s.branchContext(ctx, user.Code)
	if err != nil {
		return LoginResult{}, err
	}
	now := time.Now().UTC()
	refreshToken := randomToken(32)
	result, err := s.issueSession(profile(user), refreshToken, now)
	if err != nil {
		return LoginResult{}, err
	}
	result.BranchContext = &branches
	session := refreshSession{
		Base:      basemodel.NewAudit(user.Username),
		TokenHash: hashRefreshToken(refreshToken), FamilyCode: randomToken(16), ExpiresAt: now.Add(s.refreshTTL),
	}
	if err := s.sessions.createRefreshSession(ctx, user, session); err != nil {
		if missingUser(err) {
			return LoginResult{}, apperrors.ErrUnauthorized
		}
		return LoginResult{}, fmt.Errorf("persist login refresh session: %w", err)
	}
	return result, nil
}

func (s *Service) passwordMatches(hash, password []byte) bool {
	cost, err := bcrypt.Cost(hash)
	if err != nil || cost > users.PasswordCost {
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, password)
		return false
	}
	err = bcrypt.CompareHashAndPassword(hash, password)
	if err != nil && !errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
		_ = bcrypt.CompareHashAndPassword(s.dummyHash, password)
		return false
	}
	for extra := cost; extra < users.PasswordCost; extra++ {
		_ = bcrypt.CompareHashAndPassword(s.padding[extra], password)
	}
	return err == nil
}

func (s *Service) issueSession(user UserProfile, refreshToken string, now time.Time) (LoginResult, error) {
	claims := accessClaims{
		Username: user.Username,
		Role:     user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.Code,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.accessTTL)),
		},
	}
	accessToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.jwtKey)
	if err != nil {
		return LoginResult{}, fmt.Errorf("sign access token: %w", err)
	}
	return LoginResult{
		AccessToken: accessToken, ExpiresIn: int64(s.accessTTL / time.Second),
		User: user, RefreshToken: refreshToken,
	}, nil
}

func (s *Service) Refresh(ctx context.Context, raw string) (LoginResult, error) {
	if !validRefreshToken(raw) {
		return LoginResult{}, apperrors.ErrUnauthorized
	}
	hash := hashRefreshToken(raw)
	var current storedRefreshSession
	var nextToken string
	err := s.sessions.withRefreshTransaction(ctx, func(tx refreshTransaction) error {
		var err error
		current, err = tx.loadRefreshSession(ctx, hash)
		if missingUser(err) {
			return apperrors.ErrUnauthorized
		}
		if err != nil {
			return err
		}
		if current.Revoked {
			// Return nil on success so revocation commits before returning 401.
			return tx.revokeRefreshFamily(basemodel.WithActor(ctx, current.User.Username), current.FamilyCode)
		}
		now := time.Now().UTC()
		if !current.UserActive || !now.Before(current.ExpiresAt) ||
			!codes.Validate(codes.USR, current.User.Code) || !users.IsValidUsername(current.User.Username) ||
			!rbac.IsValidRole(current.User.Role) {
			return apperrors.ErrUnauthorized
		}
		nextToken = randomToken(32)
		if err := tx.revokeRefreshToken(basemodel.WithActor(ctx, current.User.Username), hash); err != nil {
			return err
		}
		return tx.insertRefreshSession(ctx, current.User.Code, refreshSession{
			Base:      basemodel.NewAudit(current.User.Username),
			TokenHash: hashRefreshToken(nextToken), FamilyCode: current.FamilyCode, ExpiresAt: now.Add(s.refreshTTL),
		})
	})
	if err != nil {
		return LoginResult{}, fmt.Errorf("refresh session transaction: %w", err)
	}
	if current.Revoked {
		if codes.Validate(codes.USR, current.User.Code) {
			s.logger.WarnContext(ctx, "refresh token reuse detected", "user_code", current.User.Code)
		} else {
			s.logger.WarnContext(ctx, "refresh token reuse detected with an invalid owner code")
		}
		return LoginResult{}, apperrors.ErrUnauthorized
	}
	return s.issueSession(current.User, nextToken, time.Now().UTC())
}

func (s *Service) Logout(ctx context.Context, raw string) error {
	if !validRefreshToken(raw) {
		return nil
	}
	return s.sessions.revokeRefreshToken(ctx, hashRefreshToken(raw))
}

func validRefreshToken(raw string) bool {
	encoding := base64.RawURLEncoding.Strict()
	if len(raw) != encoding.EncodedLen(32) {
		return false
	}
	var token [32]byte
	n, err := encoding.Decode(token[:], []byte(raw))
	return err == nil && n == len(token)
}

func (s *Service) LogoutAll(ctx context.Context, code string) error {
	if !codes.Validate(codes.USR, code) {
		return apperrors.ErrUnauthorized
	}
	return s.sessions.revokeAllRefreshTokens(ctx, code)
}

func hashRefreshToken(raw string) string {
	hash := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(hash[:])
}

func (s *Service) Me(ctx context.Context, code string) (MeResult, error) {
	if !codes.Validate(codes.USR, code) {
		return MeResult{}, apperrors.ErrUnauthorized
	}
	user, err := s.users.GetByCode(ctx, code)
	if missingUser(err) {
		return MeResult{}, apperrors.ErrUnauthorized
	}
	if err != nil {
		return MeResult{}, fmt.Errorf("look up authenticated user: %w", err)
	}
	if !user.IsActive {
		return MeResult{}, apperrors.ErrUnauthorized
	}
	branches, err := s.branchContext(ctx, user.Code)
	if err != nil {
		return MeResult{}, err
	}
	return MeResult{User: profile(user), BranchContext: branches}, nil
}

func (s *Service) branchContext(ctx context.Context, userCode string) (BranchContext, error) {
	assigned, err := s.branches.BranchContext(ctx, userCode)
	if err != nil {
		return BranchContext{}, fmt.Errorf("load auth branch context: %w", err)
	}
	result := BranchContext{Branches: make([]BranchProfile, 0, len(assigned))}
	for _, b := range assigned {
		result.Branches = append(result.Branches, BranchProfile{
			Code: b.BranchCode, Name: b.Name, CityCode: b.CityCode, Timezone: b.Timezone, IsDefault: b.IsDefault,
		})
		if b.IsDefault {
			result.DefaultBranchCode = &b.BranchCode
		}
	}
	return result, nil
}

func (s *Service) ParseAccessToken(raw string) (code, username, role string, err error) {
	var claims accessClaims
	token, err := s.parser.ParseWithClaims(raw, &claims, func(token *jwt.Token) (any, error) {
		if token.Method != jwt.SigningMethodHS256 {
			return nil, apperrors.ErrUnauthorized
		}
		return s.jwtKey, nil
	})
	if err != nil || !token.Valid || claims.IssuedAt == nil ||
		!codes.Validate(codes.USR, claims.Subject) || !users.IsValidUsername(claims.Username) || !rbac.IsValidRole(claims.Role) {
		return "", "", "", apperrors.ErrUnauthorized
	}
	return claims.Subject, claims.Username, claims.Role, nil
}

// AuthenticateAccessToken checks that the signed identity still matches the current account.
func (s *Service) AuthenticateAccessToken(ctx context.Context, raw string) (code, username, role string, err error) {
	code, username, role, err = s.ParseAccessToken(raw)
	if err != nil {
		return "", "", "", err
	}
	user, err := s.users.GetByCode(ctx, code)
	if missingUser(err) || (err == nil && (!user.IsActive || username != user.Username || role != user.Role)) {
		return "", "", "", apperrors.ErrUnauthorized
	}
	if err != nil {
		return "", "", "", fmt.Errorf("verify current access account: %w", err)
	}
	return code, username, role, nil
}

func missingUser(err error) bool {
	return errors.Is(err, pgx.ErrNoRows) || errors.Is(err, apperrors.ErrNotFound)
}

func randomToken(size int) string {
	raw := make([]byte, size)
	// On Go 1.25, rand.Read fills raw or terminates the process.
	rand.Read(raw)
	return base64.RawURLEncoding.EncodeToString(raw)
}
