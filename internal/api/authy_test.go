package api_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ims-erp/system/internal/auth"
	"github.com/ims-erp/system/internal/config"
	"github.com/ims-erp/system/internal/domain"
)

// fakeAuthy behaves like IMS Authy: codes and refresh tokens work once, and using a
// refresh token twice ends every session.
type fakeAuthy struct {
	*httptest.Server
	t   *testing.T
	key *ecdsa.PrivateKey

	mu       sync.Mutex
	person   object
	scopes   []string
	disabled bool
	down     bool
	loseNext bool                // use the refresh token up, but lose the answer
	change   func(jwt.MapClaims) // for wrong tokens
	signWith *ecdsa.PrivateKey
	codes    map[string]url.Values
	refresh  map[string]bool // whether it can still be used
	renewed  int
	revoked  []string
}

func (f *fakeAuthy) set(change func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change()
}

func newFakeAuthy(t *testing.T) *fakeAuthy {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	f := &fakeAuthy{t: t, key: key, signWith: key, codes: map[string]url.Values{}, refresh: map[string]bool{},
		person: object{"sub": "6a89c9c228e2de6aa6e1a001", "email": "Ann@Example.com", "email_verified": true, "given_name": "Ann", "family_name": "Lee", "groups": []string{"ERP Sales"}},
		scopes: []string{"openid", "profile", "email", "erp:order:read", "erp:order:write", "erp:client:read", "erp:spaceship:fly", "erp:*:*", "admin"}}
	mux := http.NewServeMux()
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		if f.down {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		mux.ServeHTTP(w, r)
	}))
	t.Cleanup(f.Close)
	mux.HandleFunc("GET /tenant/one/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(object{"issuer": f.issuer(), "authorization_endpoint": f.URL + "/authorize", "token_endpoint": f.URL + "/token",
			"jwks_uri": f.URL + "/keys", "revocation_endpoint": f.URL + "/revoke", "id_token_signing_alg_values_supported": []string{"ES256"}})
	})
	mux.HandleFunc("GET /keys", func(w http.ResponseWriter, _ *http.Request) {
		point, err := f.key.PublicKey.Bytes()
		assert.NoError(t, err)
		encode := base64.RawURLEncoding.EncodeToString
		_ = json.NewEncoder(w).Encode(object{"keys": []object{{"kty": "EC", "crv": "P-256", "kid": "k", "alg": "ES256", "use": "sig", "x": encode(point[1:33]), "y": encode(point[33:])}}})
	})
	mux.HandleFunc("POST /token", f.token)
	mux.HandleFunc("POST /revoke", func(_ http.ResponseWriter, r *http.Request) { f.revoked = append(f.revoked, r.FormValue("token")) })
	return f
}

func (f *fakeAuthy) issuer() string { return f.URL + "/tenant/one" }

func (f *fakeAuthy) token(w http.ResponseWriter, r *http.Request) {
	refuse := func(code string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadRequest)
		_ = json.NewEncoder(w).Encode(object{"error": code})
	}
	if id, secret, ok := r.BasicAuth(); !ok || id != "erp" || secret != "secret" {
		refuse("invalid_client")
		return
	}
	nonce := ""
	switch r.FormValue("grant_type") {
	case "authorization_code":
		asked, ok := f.codes[r.FormValue("code")]
		delete(f.codes, r.FormValue("code"))
		sum := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		if !ok || asked.Get("redirect_uri") != r.FormValue("redirect_uri") || asked.Get("code_challenge") != base64.RawURLEncoding.EncodeToString(sum[:]) {
			refuse("invalid_grant")
			return
		}
		nonce = asked.Get("nonce")
	case "refresh_token":
		usable, known := f.refresh[r.FormValue("refresh_token")]
		if known && !usable {
			clear(f.refresh)
		}
		if !usable || f.disabled {
			refuse("invalid_grant")
			return
		}
		f.refresh[r.FormValue("refresh_token")] = false
		f.renewed++
	}
	refresh := uuid.NewString()
	f.refresh[refresh] = true
	if f.loseNext {
		f.loseNext = false
		w.WriteHeader(http.StatusBadGateway)
		return
	}
	claims := jwt.MapClaims{"iss": f.issuer(), "aud": "erp", "exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix(), "nonce": nonce, "scopes": f.scopes}
	for name, value := range f.person {
		claims[name] = value
	}
	if f.change != nil {
		f.change(claims)
	}
	token := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	token.Header["kid"] = "k"
	signed, err := token.SignedString(f.signWith)
	assert.NoError(f.t, err)
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(object{"access_token": "opaque", "token_type": "Bearer", "expires_in": 3600, "refresh_token": refresh, "id_token": signed})
}

