package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/ims-erp/system/internal/config"
	"github.com/ims-erp/system/internal/domain"
	apperr "github.com/ims-erp/system/pkg/errors"
	"github.com/ims-erp/system/pkg/logger"
)

type JWTService struct {
	config    *config.AuthConfig
	logger    *logger.Logger
	jwtSecret []byte
	jwtParser *jwt.Parser
}

type TokenClaims struct {
	jwt.RegisteredClaims
	UserID      string   `json:"userId"`
	TenantID    string   `json:"tenantId"`
	Email       string   `json:"email"`
	Role        string   `json:"role"`
	TenantRole  string   `json:"tenantRole"`
	Permissions []string `json:"permissions"`
	Use         string   `json:"use"`
	SessionID   string   `json:"sid,omitempty"`
	Generation  string   `json:"gen,omitempty"`   // of a refresh token, see RevokeAllSessions
	Authy       bool     `json:"authy,omitempty"` // the session was started with IMS Authy
}

// Token uses. A refresh token must never be accepted as an access token.
const (
	tokenUseAccess  = "access"
	tokenUseRefresh = "refresh"
)

type TokenPair struct {
	AccessToken  string    `json:"accessToken"`
	RefreshToken string    `json:"refreshToken"`
	TokenType    string    `json:"tokenType"`
	ExpiresIn    int       `json:"expiresIn"`
	ExpiresAt    time.Time `json:"expiresAt"`
}

type TokenService struct {
	jwtService *JWTService
	redis      RedisClient
	logger     *logger.Logger
	config     *config.AuthConfig
}

type RedisClient interface {
	Set(ctx context.Context, key string, value interface{}, expiration time.Duration) error
	Get(ctx context.Context, key string) (string, error)
	Del(ctx context.Context, keys ...string) error
}

func NewTokenService(cfg *config.AuthConfig, redisClient RedisClient, log *logger.Logger) *TokenService {
	return &TokenService{
		jwtService: NewJWTService(cfg, log),
		redis:      redisClient,
		logger:     log,
		config:     cfg,
	}
}

func NewJWTService(cfg *config.AuthConfig, log *logger.Logger) *JWTService {
	return &JWTService{
		config:    cfg,
		logger:    log,
		jwtSecret: []byte(cfg.JWT_SECRET),
		jwtParser: jwt.NewParser(
			jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
			jwt.WithIssuer(cfg.JWT_ISSUER),
			jwt.WithExpirationRequired(),
		),
	}
}

func (s *JWTService) GenerateAccessToken(user *domain.User) (string, time.Time, error) {
	return s.accessToken(user, "", false)
}

func (s *JWTService) accessToken(user *domain.User, sessionID string, authy bool) (string, time.Time, error) {
	expiresAt := time.Now().UTC().Add(s.config.AccessTokenExpiry)

	claims := TokenClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID.String(),
			Issuer:    s.config.JWT_ISSUER,
			Audience:  jwt.ClaimStrings{user.TenantID.String()},
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
			NotBefore: jwt.NewNumericDate(time.Now().UTC()),
			ID:        uuid.New().String(),
		},
		UserID:      user.ID.String(),
		TenantID:    user.TenantID.String(),
		Email:       user.Email,
		Role:        user.Role,
		TenantRole:  user.TenantRole,
		Permissions: user.Permissions,
		Use:         tokenUseAccess,
		SessionID:   sessionID,
		Authy:       authy,
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signedToken, err := token.SignedString(s.jwtSecret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("failed to sign token: %w", err)
	}

	return signedToken, expiresAt, nil
}

func (s *JWTService) refreshToken(userID, tenantID, sessionID, generation string, authy bool) (string, time.Time, error) {
	expiresAt := time.Now().UTC().Add(s.config.RefreshTokenExpiry)

	claims := TokenClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID,
			Issuer:    s.config.JWT_ISSUER,
			Audience:  jwt.ClaimStrings{tenantID},
			ExpiresAt: jwt.NewNumericDate(expiresAt),
			IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
			NotBefore: jwt.NewNumericDate(time.Now().UTC()),
			ID:        uuid.New().String(),
		},
		UserID:     userID,
		TenantID:   tenantID,
		Use:        tokenUseRefresh,
		SessionID:  sessionID,
		Generation: generation,
		Authy:      authy,
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signedToken, err := token.SignedString(s.jwtSecret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("failed to sign refresh token: %w", err)
	}

	return signedToken, expiresAt, nil
}

