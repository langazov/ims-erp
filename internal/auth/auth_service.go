// Package auth signs users in and manages their accounts, tokens and roles.
package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/config"
	"github.com/ims-erp/system/internal/domain"
	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/ims-erp/system/pkg/logger"
	"golang.org/x/crypto/bcrypt"
)

const (
	resetTokenTTL  = time.Hour
	inviteTokenTTL = 7 * 24 * time.Hour
	// bcrypt ignores everything after 72 bytes, so longer passwords are refused.
	maxPasswordBytes = 72
)

// AuthService signs users in and manages their accounts.
type AuthService struct {
	userStore      UserStore
	tokenService   *TokenService
	sessionService *SessionService
	rateLimiter    RateLimiter
	roles          RoleResolver
	mailer         Mailer
	redis          RedisClient
	logger         *logger.Logger
	config         *config.AuthConfig
}

// UserStore stores user accounts. Lookups return nil if there is no match.
type UserStore interface {
	Create(ctx context.Context, user *domain.User) error
	Update(ctx context.Context, user *domain.User) error
	Delete(ctx context.Context, tenantID, id string) error
	FindByEmail(ctx context.Context, email, tenantID string) (*domain.User, error)
	FindByID(ctx context.Context, tenantID, id string) (*domain.User, error)
}

// RoleResolver returns the permissions of a role.
type RoleResolver interface {
	RolePermissions(ctx context.Context, tenantID, role string) ([]string, error)
}

// Mailer sends the links for setting a password.
type Mailer interface {
	SendPasswordLink(ctx context.Context, email, token string) error
}

// RateLimiter limits how often something may happen in a time window.
type RateLimiter interface {
	Allow(ctx context.Context, key string, limit int, window time.Duration) (bool, int, error)
}

// RegisterRequest describes a new account. Without a password the account is an
// invitation: the user sets one through a link.
type RegisterRequest struct {
	Email     string `json:"email"`
	Password  string `json:"password"`
	FirstName string `json:"firstName"`
	LastName  string `json:"lastName"`
	Phone     string `json:"phone"`
	Role      string `json:"role"`
}

// LoginRequest holds the sign-in details.
type LoginRequest struct {
	Email     string `json:"email"`
	Password  string `json:"password"`
	IPAddress string `json:"-"`
	UserAgent string `json:"-"`
}

// LoginResponse is returned after signing in.
type LoginResponse struct {
	User      *domain.User `json:"user"`
	Tokens    *TokenPair   `json:"tokens"`
	SessionID string       `json:"sessionId"`
}

// NewAuthService returns an AuthService.
func NewAuthService(
	userStore UserStore,
	tokenService *TokenService,
	sessionService *SessionService,
	rateLimiter RateLimiter,
	roles RoleResolver,
	mailer Mailer,
	redis RedisClient,
	cfg *config.AuthConfig,
	log *logger.Logger,
) *AuthService {
	return &AuthService{
		userStore:      userStore,
		tokenService:   tokenService,
		sessionService: sessionService,
		rateLimiter:    rateLimiter,
		roles:          roles,
		mailer:         mailer,
		redis:          redis,
		logger:         log,
		config:         cfg,
	}
}

// Register creates an account. For an account without a password it also returns the
// token for the link that lets the user choose one.
func (s *AuthService) Register(ctx context.Context, tenantID string, req *RegisterRequest) (*domain.User, string, error) {
	tenant, err := uuid.Parse(tenantID)
	if err != nil {
		return nil, "", apperr.InvalidArgument("invalid tenant ID")
	}
	email := normalizeEmail(req.Email)
	if _, err := mail.ParseAddress(email); err != nil {
		return nil, "", apperr.InvalidArgument("enter a valid email address")
	}
	if req.Password != "" {
		if err := s.validatePassword(req.Password); err != nil {
			return nil, "", apperr.InvalidArgument("%s", err)
		}
	}
	existing, err := s.userStore.FindByEmail(ctx, email, tenantID)
	if err != nil {
		return nil, "", err
	}
	if existing != nil {
		return nil, "", apperr.AlreadyExists("a user with this email already exists")
	}

	user, err := domain.NewUser(tenant, email, req.Password, req.FirstName, req.LastName)
	if err != nil {
		return nil, "", fmt.Errorf("failed to create user: %w", err)
	}
	user.Phone = req.Phone
	user.Role = req.Role
	if user.Role == "" {
		user.Role = "user"
	}
	user.TenantRole = user.Role
	if req.Password == "" {
		user.PasswordHash = ""
		user.Status = domain.UserStatusPending
	}
	if err := s.userStore.Create(ctx, user); err != nil {
		return nil, "", err
	}

	invite := ""
	if req.Password == "" {
		if invite, err = s.sendPasswordLink(ctx, user, inviteTokenTTL); err != nil {
			return nil, "", err
		}
	}
	s.logger.Info("User registered", "user_id", user.ID.String(), "tenant_id", tenantID)
	return user, invite, nil
}