const emergencyEmail = "emergency@example.com"

func (s *system) emergency() *caller {
	s.t.Helper()
	emergency := s.as(s.tenant, "admin")
	user, err := s.users.FindByID(context.Background(), s.tenant.String(), emergency.id)
	require.NoError(s.t, err)
	user.Email = emergencyEmail
	require.NoError(s.t, s.users.Update(context.Background(), user))
	return emergency
}

func (s *system) useAuthy(f *fakeAuthy, mode string) {
	s.t.Helper()
	cfg := &config.Config{Authy: config.AuthyConfig{Mode: mode, Issuer: f.issuer(), ClientID: "erp", ClientSecret: "secret", TenantID: s.tenant.String(),
		EmergencyUser: emergencyEmail, ConsoleURL: "https://authy.test"}}
	cfg.App.PublicURL, cfg.Auth.JWT_SECRET = "http://erp.test", "test-secret"
	authy, err := auth.NewAuthy(cfg, s.redis, s.redis, s.api)
	require.NoError(s.t, err)
	s.auth.UseAuthy(authy)
}

const browserSecret = "a-secret-that-only-the-browser-knows"

func challenge(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}

// redirected follows a redirect of the ERP by hand.
func (c *caller) redirected(path string) *url.URL {
	c.t.Helper()
	answer := c.send("GET", path, nil)
	require.Equal(c.t, 303, answer.Code, answer.Body)
	to, err := url.Parse(answer.Header().Get("Location"))
	require.NoError(c.t, err)
	return to
}

// approve signs in at the fake and returns the query it sends the browser back with.
func (f *fakeAuthy) approve(address *url.URL) string {
	asked := address.Query()
	code := uuid.NewString()
	f.set(func() { f.codes[code] = asked })
	return url.Values{"code": {code}, "state": {asked.Get("state")}}.Encode()
}

// returned goes to IMS Authy and back, and gives what the sign-in page gets.
func (s *system) returned(f *fakeAuthy) url.Values {
	s.t.Helper()
	visitor := &caller{system: s}
	answer := f.approve(visitor.redirected("/auth/authy/login?challenge=" + challenge(browserSecret)))
	back := visitor.redirected("/auth/authy/callback?" + answer)
	require.Equal(s.t, "http://erp.test/login", back.Scheme+"://"+back.Host+back.Path)
	values, err := url.ParseQuery(back.Fragment)
	require.NoError(s.t, err)
	return values
}

type authySession struct {
	*caller
	refresh string
}

func (s *system) authySignIn(f *fakeAuthy) *authySession {
	s.t.Helper()
	code := s.returned(f).Get("code")
	require.NotEmpty(s.t, code)
	result := (&caller{system: s}).do(200, "POST", "/auth/authy/session", object{"code": code, "verifier": browserSecret})
	return session(s, result)
}

func session(s *system, result object) *authySession {
	tokens := result["tokens"].(object)
	return &authySession{&caller{s, tokens["accessToken"].(string), result["user"].(object)["id"].(string)}, tokens["refreshToken"].(string)}
}

func (a *authySession) renew(status int) object {
	a.t.Helper()
	result := (&caller{system: a.system}).do(status, "POST", "/auth/refresh", object{"refreshToken": a.refresh})
	if status == 200 {
		a.token, a.refresh = result["accessToken"].(string), result["refreshToken"].(string)
	}
	return result
}

func (s *system) signInFails(f *fakeAuthy, status int, message string) {
	s.t.Helper()
	result := (&caller{system: s}).do(status, "POST", "/auth/authy/session", object{"code": s.returned(f).Get("code"), "verifier": browserSecret})
	assert.Contains(s.t, result["message"], message)
}

