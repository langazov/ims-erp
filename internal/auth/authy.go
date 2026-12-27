package auth

import (
	"cmp"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/google/uuid"
	"golang.org/x/oauth2"

	"github.com/ims-erp/system/internal/config"
	"github.com/ims-erp/system/internal/domain"
	apperr "github.com/ims-erp/system/pkg/errors"
)

// Ways to sign in. Both is for moving from one to the other.
const (
	ModeLocal = "local"
	ModeBoth  = "both"
	ModeAuthy = "authy"
)

const (
	authyLoginTTL   = 10 * time.Minute // for typing the password and the 2FA code
	authyCodeTTL    = time.Minute
	authyTimeout    = 10 * time.Second
	authyLockTTL    = 3 * authyTimeout // longer than anything done while holding the lock
	authySessionTTL = 30 * 24 * time.Hour
	maxAuthyAnswer  = 1 << 20
)

// Locker lets one instance at a time work on something.
type Locker interface {
	Lock(ctx context.Context, key string, ttl time.Duration) (bool, error)
	Unlock(ctx context.Context, key string) error
}

// ActivityLog records what happened to a user.
type ActivityLog interface {
	RecordUser(ctx context.Context, user *domain.User, action, detail string)
}

// Authy signs people in with IMS Authy, an OpenID Connect server. Its tokens never reach
// the browser: they are exchanged for the ERP's own.
type Authy struct {
	config   config.AuthyConfig
	redirect string
	client   *http.Client
	store    RedisClient
	locks    Locker
	activity ActivityLog
	seal     cipher.AEAD

	mu    sync.Mutex // protects found
	found *authyServer
}

// authyServer is what IMS Authy says about itself.
type authyServer struct {
	oauth      oauth2.Config
	verifier   *oidc.IDTokenVerifier
	revocation string
}