// Login checks a password and starts a session.
func (s *AuthService) Login(ctx context.Context, tenantID string, req *LoginRequest) (*LoginResponse, error) {
	invalid := apperr.Unauthorized("invalid email or password")
	email := normalizeEmail(req.Email)

	// This counts successful sign-ins too, so it is looser than the account lockout below.
	allowed, _, err := s.rateLimiter.Allow(ctx, fmt.Sprintf("login:%s:%s", tenantID, email), 4*s.config.MaxLoginAttempts, s.config.LockoutDuration)
	if err != nil {
		s.logger.Error("Rate limiter error", "error", err)
	} else if !allowed {
		return nil, apperr.TooManyRequests("too many sign-in attempts, try again later")
	}

	user, err := s.userStore.FindByEmail(ctx, email, tenantID)
	if err != nil {
		return nil, err
	}
	if user == nil || user.PasswordHash == "" {
		// Take as long as a real check, so timing does not reveal which emails exist.
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(req.Password))
		return nil, invalid
	}
	if user.IsLocked() {
		return nil, apperr.TooManyRequests("too many sign-in attempts, try again later")
	}
	if user.Status == domain.UserStatusLocked {
		user.Unlock()
	}
	if !user.VerifyPassword(req.Password) {
		user.AddLoginAttempt()
		if user.LoginAttempts >= s.config.MaxLoginAttempts {
			user.Lock(s.config.LockoutDuration)
			s.logger.Warn("User locked after failed sign-ins", "user_id", user.ID.String(), "tenant_id", tenantID)
		}
		if err := s.userStore.Update(ctx, user); err != nil {
			return nil, err
		}
		return nil, invalid
	}
	if user.Status != domain.UserStatusActive {
		return nil, apperr.Forbidden("this account is not active")
	}

	if err := s.applyPermissions(ctx, user); err != nil {
		return nil, err
	}
	tokens, err := s.tokenService.GenerateTokenPair(user)
	if err != nil {
		return nil, err
	}
	session, err := s.sessionService.CreateSession(ctx, user.ID.String(), tenantID, "", req.IPAddress, req.UserAgent)
	if err != nil {
		return nil, err
	}

	stored := *user
	stored.Permissions = nil
	stored.RecordLogin()
	if err := s.userStore.Update(ctx, &stored); err != nil {
		return nil, err
	}
	user.LastLoginAt = stored.LastLoginAt
	s.logger.Info("User signed in", "user_id", user.ID.String(), "tenant_id", tenantID)
	return &LoginResponse{User: user, Tokens: tokens, SessionID: session.SessionID}, nil
}

// applyPermissions sets the permissions the user has through their role.
func (s *AuthService) applyPermissions(ctx context.Context, user *domain.User) error {
	permissions, err := s.roles.RolePermissions(ctx, user.TenantID.String(), EffectiveRole(user))
	if err != nil {
		return err
	}
	user.Permissions = permissions
	return nil
}

// EffectiveRole returns the role that decides a user's permissions.
func EffectiveRole(user *domain.User) string {
	if user.Role != "" {
		return user.Role
	}
	return user.TenantRole
}

// Logout ends the session and revokes the refresh token.
func (s *AuthService) Logout(ctx context.Context, userID, sessionID string) error {
	if sessionID != "" {
		session, err := s.sessionService.GetSession(ctx, sessionID)
		if err == nil && session.UserID == userID {
			if err := s.sessionService.DeleteSession(ctx, sessionID); err != nil {
				return err
			}
		}
	}
	return s.tokenService.RevokeRefreshToken(ctx, userID)
}