func TestAuthySignIn(t *testing.T) {
	s, f := newSystem(t), newFakeAuthy(t)
	visitor := &caller{system: s}
	assert.Equal(t, object{"local": true, "authy": false}, visitor.do(200, "GET", "/auth/options", nil))
	assert.Equal(t, "error=off", visitor.redirected("/auth/authy/login?challenge="+challenge("x")).Fragment)
	s.useAuthy(f, auth.ModeBoth)
	assert.Equal(t, object{"local": true, "authy": true}, visitor.do(200, "GET", "/auth/options", nil))

	to := visitor.redirected("/auth/authy/login?challenge=" + challenge(browserSecret)).Query()
	assert.Equal(t, "http://erp.test/api/v1/auth/authy/callback", to.Get("redirect_uri"))
	assert.Equal(t, "S256", to.Get("code_challenge_method"))
	assert.Contains(t, strings.Fields(to.Get("scope")), "erp:invoice:issue")
	assert.NotContains(t, strings.Fields(to.Get("scope")), "admin", "an ERP administrator is not an Authy administrator")

	ann := s.authySignIn(f)
	me := ann.do(200, "GET", "/auth/me", nil)
	assert.Equal(t, []interface{}{"client:read", "order:read", "order:write"}, me["permissions"], "unknown scopes and wildcards are ignored")
	assert.Equal(t, "ann@example.com", me["email"])
	assert.Equal(t, "Ann", me["firstName"])
	assert.Equal(t, true, me["authy"])
	ann.do(200, "GET", "/orders", nil)
	ann.do(403, "GET", "/invoices", nil)
	ann.do(409, "POST", "/auth/change-password", object{"currentPassword": "a", "newPassword": "Another-Horse1"})

	for key, value := range s.redis.values {
		for token := range f.refresh {
			assert.NotContains(t, value, token, "%s must be encrypted", key)
		}
	}

	again := s.authySignIn(f)
	assert.Equal(t, ann.id, again.id, "the same user")
	ann.renew(200)
	again.renew(200)

	admin := s.admin()
	view := admin.do(200, "GET", "/users/"+ann.id, nil)
	assert.Equal(t, object{"linked": true, "groups": []interface{}{"ERP Sales"}, "url": "https://authy.test"}, view["authy"])
	admin.do(409, "PATCH", "/users/"+ann.id, object{"name": "Other"})
	admin.do(409, "PATCH", "/users/"+ann.id, object{"role": "admin"})

	var actions []interface{}
	for _, entry := range admin.list("/activity?module=user") {
		actions = append(actions, entry.(object)["action"])
	}
	assert.Contains(t, actions, "linked")
	assert.Contains(t, actions, "signed_in")

	// Signing out ends this session here and at IMS Authy, and no other
	ann.do(204, "POST", "/auth/logout", nil)
	ann.renew(401)
	again.renew(200)
	assert.Eventually(t, func() bool { f.mu.Lock(); defer f.mu.Unlock(); return len(f.revoked) == 1 }, 5*time.Second, 10*time.Millisecond)
}

func TestAuthyAnswersAreChecked(t *testing.T) {
	s, f := newSystem(t), newFakeAuthy(t)
	s.useAuthy(f, auth.ModeBoth)
	visitor := &caller{system: s}
	other, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)

	for name, change := range map[string]func(jwt.MapClaims){
		"issuer":   func(c jwt.MapClaims) { c["iss"] = f.URL + "/tenant/two" },
		"audience": func(c jwt.MapClaims) { c["aud"] = "shop" },
		"expired":  func(c jwt.MapClaims) { c["exp"] = time.Now().Add(-time.Hour).Unix() },
		"nonce":    func(c jwt.MapClaims) { c["nonce"] = "another" },
	} {
		f.set(func() { f.change = change })
		assert.Equal(t, "unavailable", s.returned(f).Get("error"), name)
	}
	f.set(func() { f.change, f.signWith = nil, other })
	assert.Equal(t, "unavailable", s.returned(f).Get("error"), "wrong signature")
	f.set(func() { f.signWith = f.key })

	// The answer works once
	answer := f.approve(visitor.redirected("/auth/authy/login?challenge=" + challenge(browserSecret)))
	first := visitor.redirected("/auth/authy/callback?" + answer).Fragment
	assert.Equal(t, "error=expired", visitor.redirected("/auth/authy/callback?"+answer).Fragment)
	assert.Equal(t, "error=expired", visitor.redirected("/auth/authy/callback?code=x&state=made-up").Fragment)
	assert.Equal(t, "error=cancelled", visitor.redirected("/auth/authy/callback?error=access_denied").Fragment)
	assert.Equal(t, "error=expired", visitor.redirected("/auth/authy/login?challenge=short").Fragment)

	// So does the code for the browser, and only in the browser that started
	values, err := url.ParseQuery(first)
	require.NoError(t, err)
	visitor.do(200, "POST", "/auth/authy/session", object{"code": values.Get("code"), "verifier": browserSecret})
	visitor.do(400, "POST", "/auth/authy/session", object{"code": values.Get("code"), "verifier": browserSecret})
	visitor.do(400, "POST", "/auth/authy/session", object{"code": s.returned(f).Get("code"), "verifier": "someone else"})
	visitor.do(400, "POST", "/auth/authy/session", object{"code": "", "verifier": ""})
}