// NewAuthy returns nil if people sign in with their ERP password only. It does not
// contact IMS Authy, so the ERP also starts while that is down.
func NewAuthy(cfg *config.Config, store RedisClient, locks Locker, activity ActivityLog) (*Authy, error) {
	c := cfg.Authy
	switch c.Mode {
	case "", ModeLocal:
		return nil, nil
	case ModeBoth, ModeAuthy:
	default:
		return nil, fmt.Errorf("authy.mode must be local, both or authy, not %q", c.Mode)
	}
	if c.Issuer == "" || c.ClientID == "" || c.ClientSecret == "" {
		return nil, errors.New("authy.issuer, authy.client_id and authy.client_secret are required if authy.mode is not local")
	}
	if c.Mode == ModeAuthy && c.EmergencyUser == "" {
		return nil, errors.New("authy.emergency_user is required if authy.mode is authy: nobody could sign in while IMS Authy is down")
	}
	c.EmergencyUser = normalizeEmail(c.EmergencyUser)
	if _, err := uuid.Parse(c.TenantID); err != nil {
		return nil, fmt.Errorf("invalid authy.tenant_id: %w", err)
	}
	redirect := cmp.Or(c.RedirectURL, strings.TrimSuffix(cfg.App.PublicURL, "/")+"/api/v1/auth/authy/callback")
	for _, address := range []string{c.Issuer, redirect} {
		u, err := url.Parse(address)
		if err != nil || u.Host == "" || u.Scheme != "https" && (u.Scheme != "http" || cfg.App.Environment == "production") {
			return nil, fmt.Errorf("%q must be an https address", address)
		}
	}
	key := sha256.Sum256([]byte("authy-sessions:" + cfg.Auth.JWT_SECRET))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return nil, fmt.Errorf("failed to prepare encryption: %w", err)
	}
	seal, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("failed to prepare encryption: %w", err)
	}
	return &Authy{config: c, redirect: redirect, store: store, locks: locks, activity: activity, seal: seal,
		client: &http.Client{Timeout: authyTimeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}

var errAuthyDown = apperr.ServiceUnavailable("IMS Authy cannot be reached, try again in a moment")

// server asks IMS Authy for its addresses and keys once.
func (a *Authy) server(ctx context.Context) (*authyServer, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.found != nil {
		return a.found, nil
	}
	provider, err := oidc.NewProvider(oidc.ClientContext(ctx, a.client), a.config.Issuer)
	if err != nil {
		return nil, fmt.Errorf("failed to read the settings of IMS Authy: %w", err)
	}
	var more struct {
		Keys       string `json:"jwks_uri"`
		Revocation string `json:"revocation_endpoint"`
	}
	if err := provider.Claims(&more); err != nil {
		return nil, fmt.Errorf("failed to read the settings of IMS Authy: %w", err)
	}
	endpoint := provider.Endpoint()
	endpoint.AuthStyle = oauth2.AuthStyleInHeader
	issuer, _ := url.Parse(a.config.Issuer) // checked in NewAuthy
	for _, address := range []string{endpoint.AuthURL, endpoint.TokenURL, more.Keys, more.Revocation} {
		if u, err := url.Parse(address); err != nil || u.Scheme != issuer.Scheme || u.Host != issuer.Host {
			return nil, fmt.Errorf("IMS Authy names an address on another server: %q", address)
		}
	}
	a.found = &authyServer{
		oauth: oauth2.Config{ClientID: a.config.ClientID, ClientSecret: a.config.ClientSecret, RedirectURL: a.redirect, Endpoint: endpoint,
			Scopes: append([]string{oidc.ScopeOpenID, "profile", "email"}, Scopes()...)},
		verifier:   provider.Verifier(&oidc.Config{ClientID: a.config.ClientID, SupportedSigningAlgs: []string{oidc.ES256}}),
		revocation: more.Revocation,
	}
	return a.found, nil
}

// authyLogin is a sign-in that someone started.
type authyLogin struct {
	Nonce     string `json:"nonce"`
	Verifier  string `json:"verifier"`  // proves to IMS Authy that we asked for the code
	Challenge string `json:"challenge"` // the browser proves with it that it started the sign-in
}

// authyIdentity is what IMS Authy says about a person.
type authyIdentity struct {
	Subject       string   `json:"sub"`
	Email         string   `json:"email"`
	EmailVerified bool     `json:"email_verified"`
	Name          string   `json:"name"`
	GivenName     string   `json:"given_name"`
	FamilyName    string   `json:"family_name"`
	Groups        []string `json:"groups"`
	Scopes        []string `json:"scopes"`
	Nonce         string   `json:"nonce"`

	RefreshToken string `json:"refresh_token,omitempty"` // never in a token; only while we store it
}

func hashed(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func challengeFor(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// put stores a value encrypted, because it gives access to someone's account.
func (a *Authy) put(ctx context.Context, key string, value interface{}, ttl time.Duration) error {
	plain, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("failed to encode sign-in: %w", err)
	}
	nonce := make([]byte, a.seal.NonceSize())
	_, _ = rand.Read(nonce)
	return a.store.Set(ctx, key, base64.StdEncoding.EncodeToString(a.seal.Seal(nonce, nonce, plain, []byte(key))), ttl)
}

// get reads what put stored. It returns false if there is nothing usable.
func (a *Authy) get(ctx context.Context, key string, value interface{}) (bool, error) {
	stored, err := a.store.Get(ctx, key)
	if err != nil {
		return false, fmt.Errorf("failed to read sign-in: %w", err)
	}
	data, err := base64.StdEncoding.DecodeString(stored)
	if err != nil || len(data) < a.seal.NonceSize() {
		return false, nil
	}
	plain, err := a.seal.Open(nil, data[:a.seal.NonceSize()], data[a.seal.NonceSize():], []byte(key))
	if err != nil {
		return false, nil
	}
	return json.Unmarshal(plain, value) == nil, nil
}

// take is like get, but only the first caller gets the value.
func (a *Authy) take(ctx context.Context, key string, value interface{}) (bool, error) {
	first, err := a.locks.Lock(ctx, key, authyLoginTTL)
	if err != nil || !first {
		return false, err
	}
	found, err := a.get(ctx, key, value)
	if err != nil {
		return false, err
	}
	return found, a.store.Del(ctx, key)
}

// Start returns the address where the person signs in. The challenge is the SHA-256 of a
// secret that the browser keeps until Finish.
func (a *Authy) Start(ctx context.Context, challenge string) (string, error) {
	if sum, err := base64.RawURLEncoding.DecodeString(challenge); err != nil || len(sum) != sha256.Size {
		return "", apperr.InvalidArgument("start again from the sign-in page")
	}
	server, err := a.server(ctx)
	if err != nil {
		return "", err
	}
	state := oauth2.GenerateVerifier()
	login := authyLogin{Nonce: oauth2.GenerateVerifier(), Verifier: oauth2.GenerateVerifier(), Challenge: challenge}
	if err := a.put(ctx, "authy-login:"+hashed(state), login, authyLoginTTL); err != nil {
		return "", err
	}
	return server.oauth.AuthCodeURL(state, oidc.Nonce(login.Nonce), oauth2.S256ChallengeOption(login.Verifier)), nil
}

// signedIn is a finished sign-in at IMS Authy that waits for the browser to collect it.
type signedIn struct {
	Challenge string        `json:"challenge"`
	Identity  authyIdentity `json:"identity"`
}

// Callback handles the return from IMS Authy. It answers with a code that works once, for
// a minute, and only in the browser that started.
func (a *Authy) Callback(ctx context.Context, state, code string) (string, error) {
	expired := apperr.InvalidArgument("this sign-in has expired, start again")
	var login authyLogin
	if found, err := a.take(ctx, "authy-login:"+hashed(state), &login); err != nil {
		return "", err
	} else if !found || code == "" {
		return "", expired
	}
	server, err := a.server(ctx)
	if err != nil {
		return "", err
	}
	token, err := server.oauth.Exchange(oidc.ClientContext(ctx, a.client), code, oauth2.VerifierOption(login.Verifier))
	if err != nil {
		if refused(err) {
			return "", expired
		}
		return "", fmt.Errorf("failed to exchange the code: %w", err)
	}
	identity, err := a.identify(ctx, server, token)
	if err != nil {
		return "", err
	}
	if subtle.ConstantTimeCompare([]byte(identity.Nonce), []byte(login.Nonce)) != 1 {
		return "", errors.New("the ID token belongs to another sign-in")
	}
	once := generateSecureToken(32)
	if err := a.put(ctx, "authy-code:"+hashed(once), signedIn{login.Challenge, *identity}, authyCodeTTL); err != nil {
		return "", err
	}
	return once, nil
}

// identify checks the ID token that came with an answer.
func (a *Authy) identify(ctx context.Context, server *authyServer, token *oauth2.Token) (*authyIdentity, error) {
	raw, _ := token.Extra("id_token").(string)
	if raw == "" || token.RefreshToken == "" {
		return nil, errors.New("IMS Authy sent no ID token or no refresh token")
	}
	verified, err := server.verifier.Verify(oidc.ClientContext(ctx, a.client), raw)
	if err != nil {
		return nil, fmt.Errorf("failed to check the ID token: %w", err)
	}
	var identity authyIdentity
	if err := verified.Claims(&identity); err != nil {
		return nil, fmt.Errorf("failed to read the ID token: %w", err)
	}
	identity.RefreshToken = token.RefreshToken
	return &identity, nil
}

// refused reports whether IMS Authy answered and said no, unlike an outage or a mistake
// in our own settings.
func refused(err error) bool {
	var answer *oauth2.RetrieveError
	return errors.As(err, &answer) && answer.ErrorCode == "invalid_grant"
}

func (a *Authy) collect(ctx context.Context, code, verifier string) (*authyIdentity, error) {
	var result signedIn
	found, err := a.take(ctx, "authy-code:"+hashed(code), &result)
	if err != nil {
		return nil, err
	}
	if !found || subtle.ConstantTimeCompare([]byte(challengeFor(verifier)), []byte(result.Challenge)) != 1 {
		return nil, apperr.InvalidArgument("this sign-in has expired, start again")
	}
	return &result.Identity, nil
}

func sessionKey(sessionID string) string { return "authy-session:" + hashed(sessionID) }

// renew asks IMS Authy for new tokens, which also checks the account, its groups and its
// scopes again. The caller holds the lock of the session: each refresh token works once,
// and using one twice ends all sessions of the person.
func (a *Authy) renew(ctx context.Context, sessionID, subject string) (*authyIdentity, error) {
	ended := apperr.Unauthorized("your session has expired, sign in again")
	var refreshToken string
	if found, err := a.get(ctx, sessionKey(sessionID), &refreshToken); err != nil {
		return nil, err
	} else if !found {
		return nil, ended
	}
	server, err := a.server(ctx)
	if err != nil {
		return nil, err
	}
	token, err := server.oauth.TokenSource(oidc.ClientContext(ctx, a.client), &oauth2.Token{RefreshToken: refreshToken}).Token()
	if err != nil {
		if refused(err) {
			return nil, errors.Join(ended, a.store.Del(ctx, sessionKey(sessionID)))
		}
		return nil, fmt.Errorf("failed to renew the session: %w", err)
	}
	if token.RefreshToken != "" { // first of all, because the old one is used up
		if err := a.put(ctx, sessionKey(sessionID), token.RefreshToken, authySessionTTL); err != nil {
			return nil, err
		}
	}
	identity, err := a.identify(ctx, server, token)
	if err != nil {
		return nil, err
	}
	if identity.Subject != subject {
		return nil, errors.New("IMS Authy answered for another person")
	}
	return identity, nil
}

// lock waits until nobody else works on a session.
func (a *Authy) lock(ctx context.Context, sessionID string) (func(), error) {
	key := sessionKey(sessionID)
	for {
		ok, err := a.locks.Lock(ctx, key, authyLockTTL)
		if err != nil {
			return nil, err
		}
		if ok {
			return func() { _ = a.locks.Unlock(context.WithoutCancel(ctx), key) }, nil
		}
		select {
		case <-ctx.Done():
			return nil, errAuthyDown
		case <-time.After(50 * time.Millisecond):
		}
	}
}

// revoke ends a session at IMS Authy.
func (a *Authy) revoke(ctx context.Context, refreshToken string) error {
	server, err := a.server(ctx)
	if err != nil {
		return err
	}
	form := url.Values{"token": {refreshToken}, "token_type_hint": {"refresh_token"}}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, server.revocation, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("failed to end the session: %w", err)
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.SetBasicAuth(url.QueryEscape(a.config.ClientID), url.QueryEscape(a.config.ClientSecret))
	response, err := a.client.Do(request)
	if err != nil {
		return fmt.Errorf("failed to end the session: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("failed to end the session: IMS Authy answered %d", response.StatusCode)
	}
	return nil
}

// UseAuthy lets people sign in with IMS Authy. Authy may be nil.
func (s *AuthService) UseAuthy(authy *Authy) { s.authy = authy }

// SignInOptions tells the sign-in page what to offer.
type SignInOptions struct {
	Local bool `json:"local"`
	Authy bool `json:"authy"`
}

// SignInOptions returns the ways to sign in.
func (s *AuthService) SignInOptions() SignInOptions {
	return SignInOptions{Local: s.authy == nil || s.authy.config.Mode == ModeBoth, Authy: s.authy != nil}
}

// AuthyURL is where groups and people are managed, for a link.
func (s *AuthService) AuthyURL() string {
	if s.authy == nil {
		return ""
	}
	return s.authy.config.ConsoleURL
}

// mayUsePassword reports whether someone may still use an ERP password. Other tenants than the
// one that belongs to IMS Authy are not affected.
func (s *AuthService) mayUsePassword(tenantID, email string) bool {
	return s.authy == nil || s.authy.config.Mode != ModeAuthy || tenantID != s.authy.config.TenantID || normalizeEmail(email) == s.authy.config.EmergencyUser
}

// IsEmergency reports whether a user must stay able to sign in while IMS Authy is down.
func (s *AuthService) IsEmergency(user *domain.User) bool {
	return s.authy != nil && s.authy.config.EmergencyUser != "" && user.TenantID.String() == s.authy.config.TenantID && user.Email == s.authy.config.EmergencyUser
}

// StartAuthy returns the address of IMS Authy to send the browser to.
func (s *AuthService) StartAuthy(ctx context.Context, challenge string) (string, error) {
	if s.authy == nil {
		return "", apperr.NotFound("signing in with IMS Authy is not set up")
	}
	address, err := s.authy.Start(ctx, challenge)
	return address, s.authyFault(err)
}

// AuthyCallback handles the return from IMS Authy, see Authy.Callback.
func (s *AuthService) AuthyCallback(ctx context.Context, state, code string) (string, error) {
	if s.authy == nil {
		return "", apperr.NotFound("signing in with IMS Authy is not set up")
	}
	once, err := s.authy.Callback(ctx, state, code)
	return once, s.authyFault(err)
}

// authyFault logs what went wrong with IMS Authy and hides it from the visitor.
func (s *AuthService) authyFault(err error) error {
	var known *apperr.Error
	if err == nil || errors.As(err, &known) {
		return err
	}
	s.logger.Error("IMS Authy failed", "error", err)
	return errAuthyDown
}

// LoginAuthy starts an ERP session with the code from the callback.
func (s *AuthService) LoginAuthy(ctx context.Context, code, verifier, ipAddress, userAgent string) (*LoginResponse, error) {
	if s.authy == nil {
		return nil, apperr.NotFound("signing in with IMS Authy is not set up")
	}
	ctx = context.WithoutCancel(ctx) // the code works once, so finish what has begun
	identity, err := s.authy.collect(ctx, code, verifier)
	if err != nil {
		return nil, s.authyFault(err)
	}
	response, err := s.loginAuthy(ctx, identity, ipAddress, userAgent)
	if err != nil {
		s.revokeAuthy(ctx, identity.RefreshToken)
	}
	return response, err
}

func (s *AuthService) loginAuthy(ctx context.Context, identity *authyIdentity, ipAddress, userAgent string) (*LoginResponse, error) {
	permissions := PermissionsFromScopes(identity.Scopes)
	if len(permissions) == 0 {
		s.logger.Warn("Sign-in without access to the ERP", "authy_subject", identity.Subject)
		return nil, apperr.Forbidden("your IMS Authy account has no access to the ERP, ask an administrator to put you in an ERP group")
	}
	user, linked, err := s.authyUser(ctx, identity)
	if err != nil {
		return nil, err
	}
	generation, err := s.tokenService.Generation(ctx, user.ID.String())
	if err != nil {
		return nil, err
	}
	// Read again after the generation, so that a block made meanwhile counts
	if user, err = s.GetUser(ctx, user.TenantID.String(), user.ID.String()); err != nil {
		return nil, err
	}
	if blocked(user) {
		return nil, apperr.Forbidden("this account is not active")
	}
	changed := s.applyIdentity(user, identity, permissions)
	now := time.Now().UTC()
	user.LastLoginAt = &now
	if user.Status == domain.UserStatusPending { // an invitation is no longer needed
		user.Status = domain.UserStatusActive
	}
	if err := s.saveAuthyUser(ctx, user); err != nil {
		return nil, err
	}

	session, err := s.sessionService.CreateSession(ctx, user.ID.String(), user.TenantID.String(), "", ipAddress, userAgent)
	if err != nil {
		return nil, err
	}
	if err := s.authy.put(ctx, sessionKey(session.SessionID), identity.RefreshToken, authySessionTTL); err != nil {
		return nil, err
	}
	user.Permissions = permissions
	tokens, err := s.tokenService.generateTokenPair(ctx, user, session.SessionID, generation, true)
	if err != nil {
		return nil, err
	}
	if linked {
		s.authy.activity.RecordUser(ctx, user, "linked", "")
	}
	s.authy.activity.RecordUser(ctx, user, "signed_in", "")
	if changed && !linked {
		s.authy.activity.RecordUser(ctx, user, "access_changed", strings.Join(identity.Groups, ", "))
	}
	s.logger.Info("User signed in with IMS Authy", "user_id", user.ID.String(), "tenant_id", user.TenantID.String())
	return &LoginResponse{User: user, Tokens: tokens, SessionID: session.SessionID}, nil
}

// blocked reports whether the ERP refuses someone. A lock after wrong passwords does not
// count, since no password is involved.
func blocked(user *domain.User) bool {
	return user.Status == domain.UserStatusInactive || user.Status == domain.UserStatusSuspended
}

// authyUser finds the ERP user of a person, or creates one. It reports whether they are
// linked for the first time.
func (s *AuthService) authyUser(ctx context.Context, identity *authyIdentity) (*domain.User, bool, error) {
	issuer, tenantID := s.authy.config.Issuer, s.authy.config.TenantID
	user, err := s.userStore.FindByAuthy(ctx, tenantID, issuer, identity.Subject)
	if err != nil || user != nil {
		return user, false, err
	}
	email := normalizeEmail(identity.Email)
	if email == "" {
		return nil, false, apperr.Forbidden("your IMS Authy account has no email address")
	}
	if user, err = s.userStore.FindByEmail(ctx, email, tenantID); err != nil {
		return nil, false, err
	}
	if user == nil {
		user = &domain.User{ID: uuid.New(), TenantID: uuid.MustParse(tenantID), Email: email, Status: domain.UserStatusActive, Permissions: []string{},
			AuthyIssuer: issuer, AuthySubject: identity.Subject, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC()}
		return user, true, s.userStore.Create(ctx, user)
	}
	if !identity.EmailVerified || user.AuthySubject != "" {
		// Otherwise anyone could take over a user by typing their email into IMS Authy
		user.AuthyRequest = &domain.AuthyRequest{Subject: identity.Subject, Name: identity.Name, At: time.Now().UTC()}
		if err := s.userStore.Update(ctx, user); err != nil {
			return nil, false, err
		}
		s.authy.activity.RecordUser(ctx, user, "link_requested", identity.Subject)
		return nil, false, apperr.Forbidden("the ERP already has a user with your email, an administrator must confirm that it is you")
	}
	user.AuthyIssuer, user.AuthySubject, user.AuthyRequest = issuer, identity.Subject, nil
	return user, true, s.userStore.Update(ctx, user)
}

// applyIdentity copies what IMS Authy says to the ERP user, and reports whether the
// permissions changed.
func (s *AuthService) applyIdentity(user *domain.User, identity *authyIdentity, permissions []string) bool {
	first, last := identity.GivenName, identity.FamilyName
	if first == "" && last == "" {
		first, last, _ = strings.Cut(strings.TrimSpace(identity.Name), " ")
	}
	if first != "" || last != "" {
		user.FirstName, user.LastName = first, last
	}
	if email := normalizeEmail(identity.Email); email != "" && identity.EmailVerified {
		user.Email = email
	}
	changed := !slices.Equal(user.AuthyPermissions, permissions)
	user.AuthyGroups, user.AuthyPermissions, user.UpdatedAt = identity.Groups, permissions, time.Now().UTC()
	return changed
}

// saveAuthyUser keeps the old email if another ERP user has the new one.
func (s *AuthService) saveAuthyUser(ctx context.Context, user *domain.User) error {
	err := s.userStore.Update(ctx, user)
	if !apperr.Is(err, apperr.CodeAlreadyExists) {
		return err
	}
	stored, err := s.GetUser(ctx, user.TenantID.String(), user.ID.String())
	if err != nil {
		return err
	}
	s.logger.Warn("Another user has the new email of this one", "user_id", user.ID.String())
	user.Email = stored.Email
	return s.userStore.Update(ctx, user)
}

// refreshAuthy renews an ERP session through IMS Authy.
func (s *AuthService) refreshAuthy(ctx context.Context, refreshToken string, claims *TokenClaims) (*TokenPair, error) {
	if s.authy == nil {
		return nil, apperr.Unauthorized("your session has expired, sign in again")
	}
	// If the browser goes away in between, the new token must still be stored
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*authyTimeout)
	defer cancel()
	unlock, err := s.authy.lock(ctx, claims.SessionID)
	if err != nil {
		return nil, s.authyFault(err)
	}
	defer unlock()
	// Someone else may have used the token while we waited
	if claims, err = s.tokenService.VerifyRefreshToken(ctx, refreshToken); err != nil {
		return nil, err
	}
	user, err := s.userStore.FindByID(ctx, claims.TenantID, claims.UserID)
	if err != nil {
		return nil, err
	}
	if user == nil || blocked(user) || user.AuthySubject == "" || user.AuthyIssuer != s.authy.config.Issuer {
		return nil, apperr.Unauthorized("this account is not active")
	}
	identity, err := s.authy.renew(ctx, claims.SessionID, user.AuthySubject)
	if apperr.Is(err, apperr.CodeUnauthorized) {
		return nil, errors.Join(err, s.tokenService.RevokeSession(ctx, claims.UserID, claims.SessionID))
	}
	if err != nil {
		return nil, s.authyFault(err)
	}
	permissions := PermissionsFromScopes(identity.Scopes)
	if s.applyIdentity(user, identity, permissions) {
		if err := s.saveAuthyUser(ctx, user); err != nil {
			return nil, err
		}
		s.authy.activity.RecordUser(ctx, user, "access_changed", strings.Join(identity.Groups, ", "))
	}
	if len(permissions) == 0 {
		s.endAuthy(ctx, claims.SessionID)
		return nil, errors.Join(apperr.Unauthorized("your IMS Authy account has no access to the ERP, ask an administrator to put you in an ERP group"),
			s.tokenService.RevokeSession(ctx, claims.UserID, claims.SessionID))
	}
	user.Permissions = permissions
	return s.tokenService.generateTokenPair(ctx, user, claims.SessionID, claims.Generation, true)
}

// endAuthy ends a session at IMS Authy, if it was started there.
func (s *AuthService) endAuthy(ctx context.Context, sessionID string) {
	if s.authy == nil {
		return
	}
	var refreshToken string
	if found, err := s.authy.get(ctx, sessionKey(sessionID), &refreshToken); err != nil || !found {
		return
	}
	if err := s.authy.store.Del(ctx, sessionKey(sessionID)); err != nil {
		s.logger.Error("Failed to forget a session", "error", err)
	}
	s.revokeAuthy(ctx, refreshToken)
}

// revokeAuthy runs in the background: signing out must not wait for IMS Authy.
func (s *AuthService) revokeAuthy(ctx context.Context, refreshToken string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), authyTimeout)
	go func() {
		defer cancel()
		if err := s.authy.revoke(ctx, refreshToken); err != nil {
			s.logger.Warn("Failed to end a session at IMS Authy", "error", err)
		}
	}()
}

// LinkAuthy connects a user to the IMS Authy account that asked for it. The subject must
// be the one that the administrator saw.
func (s *AuthService) LinkAuthy(ctx context.Context, user *domain.User, subject string) error {
	if s.authy == nil || user.TenantID.String() != s.authy.config.TenantID || user.AuthyRequest == nil || subject == "" || user.AuthyRequest.Subject != subject {
		return apperr.Conflict("nobody asked for this link any more, reload the page")
	}
	user.AuthyIssuer, user.AuthySubject, user.AuthyRequest = s.authy.config.Issuer, subject, nil
	user.AuthyGroups, user.AuthyPermissions = nil, nil // known after the next sign-in
	return s.SaveUser(ctx, user)
}

// UnlinkAuthy separates a user from their IMS Authy account.
func (s *AuthService) UnlinkAuthy(ctx context.Context, user *domain.User) error {
	user.AuthyIssuer, user.AuthySubject, user.AuthyRequest, user.AuthyGroups, user.AuthyPermissions = "", "", nil, nil, nil
	return s.SaveUser(ctx, user)
}