// RefreshToken exchanges a refresh token for a new pair, with the user's current role.
func (s *AuthService) RefreshToken(ctx context.Context, refreshToken string) (*TokenPair, error) {
	claims, err := s.tokenService.VerifyRefreshToken(ctx, refreshToken)
	if err != nil {
		return nil, err
	}
	user, err := s.userStore.FindByID(ctx, claims.TenantID, claims.UserID)
	if err != nil {
		return nil, err
	}
	if user == nil || user.Status != domain.UserStatusActive {
		return nil, apperr.Unauthorized("this account is not active")
	}
	if err := s.applyPermissions(ctx, user); err != nil {
		return nil, err
	}
	return s.tokenService.GenerateTokenPair(user)
}

// ChangePassword sets a new password after checking the current one.
func (s *AuthService) ChangePassword(ctx context.Context, tenantID, userID, currentPassword, newPassword string) error {
	user, err := s.GetUser(ctx, tenantID, userID)
	if err != nil {
		return err
	}
	allowed, _, err := s.rateLimiter.Allow(ctx, "change-password:"+userID, s.config.MaxLoginAttempts, s.config.LockoutDuration)
	if err != nil {
		return err
	}
	if !allowed {
		return apperr.TooManyRequests("too many attempts, try again later")
	}
	if !user.VerifyPassword(currentPassword) {
		return apperr.InvalidArgument("current password is incorrect")
	}
	return s.setPassword(ctx, user, newPassword)
}

func (s *AuthService) setPassword(ctx context.Context, user *domain.User, password string) error {
	if err := s.validatePassword(password); err != nil {
		return apperr.InvalidArgument("%s", err)
	}
	if err := user.SetPassword(password); err != nil {
		return fmt.Errorf("failed to set password: %w", err)
	}
	if err := s.userStore.Update(ctx, user); err != nil {
		return err
	}
	return s.tokenService.RevokeRefreshToken(ctx, user.ID.String())
}

// RequestPasswordReset sends a reset link if the account exists. The caller must not
// tell the visitor which case it was.
func (s *AuthService) RequestPasswordReset(ctx context.Context, tenantID, email string) error {
	email = normalizeEmail(email)
	allowed, _, err := s.rateLimiter.Allow(ctx, fmt.Sprintf("reset:%s:%s", tenantID, email), 3, resetTokenTTL)
	if err != nil {
		return err
	}
	if !allowed {
		return nil
	}
	user, err := s.userStore.FindByEmail(ctx, email, tenantID)
	if err != nil || user == nil {
		return err
	}
	if user.Status == domain.UserStatusInactive || user.Status == domain.UserStatusSuspended {
		return nil
	}
	_, err = s.sendPasswordLink(ctx, user, resetTokenTTL)
	return err
}

func (s *AuthService) sendPasswordLink(ctx context.Context, user *domain.User, ttl time.Duration) (string, error) {
	token := generateSecureToken(32)
	value := user.TenantID.String() + ":" + user.ID.String()
	if err := s.redis.Set(ctx, resetKey(token), value, ttl); err != nil {
		return "", fmt.Errorf("failed to store password link: %w", err)
	}
	if err := s.mailer.SendPasswordLink(ctx, user.Email, token); err != nil {
		s.logger.Error("Failed to send password link", "user_id", user.ID.String(), "error", err)
	}
	return token, nil
}

// ResetPassword sets a password with the token from a link. A token works once.
func (s *AuthService) ResetPassword(ctx context.Context, token, newPassword string) error {
	invalid := apperr.InvalidArgument("this link is invalid or has expired")
	value, err := s.redis.Get(ctx, resetKey(token))
	if err != nil {
		return err
	}
	tenantID, userID, ok := strings.Cut(value, ":")
	if !ok {
		return invalid
	}
	user, err := s.userStore.FindByID(ctx, tenantID, userID)
	if err != nil {
		return err
	}
	if user == nil || user.Status == domain.UserStatusInactive || user.Status == domain.UserStatusSuspended {
		return invalid
	}
	if err := s.validatePassword(newPassword); err != nil {
		return apperr.InvalidArgument("%s", err)
	}
	if err := s.redis.Del(ctx, resetKey(token)); err != nil {
		return fmt.Errorf("failed to use password link: %w", err)
	}
	user.Unlock() // also activates an invited user
	return s.setPassword(ctx, user, newPassword)
}

// GetUser returns a user of a tenant.
func (s *AuthService) GetUser(ctx context.Context, tenantID, userID string) (*domain.User, error) {
	user, err := s.userStore.FindByID(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, apperr.NotFound("user not found")
	}
	return user, nil
}