func TestAuthyRefresh(t *testing.T) {
	s, f := newSystem(t), newFakeAuthy(t)
	s.useAuthy(f, auth.ModeBoth)
	ann := s.authySignIn(f)

	f.set(func() { f.scopes = []string{"openid", "erp:invoice:read"} })
	ann.renew(200)
	ann.do(403, "GET", "/orders", nil)
	ann.do(200, "GET", "/invoices", nil)

	// Two at once: one gets the new tokens, and the token of IMS Authy is used once only
	f.set(func() { f.renewed = 0 })
	answers := make(chan int, 2)
	for range 2 {
		go func() {
			recorder := httptest.NewRecorder()
			s.handler.ServeHTTP(recorder, httptest.NewRequest("POST", "/api/v1/auth/refresh", strings.NewReader(`{"refreshToken":"`+ann.refresh+`"}`)))
			if recorder.Code == 200 {
				var tokens object
				_ = json.Unmarshal(recorder.Body.Bytes(), &tokens)
				ann.refresh = tokens["refreshToken"].(string)
			}
			answers <- recorder.Code
		}()
	}
	assert.ElementsMatch(t, []int{200, 401}, []int{<-answers, <-answers})
	assert.Equal(t, 1, f.renewed)

	// An outage does not sign anyone out
	f.set(func() { f.down = true })
	ann.renew(503)
	f.set(func() { f.down = false })
	ann.renew(200)

	// The ERP role does not matter, and a block in the ERP counts
	admin := s.admin()
	admin.do(200, "PATCH", "/users/"+ann.id, object{"status": "suspended"})
	ann.renew(401)
	s.signInFails(f, 403, "not active")
	admin.do(200, "PATCH", "/users/"+ann.id, object{"status": "active"})
	ann = s.authySignIn(f)

	// A lost answer means signing in again
	f.set(func() { f.loseNext = true })
	ann.renew(503)
	ann.renew(401)

	ann = s.authySignIn(f)
	f.set(func() { f.disabled = true })
	ann.renew(401)
	f.set(func() { f.disabled = false })
	ann.renew(401)

	// No groups any more
	ann = s.authySignIn(f)
	f.set(func() { f.scopes = []string{"openid", "email"} })
	assert.Contains(t, ann.renew(401)["message"], "no access to the ERP")

	// Turning IMS Authy off ends its sessions
	f.set(func() { f.scopes = []string{"erp:admin"} })
	ann = s.authySignIn(f)
	ann.do(200, "GET", "/users", nil)
	s.auth.UseAuthy(nil)
	ann.renew(401)
}

func TestAuthyNoAccessCreatesNoUser(t *testing.T) {
	s, f := newSystem(t), newFakeAuthy(t)
	s.useAuthy(f, auth.ModeBoth)
	f.scopes = []string{"openid", "email", "read"}
	s.signInFails(f, 403, "no access to the ERP")
	user, err := s.users.FindByEmail(context.Background(), "ann@example.com", s.tenant.String())
	require.NoError(t, err)
	assert.Nil(t, user)
	assert.Eventually(t, func() bool { f.mu.Lock(); defer f.mu.Unlock(); return len(f.revoked) == 1 }, 5*time.Second, 10*time.Millisecond)
}