func (s *JWTService) ValidateToken(tokenString string) (*TokenClaims, error) {
	token, err := s.jwtParser.ParseWithClaims(tokenString, &TokenClaims{}, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return s.jwtSecret, nil
	})

	if err != nil {
		return nil, fmt.Errorf("failed to parse token: %w", err)
	}

	claims, ok := token.Claims.(*TokenClaims)
	if !ok || !token.Valid {
		return nil, fmt.Errorf("invalid token claims")
	}

	return claims, nil
}

// ValidateAccessToken checks a token that a caller sent to use the API.
func (s *JWTService) ValidateAccessToken(tokenString string) (*TokenClaims, error) {
	claims, err := s.ValidateToken(tokenString)
	if err != nil {
		return nil, err
	}
	if claims.Use != tokenUseAccess {
		return nil, fmt.Errorf("not an access token")
	}
	if _, err := uuid.Parse(claims.UserID); err != nil {
		return nil, fmt.Errorf("invalid user in token: %w", err)
	}
	if _, err := uuid.Parse(claims.TenantID); err != nil {
		return nil, fmt.Errorf("invalid tenant in token: %w", err)
	}
	return claims, nil
}

func refreshKey(userID, sessionID string) string { return "refresh:" + userID + ":" + sessionID }

func generationKey(userID string) string { return "refresh-generation:" + userID }

// Generation returns the value that new refresh tokens of a user must carry. Read it
// before checking the user, so that a change made meanwhile also ends the new session.
func (s *TokenService) Generation(ctx context.Context, userID string) (string, error) {
	generation, err := s.redis.Get(ctx, generationKey(userID))
	if err != nil {
		return "", fmt.Errorf("failed to read sessions: %w", err)
	}
	return generation, nil
}

// GenerateTokenPair returns new tokens for a session. They replace its earlier refresh token.
func (s *TokenService) GenerateTokenPair(ctx context.Context, user *domain.User, sessionID, generation string) (*TokenPair, error) {
	return s.generateTokenPair(ctx, user, sessionID, generation, false)
}

func (s *TokenService) generateTokenPair(ctx context.Context, user *domain.User, sessionID, generation string, authy bool) (*TokenPair, error) {
	accessToken, accessExpiresAt, err := s.jwtService.accessToken(user, sessionID, authy)
	if err != nil {
		return nil, err
	}
	refreshToken, _, err := s.jwtService.refreshToken(user.ID.String(), user.TenantID.String(), sessionID, generation, authy)
	if err != nil {
		return nil, err
	}
	if err := s.redis.Set(ctx, refreshKey(user.ID.String(), sessionID), refreshToken, s.config.RefreshTokenExpiry); err != nil {
		return nil, fmt.Errorf("failed to store refresh token: %w", err)
	}
	return &TokenPair{
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		TokenType:    "Bearer",
		ExpiresIn:    int(s.config.AccessTokenExpiry.Seconds()),
		ExpiresAt:    accessExpiresAt,
	}, nil
}

// VerifyRefreshToken checks a refresh token and returns its claims. Each session has one
// valid refresh token: using it or signing out replaces or ends it. Changing the user or
// their password ends all sessions.
func (s *TokenService) VerifyRefreshToken(ctx context.Context, refreshToken string) (*TokenClaims, error) {
	claims, err := s.jwtService.ValidateToken(refreshToken)
	if err != nil || claims.Use != tokenUseRefresh || claims.SessionID == "" {
		return nil, apperr.Unauthorized("invalid refresh token")
	}
	generation, err := s.Generation(ctx, claims.UserID)
	if err != nil {
		return nil, err
	}
	stored, err := s.redis.Get(ctx, refreshKey(claims.UserID, claims.SessionID))
	if err != nil {
		return nil, fmt.Errorf("failed to read refresh token: %w", err)
	}
	if generation != "" && generation != claims.Generation || subtle.ConstantTimeCompare([]byte(stored), []byte(refreshToken)) != 1 {
		return nil, apperr.Unauthorized("refresh token has been revoked")
	}
	return claims, nil
}