// SaveUser stores changes made by an administrator and signs the user out, so that a
// new role or status takes effect as soon as the current access token expires.
func (s *AuthService) SaveUser(ctx context.Context, user *domain.User) error {
	user.UpdatedAt = time.Now().UTC()
	if err := s.userStore.Update(ctx, user); err != nil {
		return err
	}
	return s.tokenService.RevokeRefreshToken(ctx, user.ID.String())
}

// DeleteUser removes an account.
func (s *AuthService) DeleteUser(ctx context.Context, tenantID, userID string) error {
	if err := s.userStore.Delete(ctx, tenantID, userID); err != nil {
		return err
	}
	return s.tokenService.RevokeRefreshToken(ctx, userID)
}

func (s *AuthService) validatePassword(password string) error {
	if len(password) > maxPasswordBytes {
		return fmt.Errorf("password must be at most %d bytes", maxPasswordBytes)
	}
	if len(password) < s.config.PasswordMinLength {
		return fmt.Errorf("password must be at least %d characters", s.config.PasswordMinLength)
	}

	if s.config.PasswordRequireUpper {
		if !regexp.MustCompile(`[A-Z]`).MatchString(password) {
			return fmt.Errorf("password must contain at least one uppercase letter")
		}
	}

	if s.config.PasswordRequireLower {
		if !regexp.MustCompile(`[a-z]`).MatchString(password) {
			return fmt.Errorf("password must contain at least one lowercase letter")
		}
	}

	if s.config.PasswordRequireNumber {
		if !regexp.MustCompile(`[0-9]`).MatchString(password) {
			return fmt.Errorf("password must contain at least one number")
		}
	}

	if s.config.PasswordRequireSpecial {
		if !regexp.MustCompile(`[!@#$%^&*(),.?":{}|<>]`).MatchString(password) {
			return fmt.Errorf("password must contain at least one special character")
		}
	}

	return nil
}

var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("no such user"), bcrypt.DefaultCost)

func normalizeEmail(email string) string { return strings.ToLower(strings.TrimSpace(email)) }

// resetKey hashes the token, so that reading Redis does not reveal usable links.
func resetKey(token string) string {
	sum := sha256.Sum256([]byte(token))
	return "password-link:" + hex.EncodeToString(sum[:])
}

// Role is a named set of permissions.
type Role struct {
	Name        string   `json:"name" bson:"name"`
	Description string   `json:"description" bson:"description"`
	Permissions []string `json:"permissions" bson:"permissions"`
	BuiltIn     bool     `json:"builtIn" bson:"-"`
}

// Modules and Actions make up the permissions, e.g. "client:read".
var (
	Modules = []string{"client", "product", "inventory", "warehouse", "order", "invoice", "payment", "purchase", "time", "document", "analytics", "user", "company"}
	Actions = []string{"read", "write", "delete"}
)

// BuiltInRoles exist in every tenant and cannot be changed.
var BuiltInRoles = []Role{
	{Name: "admin", Description: "Full access", Permissions: []string{"*"}, BuiltIn: true},
	{Name: "manager", Description: "Full access except managing users", BuiltIn: true,
		Permissions: append([]string{"*:read"}, businessPermissions("write", "delete")...)},
	{Name: "user", Description: "Can view and edit, but not delete or refund", BuiltIn: true,
		Permissions: append([]string{"*:read"}, businessPermissions("write")...)},
	{Name: "viewer", Description: "Read-only access", Permissions: []string{"*:read"}, BuiltIn: true},
}

func businessPermissions(actions ...string) []string {
	var permissions []string
	for _, module := range Modules {
		if module == "user" || module == "analytics" || module == "company" {
			continue
		}
		for _, action := range actions {
			permissions = append(permissions, module+":"+action)
		}
	}
	return permissions
}

// BuiltInRole returns a built-in role by name.
func BuiltInRole(name string) (Role, bool) {
	i := slices.IndexFunc(BuiltInRoles, func(r Role) bool { return r.Name == name })
	if i < 0 {
		return Role{}, false
	}
	return BuiltInRoles[i], true
}

// ValidPermission reports whether a custom role may contain a permission.
func ValidPermission(permission string) bool {
	module, action, ok := strings.Cut(permission, ":")
	return ok && slices.Contains(Modules, module) && slices.Contains(Actions, action)
}