func TestAuthyLinking(t *testing.T) {
	s, f := newSystem(t), newFakeAuthy(t)
	s.useAuthy(f, auth.ModeBoth)
	admin := s.admin()
	old := s.as(s.tenant, "manager")
	change := func(id, email, status string) {
		user, err := s.users.FindByID(context.Background(), s.tenant.String(), id)
		require.NoError(t, err)
		user.Email, user.Status = email, domain.UserStatus(status)
		require.NoError(t, s.users.Update(context.Background(), user))
	}
	change(old.id, "ann@example.com", "pending")

	// Not on the word of someone who typed the email into IMS Authy
	f.person["email_verified"] = false
	s.signInFails(f, 403, "administrator must confirm")
	view := admin.do(200, "GET", "/users/"+old.id, nil)["authy"].(object)
	assert.Equal(t, false, view["linked"])
	subject := view["request"].(object)["subject"]
	assert.Equal(t, f.person["sub"], subject)
	admin.do(409, "POST", "/users/"+old.id+"/authy", object{"subject": "someone else"})
	s.as(s.tenant, "manager").do(403, "POST", "/users/"+old.id+"/authy", object{"subject": subject})
	admin.do(200, "POST", "/users/"+old.id+"/authy", object{"subject": subject})
	admin.do(409, "POST", "/users/"+old.id+"/authy", object{"subject": subject})
	assert.Equal(t, old.id, s.authySignIn(f).id)

	// With a verified email it happens by itself, and an invitation is used up
	admin.do(200, "DELETE", "/users/"+old.id+"/authy", nil)
	change(old.id, "ann@example.com", "pending")
	f.set(func() { f.person["email_verified"] = true })
	assert.Equal(t, old.id, s.authySignIn(f).id)
	assert.Equal(t, "active", admin.do(200, "GET", "/users/"+old.id, nil)["status"])

	// Another account with the same email does not take the user over
	f.set(func() { f.person["sub"] = "6a89c9c228e2de6aa6e1a002" })
	s.signInFails(f, 403, "administrator must confirm")

	// A new email follows, unless another user has it
	f.set(func() { f.person["sub"], f.person["email"] = "6a89c9c228e2de6aa6e1a001", "ann.lee@example.com" })
	assert.Equal(t, old.id, s.authySignIn(f).id)
	assert.Equal(t, "ann.lee@example.com", admin.do(200, "GET", "/users/"+old.id, nil)["email"])
	taken := s.as(s.tenant, "viewer")
	change(taken.id, "bob@example.com", "active")
	f.set(func() { f.person["email"] = "bob@example.com" })
	assert.Equal(t, old.id, s.authySignIn(f).id)
	assert.Equal(t, "ann.lee@example.com", admin.do(200, "GET", "/users/"+old.id, nil)["email"])

	f.set(func() { f.person["sub"], f.person["email"] = "6a89c9c228e2de6aa6e1a003", "" })
	s.signInFails(f, 403, "no email")
}

// Someone who manages users must not be able to change a person who may do more in the
// ERP through IMS Authy.
func TestAuthyAdministratorsAreProtected(t *testing.T) {
	s, f := newSystem(t), newFakeAuthy(t)
	s.useAuthy(f, auth.ModeBoth)
	admin := s.admin()
	f.scopes = []string{"erp:admin"}
	boss := s.authySignIn(f)
	admin.do(201, "POST", "/roles", object{"name": "hr", "permissions": []string{"user:read", "user:write", "user:delete"}})
	hr := s.as(s.tenant, "hr", "user:read", "user:write", "user:delete")
	hr.do(403, "PATCH", "/users/"+boss.id, object{"status": "suspended"})
	hr.do(403, "DELETE", "/users/"+boss.id, nil)
	hr.do(403, "DELETE", "/users/"+boss.id+"/authy", nil)
	boss.do(200, "PATCH", "/users/"+hr.id, object{"status": "suspended"})
}