// RevokeSession ends one session of a user.
func (s *TokenService) RevokeSession(ctx context.Context, userID, sessionID string) error {
	return s.redis.Del(ctx, refreshKey(userID, sessionID))
}

// RevokeAllSessions makes every refresh token that the user has now useless. The new
// generation only has to be remembered until the last of them expires.
func (s *TokenService) RevokeAllSessions(ctx context.Context, userID string) error {
	return s.redis.Set(ctx, generationKey(userID), generateSecureToken(16), s.config.RefreshTokenExpiry)
}

func (s *TokenService) IsTokenBlacklisted(ctx context.Context, tokenID string) (bool, error) {
	key := fmt.Sprintf("access:blacklist:%s", tokenID)
	result, err := s.redis.Get(ctx, key)
	if err != nil {
		return false, err
	}
	return result == "true", nil
}

func (s *TokenService) BlacklistToken(ctx context.Context, tokenID string, ttl time.Duration) error {
	key := fmt.Sprintf("access:blacklist:%s", tokenID)
	return s.redis.Set(ctx, key, "true", ttl)
}

type Session struct {
	SessionID   string    `json:"sessionId"`
	UserID      string    `json:"userId"`
	TenantID    string    `json:"tenantId"`
	AccessToken string    `json:"accessToken"`
	IPAddress   string    `json:"ipAddress"`
	UserAgent   string    `json:"userAgent"`
	CreatedAt   time.Time `json:"createdAt"`
	ExpiresAt   time.Time `json:"expiresAt"`
}

type SessionService struct {
	redis      RedisClient
	logger     *logger.Logger
	sessionTTL time.Duration
}

func NewSessionService(redisClient RedisClient, log *logger.Logger, sessionTTL time.Duration) *SessionService {
	return &SessionService{
		redis:      redisClient,
		logger:     log,
		sessionTTL: sessionTTL,
	}
}

func (s *SessionService) CreateSession(ctx context.Context, userID, tenantID, accessToken, ipAddress, userAgent string) (*Session, error) {
	sessionID := generateSecureToken(32)
	expiresAt := time.Now().UTC().Add(s.sessionTTL)

	session := &Session{
		SessionID:   sessionID,
		UserID:      userID,
		TenantID:    tenantID,
		AccessToken: accessToken,
		IPAddress:   ipAddress,
		UserAgent:   userAgent,
		CreatedAt:   time.Now().UTC(),
		ExpiresAt:   expiresAt,
	}

	data, err := json.Marshal(session)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal session: %w", err)
	}

	key := fmt.Sprintf("session:%s", sessionID)
	if err := s.redis.Set(ctx, key, string(data), s.sessionTTL); err != nil {
		return nil, fmt.Errorf("failed to store session: %w", err)
	}

	return session, nil
}

func (s *SessionService) GetSession(ctx context.Context, sessionID string) (*Session, error) {
	key := fmt.Sprintf("session:%s", sessionID)
	data, err := s.redis.Get(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("session not found: %w", err)
	}

	var session Session
	if err := json.Unmarshal([]byte(data), &session); err != nil {
		return nil, fmt.Errorf("failed to unmarshal session: %w", err)
	}

	return &session, nil
}

func (s *SessionService) DeleteSession(ctx context.Context, sessionID string) error {
	key := fmt.Sprintf("session:%s", sessionID)
	return s.redis.Del(ctx, key)
}

func (s *SessionService) ValidateSession(ctx context.Context, sessionID string) (*Session, error) {
	session, err := s.GetSession(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	if time.Now().UTC().After(session.ExpiresAt) {
		s.DeleteSession(ctx, sessionID)
		return nil, apperr.Unauthorized("session expired")
	}

	return session, nil
}

func generateSecureToken(length int) string {
	b := make([]byte, length)
	rand.Read(b)
	return base64.URLEncoding.EncodeToString(b)
}

func ExtractTokenFromHeader(authHeader string) (string, error) {
	if authHeader == "" {
		return "", fmt.Errorf("authorization header is required")
	}

	parts := strings.SplitN(authHeader, " ", 2)
	if len(parts) != 2 || strings.ToLower(parts[0]) != "bearer" {
		return "", fmt.Errorf("authorization header must be 'Bearer <token>'")
	}

	return parts[1], nil
}