func TestAuthyOnly(t *testing.T) {
	s, f := newSystem(t), newFakeAuthy(t)
	admin := s.admin()
	password := func(id string) *authySession {
		email := admin.do(200, "GET", "/users/"+id, nil)["email"]
		return session(s, (&caller{system: s}).do(200, "POST", "/auth/login?tenantId="+s.tenant.String(), object{"email": email, "password": testPassword}))
	}
	local := s.as(s.tenant, "manager")
	before := password(local.id)
	emergency := s.emergency()

	s.useAuthy(f, auth.ModeAuthy)
	visitor := &caller{system: s}
	assert.Equal(t, object{"local": false, "authy": true}, visitor.do(200, "GET", "/auth/options", nil))
	before.renew(401)
	email := admin.do(200, "GET", "/users/"+local.id, nil)["email"]
	visitor.do(401, "POST", "/auth/login?tenantId="+s.tenant.String(), object{"email": email, "password": testPassword})
	visitor.do(200, "POST", "/auth/forgot-password?tenantId="+s.tenant.String(), object{"email": email})
	admin.do(409, "POST", "/users", object{"name": "New", "email": "new@example.com"})
	s.authySignIn(f).renew(200)

	password(emergency.id).renew(200)
	recorded := false
	for _, entry := range admin.list("/activity?module=user") {
		recorded = recorded || entry.(object)["action"] == "emergency_sign_in"
	}
	assert.True(t, recorded)
	admin.do(409, "PATCH", "/users/"+emergency.id, object{"status": "suspended"})
	admin.do(409, "PATCH", "/users/"+emergency.id, object{"role": "viewer"})
	admin.do(409, "DELETE", "/users/"+emergency.id, nil)
	select {
	case <-s.mail.links:
		t.Error("nobody may get a link for an ERP password")
	case <-time.After(200 * time.Millisecond):
	}

	// Another company in the same ERP keeps its passwords
	company := uuid.New()
	elsewhere, err := s.users.FindByID(context.Background(), company.String(), s.as(company, "viewer").id)
	require.NoError(t, err)
	visitor.do(200, "POST", "/auth/login?tenantId="+company.String(), object{"email": elsewhere.Email, "password": testPassword})
}

func TestAuthyReport(t *testing.T) {
	s, f := newSystem(t), newFakeAuthy(t)
	s.useAuthy(f, auth.ModeBoth)
	admin := s.admin()
	manager := s.as(s.tenant, "manager")
	s.emergency() // keeps the ERP password, so is not asked to move
	s.authySignIn(f)
	groups := map[interface{}]interface{}{}
	for _, line := range admin.do(200, "GET", "/users/authy-report", nil)["users"].([]interface{}) {
		groups[line.(object)["id"]] = line.(object)["group"]
	}
	assert.Equal(t, map[interface{}]interface{}{admin.id: "ERP Administrators", manager.id: "ERP Managers"}, groups)
}

func TestNewAuthyChecksSettings(t *testing.T) {
	good := config.AuthyConfig{Mode: auth.ModeAuthy, Issuer: "https://authy.test/tenant/1", ClientID: "erp", ClientSecret: "s", TenantID: uuid.NewString(), EmergencyUser: "a@b.c"}
	try := func(change func(*config.Config)) error {
		cfg := &config.Config{Authy: good}
		cfg.App.PublicURL, cfg.App.Environment = "https://erp.test", "production"
		change(cfg)
		_, err := auth.NewAuthy(cfg, nil, nil, nil)
		return err
	}
	assert.NoError(t, try(func(*config.Config) {}))
	assert.NoError(t, try(func(c *config.Config) { c.Authy = config.AuthyConfig{} }))
	for name, change := range map[string]func(*config.Config){
		"mode":      func(c *config.Config) { c.Authy.Mode = "all" },
		"secret":    func(c *config.Config) { c.Authy.ClientSecret = "" },
		"emergency": func(c *config.Config) { c.Authy.EmergencyUser = "" },
		"tenant":    func(c *config.Config) { c.Authy.TenantID = "1" },
		"issuer":    func(c *config.Config) { c.Authy.Issuer = "http://authy.test/tenant/1" },
		"public":    func(c *config.Config) { c.App.PublicURL = "http://erp.test" },
	} {
		assert.Error(t, try(change), name)
	}
}
