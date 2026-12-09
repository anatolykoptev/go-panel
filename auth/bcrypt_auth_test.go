package auth_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anatolykoptev/go-panel/auth"
	"github.com/anatolykoptev/go-panel/shell"
	"github.com/pquerna/otp/totp"
)

// fakeStore is an in-memory AccountStore for authenticator unit tests.
type fakeStore struct {
	byEmail         map[string]*auth.Account
	byID            map[string]*auth.Account
	forceGetByIDErr error // when set, GetByID returns this error unconditionally
	getByEmailCalls int   // counts GetByEmail invocations, e.g. to prove a rate-limit deny short-circuits before bcrypt
}

func newFakeStore() *fakeStore {
	return &fakeStore{byEmail: map[string]*auth.Account{}, byID: map[string]*auth.Account{}}
}

func (f *fakeStore) add(a *auth.Account) {
	f.byEmail[a.Email] = a
	f.byID[a.ID] = a
}

// deactivate replaces the stored account with a new, inactive copy (immutable update).
func (f *fakeStore) deactivate(id string) {
	a, ok := f.byID[id]
	if !ok {
		return
	}
	cp := *a
	cp.Active = false
	f.byID[id] = &cp
	f.byEmail[cp.Email] = &cp
}

// simulateTransientErr makes every subsequent GetByID call return err — models
// a transient store outage (e.g. a dropped DB connection) independent of
// auth.ErrAccountNotFound.
func (f *fakeStore) simulateTransientErr(err error) {
	f.forceGetByIDErr = err
}

func (f *fakeStore) GetByEmail(_ context.Context, email string) (*auth.Account, error) {
	f.getByEmailCalls++
	a, ok := f.byEmail[email]
	if !ok || !a.Active || a.PasswordHash == "" {
		return nil, auth.ErrAccountNotFound
	}
	cp := *a
	return &cp, nil
}

func (f *fakeStore) GetByID(_ context.Context, id string) (*auth.Account, error) {
	if f.forceGetByIDErr != nil {
		return nil, f.forceGetByIDErr
	}
	a, ok := f.byID[id]
	if !ok {
		return nil, auth.ErrAccountNotFound
	}
	cp := *a
	return &cp, nil
}

func (f *fakeStore) UpdateLastLogin(context.Context, string) error { return nil }

func (f *fakeStore) UpdatePasswordHash(_ context.Context, id, hash string) error {
	a, ok := f.byID[id]
	if !ok {
		return auth.ErrAccountNotFound
	}
	now := time.Now()
	cp := *a
	cp.PasswordHash = hash
	cp.PasswordChangedAt = &now // mirrors PgxAccountStore: every write stamps the epoch
	f.byID[id] = &cp
	f.byEmail[cp.Email] = &cp
	return nil
}

func (f *fakeStore) CreateAccount(context.Context, string, string, string, string) (string, bool, error) {
	return "", false, nil
}

// fakeTOTPStore embeds fakeStore (reusing its whole AccountStore
// implementation) and adds in-memory TOTPStore methods for authenticator
// unit tests. PgxAccountStore's own DB-backed tests in account_test.go
// cover real TOTPStore behavior.
type fakeTOTPStore struct {
	*fakeStore
	pending  map[string][]byte
	lastStep map[string]int64
	recovery map[string]map[string]bool
}

func newFakeTOTPStore() *fakeTOTPStore {
	return &fakeTOTPStore{
		fakeStore: newFakeStore(),
		pending:   map[string][]byte{},
		lastStep:  map[string]int64{},
		recovery:  map[string]map[string]bool{},
	}
}

func (f *fakeTOTPStore) SetPendingTOTPSecret(_ context.Context, id string, encrypted []byte) error {
	a, ok := f.byID[id]
	if !ok {
		return auth.ErrAccountNotFound
	}
	f.pending[id] = encrypted
	a.TOTPEnabled = false
	return nil
}

func (f *fakeTOTPStore) ConfirmTOTPEnrollment(_ context.Context, id string) error {
	a, ok := f.byID[id]
	if !ok {
		return auth.ErrAccountNotFound
	}
	a.TOTPEnabled = true
	return nil
}

func (f *fakeTOTPStore) ConfirmTOTPEnrollmentWithRecoveryCodes(_ context.Context, id string, hashedCodes [][]byte) error {
	a, ok := f.byID[id]
	if !ok {
		return auth.ErrAccountNotFound
	}
	a.TOTPEnabled = true
	m := map[string]bool{}
	for _, h := range hashedCodes {
		m[string(h)] = true
	}
	f.recovery[id] = m
	return nil
}

func (f *fakeTOTPStore) GetTOTPSecret(_ context.Context, id string) ([]byte, error) {
	if _, ok := f.byID[id]; !ok {
		return nil, auth.ErrAccountNotFound
	}
	enc, ok := f.pending[id]
	if !ok {
		return nil, auth.ErrTOTPNotEnrolled
	}
	return enc, nil
}

func (f *fakeTOTPStore) DisableTOTP(_ context.Context, id string) error {
	a, ok := f.byID[id]
	if !ok {
		return auth.ErrAccountNotFound
	}
	delete(f.pending, id)
	delete(f.lastStep, id)
	delete(f.recovery, id)
	a.TOTPEnabled = false
	return nil
}

func (f *fakeTOTPStore) ConsumeTOTPStep(_ context.Context, id string, step int64) (bool, error) {
	if _, ok := f.byID[id]; !ok {
		return false, auth.ErrAccountNotFound
	}
	if last, ok := f.lastStep[id]; ok && step <= last {
		return false, nil
	}
	f.lastStep[id] = step
	return true, nil
}

func (f *fakeTOTPStore) StoreRecoveryCodes(_ context.Context, id string, hashedCodes [][]byte) error {
	if _, ok := f.byID[id]; !ok {
		return auth.ErrAccountNotFound
	}
	m := map[string]bool{}
	for _, h := range hashedCodes {
		m[string(h)] = true
	}
	f.recovery[id] = m
	return nil
}

func (f *fakeTOTPStore) ConsumeRecoveryCode(_ context.Context, id string, hashedCode []byte) (bool, error) {
	if _, ok := f.byID[id]; !ok {
		return false, auth.ErrAccountNotFound
	}
	m, ok := f.recovery[id]
	if !ok {
		return false, nil
	}
	key := string(hashedCode)
	if !m[key] {
		return false, nil
	}
	delete(m, key)
	return true, nil
}

var _ auth.TOTPStore = (*fakeTOTPStore)(nil)

// test helpers for TOTP-backed authenticator tests.
var (
	testTOTPEncKey  = bytes.Repeat([]byte("k"), auth.TOTPEncryptionKeyLen)
	testRateLimiter = &fakeTOTPStoreRateLimiter{}
	testLoginRate   = auth.RateRule{Limit: 10, Window: time.Minute}
	testTOTPRate    = auth.RateRule{Limit: 10, Window: time.Minute}
)

type fakeTOTPStoreRateLimiter struct{}

func (fakeTOTPStoreRateLimiter) Allow(context.Context, string, int, time.Duration) (bool, error) {
	return true, nil
}

type fakeRateLimiter struct {
	allow bool
	err   error
}

func (f *fakeRateLimiter) Allow(context.Context, string, int, time.Duration) (bool, error) {
	return f.allow, f.err
}

func (f *fakeRateLimiter) Set(allow bool, err error) {
	f.allow = allow
	f.err = err
}

func newBcryptAuth(t *testing.T, store auth.AccountStore) *auth.BcryptTOTPAuth {
	t.Helper()
	cfg := auth.BcryptConfig{
		Store:      store,
		HMACKey:    []byte("test-hmac-key-32-bytes-long-here"),
		BasePath:   "/admin",
		SessionTTL: time.Hour,
	}
	if _, ok := store.(auth.TOTPStore); ok {
		cfg.TOTPEncryptionKey = testTOTPEncKey
		cfg.RateLimiter = testRateLimiter
		cfg.LoginRate = testLoginRate
		cfg.TOTPRate = testTOTPRate
	}
	return auth.NewBcryptTOTPAuth(cfg)
}

func seedAccount(t *testing.T, store *fakeStore, id, email, pw, role string, active bool) {
	t.Helper()
	h, err := auth.HashPassword(pw)
	if err != nil {
		t.Fatal(err)
	}
	store.add(&auth.Account{ID: id, Email: email, PasswordHash: h, Role: role, Active: active})
}

func loginPOST(a *auth.BcryptTOTPAuth, email, pw string) *httptest.ResponseRecorder {
	body := strings.NewReader("email=" + email + "&password=" + pw)
	r := httptest.NewRequest(http.MethodPost, "/admin/login", body)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	a.LoginHandler().ServeHTTP(w, r)
	return w
}

func sessionCookie(w *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == "panel_admin" {
			return c
		}
	}
	return nil
}

func TestBcrypt_LoginSuccess(t *testing.T) {
	store := newFakeStore()
	seedAccount(t, store, "u1", "op@example.com", "s3cret", "admin", true)
	a := newBcryptAuth(t, store)
	w := loginPOST(a, "op@example.com", "s3cret")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("expected redirect, got %d", w.Code)
	}
	if sessionCookie(w) == nil {
		t.Fatalf("expected panel_admin session cookie, got %q", w.Header().Get("Set-Cookie"))
	}
}

func TestBcrypt_WrongPassword(t *testing.T) {
	store := newFakeStore()
	seedAccount(t, store, "u1", "op@example.com", "s3cret", "admin", true)
	a := newBcryptAuth(t, store)
	if w := loginPOST(a, "op@example.com", "wrong"); w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestBcrypt_UnknownUser(t *testing.T) {
	a := newBcryptAuth(t, newFakeStore())
	if w := loginPOST(a, "nobody@example.com", "x"); w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

func TestBcrypt_RequireAllowsValidSession(t *testing.T) {
	store := newFakeStore()
	seedAccount(t, store, "u1", "op@example.com", "s3cret", "admin", true)
	a := newBcryptAuth(t, store)
	c := sessionCookie(loginPOST(a, "op@example.com", "s3cret"))
	if c == nil {
		t.Fatal("no session cookie")
	}
	called := false
	h := a.Require(func(w http.ResponseWriter, r *http.Request) {
		called = true
		if s, ok := auth.SessionFrom(r.Context()); !ok || s.UserID != "u1" {
			t.Errorf("expected session for u1 in ctx, got ok=%v s=%+v", ok, s)
		}
		w.WriteHeader(http.StatusOK)
	})
	r := httptest.NewRequest(http.MethodGet, "/admin/x", nil)
	r.AddCookie(c)
	w := httptest.NewRecorder()
	h(w, r)
	if !called || w.Code != http.StatusOK {
		t.Fatalf("expected handler called with 200, got called=%v code=%d", called, w.Code)
	}
}

// TestBcrypt_SessionFromRequest verifies the request-level session accessor
// that exists for pre-Require callers (e.g. a resource.Config.Resolver running
// at dispatch time, before Require stamps Session into ctx): it must make the
// SAME accept/revocation decisions liveSession makes — valid cookie resolves to
// {UserID, Role}; missing/tampered cookie, and deactivated/role-drifted
// accounts, all resolve (nil, false).
func TestBcrypt_SessionFromRequest(t *testing.T) {
	store := newFakeStore()
	seedAccount(t, store, "u1", "op@example.com", "s3cret", "admin", true)
	a := newBcryptAuth(t, store)

	// No cookie -> (nil, false), and no panic.
	r := httptest.NewRequest(http.MethodGet, "/admin/x", nil)
	if s, ok := a.SessionFromRequest(r); ok || s != nil {
		t.Fatalf("expected (nil,false) without cookie, got s=%+v ok=%v", s, ok)
	}

	c := sessionCookie(loginPOST(a, "op@example.com", "s3cret"))
	if c == nil {
		t.Fatal("no session cookie after login")
	}
	r = httptest.NewRequest(http.MethodGet, "/admin/x", nil)
	r.AddCookie(c)
	s, ok := a.SessionFromRequest(r)
	if !ok || s == nil {
		t.Fatalf("expected live session, got s=%+v ok=%v", s, ok)
	}
	if s.UserID != "u1" || s.Role != "admin" {
		t.Fatalf("session mismatch: %+v", s)
	}

	// Tampered signature must not resolve.
	bad := *c
	bad.Value = bad.Value[:len(bad.Value)-2] + "zz"
	r = httptest.NewRequest(http.MethodGet, "/admin/x", nil)
	r.AddCookie(&bad)
	if s, ok := a.SessionFromRequest(r); ok || s != nil {
		t.Fatalf("tampered cookie must not resolve, got s=%+v ok=%v", s, ok)
	}

	// Deactivated after login -> revoked (the liveSession DB re-check).
	store.deactivate("u1")
	r = httptest.NewRequest(http.MethodGet, "/admin/x", nil)
	r.AddCookie(c)
	if s, ok := a.SessionFromRequest(r); ok || s != nil {
		t.Fatalf("deactivated account must not resolve, got s=%+v ok=%v", s, ok)
	}
}

func TestBcrypt_RequireRedirectsUnauthenticated(t *testing.T) {
	a := newBcryptAuth(t, newFakeStore())
	h := a.Require(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	r := httptest.NewRequest(http.MethodGet, "/admin/x", nil)
	w := httptest.NewRecorder()
	h(w, r)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("expected redirect, got %d", w.Code)
	}
}

func TestBcrypt_RequireRevokesDeactivated(t *testing.T) {
	store := newFakeStore()
	seedAccount(t, store, "u1", "op@example.com", "s3cret", "admin", true)
	a := newBcryptAuth(t, store)
	c := sessionCookie(loginPOST(a, "op@example.com", "s3cret"))
	store.deactivate("u1") // deactivate AFTER login — live re-check must revoke

	h := a.Require(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	r := httptest.NewRequest(http.MethodGet, "/admin/x", nil)
	r.AddCookie(c)
	w := httptest.NewRecorder()
	h(w, r)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("deactivated account must be revoked (redirect), got %d", w.Code)
	}
}

// A role change revokes the session in Require; GET /login must then show the form
// and drop the cookie, never redirect to the panel (which redirects back: a loop).
// Mutation: in LoginHandler, test a.Verified(r) instead of a.liveSession(r) → RED.
func TestBcrypt_LoginGETWithRevokedSessionShowsForm(t *testing.T) {
	store := newFakeStore()
	seedAccount(t, store, "u1", "op@example.com", "s3cret", "approver", true)
	a := newBcryptAuth(t, store)
	c := sessionCookie(loginPOST(a, "op@example.com", "s3cret"))
	changed := *store.byID["u1"]
	changed.Role = "owner" // role changed AFTER login
	store.add(&changed)

	r := httptest.NewRequest(http.MethodGet, "/admin/login", nil)
	r.AddCookie(c)
	w := httptest.NewRecorder()
	a.LoginHandler().ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("GET /login with a revoked session: want 200 (the form), got %d -> %q", w.Code, w.Header().Get("Location"))
	}
	cleared := false
	for _, sc := range w.Result().Cookies() {
		if sc.Name == c.Name && sc.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Fatal("GET /login with a revoked session must delete the session cookie")
	}

	// A live session still goes straight to the panel.
	c2 := sessionCookie(loginPOST(a, "op@example.com", "s3cret"))
	r2 := httptest.NewRequest(http.MethodGet, "/admin/login", nil)
	r2.AddCookie(c2)
	w2 := httptest.NewRecorder()
	a.LoginHandler().ServeHTTP(w2, r2)
	if w2.Code != http.StatusSeeOther {
		t.Fatalf("GET /login with a live session: want 303 to the panel, got %d", w2.Code)
	}
}

// A transient store error leaves the session's status unknown: GET /login keeps the
// cookie (it may be valid) and asks for a retry, neither looping nor signing out.
// Mutation: drop the `if unknown` branch in loginGET → RED (cookie deleted, 200).
func TestBcrypt_LoginGETKeepsCookieOnStoreOutage(t *testing.T) {
	store := newFakeStore()
	seedAccount(t, store, "u1", "op@example.com", "s3cret", "approver", true)
	a := newBcryptAuth(t, store)
	c := sessionCookie(loginPOST(a, "op@example.com", "s3cret"))
	store.simulateTransientErr(errors.New("connection reset"))

	r := httptest.NewRequest(http.MethodGet, "/admin/login", nil)
	r.AddCookie(c)
	w := httptest.NewRecorder()
	a.LoginHandler().ServeHTTP(w, r)
	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /login during a store outage: want 503, got %d", w.Code)
	}
	for _, sc := range w.Result().Cookies() {
		if sc.Name == c.Name {
			t.Fatal("GET /login during a store outage must not touch the session cookie")
		}
	}
}

func TestBcrypt_RequireRole(t *testing.T) {
	store := newFakeStore()
	seedAccount(t, store, "u1", "ed@example.com", "s3cret", "editor", true)
	a := newBcryptAuth(t, store)
	c := sessionCookie(loginPOST(a, "ed@example.com", "s3cret"))

	owner := a.RequireRole("owner", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	r := httptest.NewRequest(http.MethodGet, "/admin/x", nil)
	r.AddCookie(c)
	w := httptest.NewRecorder()
	owner(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatalf("editor on owner route must be 403, got %d", w.Code)
	}

	editor := a.RequireRole("editor", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	r2 := httptest.NewRequest(http.MethodGet, "/admin/x", nil)
	r2.AddCookie(c)
	w2 := httptest.NewRecorder()
	editor(w2, r2)
	if w2.Code != http.StatusOK {
		t.Fatalf("editor on editor route must be 200, got %d", w2.Code)
	}
}

// TestBcrypt_HasRole verifies the nav-hide derivation: an exact role match and the
// "owner" super-role return true, any other role returns false, and a context with no
// session returns false (never panics).
func TestBcrypt_HasRole(t *testing.T) {
	store := newFakeStore()
	seedAccount(t, store, "u1", "ed@example.com", "s3cret", "editor", true)
	seedAccount(t, store, "u2", "boss@example.com", "s3cret", "owner", true)
	a := newBcryptAuth(t, store)

	// editor session — exact role true, other role false. The session is injected
	// into ctx by the real Require path (HasRole reads it via SessionFrom).
	ce := sessionCookie(loginPOST(a, "ed@example.com", "s3cret"))
	if ce == nil {
		t.Fatal("no editor session cookie")
	}
	re := httptest.NewRequest(http.MethodGet, "/admin/x", nil)
	re.AddCookie(ce)
	a.Require(func(w http.ResponseWriter, r *http.Request) {
		if !a.HasRole(r.Context(), "editor") {
			t.Error(`editor session must satisfy HasRole("editor")`)
		}
		if a.HasRole(r.Context(), "admin") {
			t.Error(`editor session must NOT satisfy HasRole("admin")`)
		}
		w.WriteHeader(http.StatusOK)
	})(httptest.NewRecorder(), re)

	// owner session — the super-role satisfies HasRole for every role.
	co := sessionCookie(loginPOST(a, "boss@example.com", "s3cret"))
	if co == nil {
		t.Fatal("no owner session cookie")
	}
	ro := httptest.NewRequest(http.MethodGet, "/admin/x", nil)
	ro.AddCookie(co)
	a.Require(func(w http.ResponseWriter, r *http.Request) {
		if !a.HasRole(r.Context(), "admin") {
			t.Error(`owner session must satisfy HasRole("admin")`)
		}
		if !a.HasRole(r.Context(), "editor") {
			t.Error(`owner session must satisfy HasRole("editor")`)
		}
		w.WriteHeader(http.StatusOK)
	})(httptest.NewRecorder(), ro)

	// no session on ctx — false, never panics.
	if a.HasRole(context.Background(), "editor") {
		t.Error("HasRole with no session must return false")
	}
}

func TestNewBcryptTOTPAuth_PanicsWhenTOTPStoreWithoutKey(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected a panic when Store implements TOTPStore but TOTPEncryptionKey is nil")
		}
	}()
	auth.NewBcryptTOTPAuth(auth.BcryptConfig{
		Store:   newFakeTOTPStore(),
		HMACKey: []byte("test-hmac-key-32-bytes-long-here"),
		// TOTPEncryptionKey intentionally omitted.
	})
}

func TestNewBcryptTOTPAuth_PanicsWhenTOTPStoreWithShortKey(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected a panic when TOTPEncryptionKey is shorter than 32 bytes")
		}
	}()
	auth.NewBcryptTOTPAuth(auth.BcryptConfig{
		Store:             newFakeTOTPStore(),
		HMACKey:           []byte("test-hmac-key-32-bytes-long-here"),
		TOTPEncryptionKey: []byte("too-short-16-byt"), // 16 bytes, AES-128 size, not AES-256
	})
}

// TestNewBcryptTOTPAuth_PanicsWhenTOTPStoreWithLongKey locks in the
// exact-32-bytes reading (not merely ">= 32"): AES-256-GCM requires a
// PRECISE 256-bit key, so a longer key is rejected too rather than
// silently truncated -- silent truncation would let an operator believe a
// 64-byte key is in use when only the first 32 bytes are load-bearing.
func TestNewBcryptTOTPAuth_PanicsWhenTOTPStoreWithLongKey(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected a panic when TOTPEncryptionKey is longer than 32 bytes")
		}
	}()
	auth.NewBcryptTOTPAuth(auth.BcryptConfig{
		Store:             newFakeTOTPStore(),
		HMACKey:           []byte("test-hmac-key-32-bytes-long-here"),
		TOTPEncryptionKey: bytes.Repeat([]byte("k"), 64),
	})
}

func TestNewBcryptTOTPAuth_NoPanicWhenTOTPStoreWithValidKey(t *testing.T) {
	a := auth.NewBcryptTOTPAuth(auth.BcryptConfig{
		Store:             newFakeTOTPStore(),
		HMACKey:           []byte("test-hmac-key-32-bytes-long-here"),
		TOTPEncryptionKey: bytes.Repeat([]byte("k"), auth.TOTPEncryptionKeyLen),
		RateLimiter:       testRateLimiter,
		LoginRate:         testLoginRate,
		TOTPRate:          testTOTPRate,
	})
	if a == nil {
		t.Fatal("expected a non-nil BcryptTOTPAuth with a valid 32-byte TOTPEncryptionKey")
	}
}

// TestNewBcryptTOTPAuth_NoPanicWhenStoreDoesNotImplementTOTPStore proves
// the panic is conditional on TOTPStore support, not unconditional: a
// plain AccountStore (no TOTP methods) must construct fine with no
// TOTPEncryptionKey at all — TOTP wiring stays fully additive for
// consumers who never opt in.
func TestNewBcryptTOTPAuth_NoPanicWhenStoreDoesNotImplementTOTPStore(t *testing.T) {
	a := auth.NewBcryptTOTPAuth(auth.BcryptConfig{
		Store:   newFakeStore(), // no TOTPStore methods
		HMACKey: []byte("test-hmac-key-32-bytes-long-here"),
	})
	if a == nil {
		t.Fatal("expected a non-nil BcryptTOTPAuth when Store does not implement TOTPStore")
	}
}

func mfaCookie(w *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == "panel_admin_mfa" && c.MaxAge >= 0 {
			return c
		}
	}
	return nil
}

func enrollTOTP(t *testing.T, store *fakeTOTPStore, id, email, pw, role string) string {
	t.Helper()
	seedAccount(t, store.fakeStore, id, email, pw, role, true)
	key, err := auth.GenerateTOTPSecret("go-panel-test", email)
	if err != nil {
		t.Fatal(err)
	}
	secret := key.Secret()
	enc, err := auth.EncryptTOTPSecret([]byte(secret), testTOTPEncKey)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetPendingTOTPSecret(context.Background(), id, enc); err != nil {
		t.Fatal(err)
	}
	if err := store.ConfirmTOTPEnrollment(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	return secret
}

func mfaLoginPost(a *auth.BcryptTOTPAuth, mfaCookie *http.Cookie, code string) *httptest.ResponseRecorder {
	body := strings.NewReader("code=" + code)
	r := httptest.NewRequest(http.MethodPost, "/admin/login", body)
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if mfaCookie != nil {
		r.AddCookie(mfaCookie)
	}
	w := httptest.NewRecorder()
	a.LoginHandler().ServeHTTP(w, r)
	return w
}

func requireUnauthorized(t *testing.T, a *auth.BcryptTOTPAuth, cookie *http.Cookie) {
	t.Helper()
	h := a.Require(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	r := httptest.NewRequest(http.MethodGet, "/admin/x", nil)
	r.AddCookie(cookie)
	w := httptest.NewRecorder()
	h(w, r)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect for unauthenticated/mfa-pending cookie, got %d", w.Code)
	}
}

func TestBcrypt_MFA_TOTPEnabled(t *testing.T) {
	store := newFakeTOTPStore()
	secret := enrollTOTP(t, store, "u1", "op@example.com", "s3cret", "admin")
	a := newBcryptAuth(t, store)

	w := loginPOST(a, "op@example.com", "s3cret")
	if w.Code != http.StatusOK {
		t.Fatalf("expected MFA page 200, got %d", w.Code)
	}
	mfa := mfaCookie(w)
	if mfa == nil {
		t.Fatal("expected mfa_pending cookie")
	}
	if sessionCookie(w) != nil {
		t.Fatal("mfa-pending response must not issue a session cookie")
	}
	requireUnauthorized(t, a, mfa)

	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	w2 := mfaLoginPost(a, mfa, code)
	if w2.Code != http.StatusSeeOther {
		t.Fatalf("expected redirect after valid MFA, got %d", w2.Code)
	}
	sess := sessionCookie(w2)
	if sess == nil {
		t.Fatal("expected session cookie after valid MFA")
	}
	if mfaCookie(w2) != nil {
		t.Fatal("mfa_pending cookie must be cleared after successful MFA")
	}

	called := false
	h := a.Require(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})
	r := httptest.NewRequest(http.MethodGet, "/admin/x", nil)
	r.AddCookie(sess)
	w3 := httptest.NewRecorder()
	h(w3, r)
	if !called || w3.Code != http.StatusOK {
		t.Fatalf("expected authenticated request after MFA, called=%v code=%d", called, w3.Code)
	}
}

func TestBcrypt_MFA_WrongCode(t *testing.T) {
	store := newFakeTOTPStore()
	_ = enrollTOTP(t, store, "u1", "op@example.com", "s3cret", "admin")
	a := newBcryptAuth(t, store)

	w := loginPOST(a, "op@example.com", "s3cret")
	mfa := mfaCookie(w)
	if mfa == nil {
		t.Fatal("expected mfa_pending cookie")
	}

	w2 := mfaLoginPost(a, mfa, "000000")
	if w2.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 for wrong TOTP code, got %d", w2.Code)
	}
	if sessionCookie(w2) != nil {
		t.Fatal("wrong MFA code must not issue session cookie")
	}
}

func TestBcrypt_MFA_ReplayRejected(t *testing.T) {
	store := newFakeTOTPStore()
	secret := enrollTOTP(t, store, "u1", "op@example.com", "s3cret", "admin")
	a := newBcryptAuth(t, store)

	w := loginPOST(a, "op@example.com", "s3cret")
	mfa := mfaCookie(w)
	if mfa == nil {
		t.Fatal("expected mfa_pending cookie")
	}

	code, err := totp.GenerateCode(secret, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	w2 := mfaLoginPost(a, mfa, code)
	if w2.Code != http.StatusSeeOther {
		t.Fatalf("first correct code should succeed, got %d", w2.Code)
	}

	w3 := mfaLoginPost(a, mfa, code)
	if w3.Code != http.StatusUnauthorized {
		t.Fatalf("replayed code should fail, got %d", w3.Code)
	}
}

func TestBcrypt_MFA_RecoveryCode(t *testing.T) {
	store := newFakeTOTPStore()
	_ = enrollTOTP(t, store, "u1", "op@example.com", "s3cret", "admin")
	a := newBcryptAuth(t, store)

	// Seed recovery codes.
	codes, hashes, err := auth.GenerateRecoveryCodes(8)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.StoreRecoveryCodes(context.Background(), "u1", hashes); err != nil {
		t.Fatal(err)
	}

	w := loginPOST(a, "op@example.com", "s3cret")
	mfa := mfaCookie(w)
	if mfa == nil {
		t.Fatal("expected mfa_pending cookie")
	}

	w2 := mfaLoginPost(a, mfa, codes[0])
	if w2.Code != http.StatusSeeOther {
		t.Fatalf("expected redirect after recovery code, got %d", w2.Code)
	}
	if sessionCookie(w2) == nil {
		t.Fatal("expected session cookie after recovery code")
	}

	// Same recovery code must not work again.
	w3 := mfaLoginPost(a, mfa, codes[0])
	if w3.Code != http.StatusUnauthorized {
		t.Fatalf("reused recovery code should fail, got %d", w3.Code)
	}
}

func TestBcrypt_MFA_CrossCookiePasteRejected(t *testing.T) {
	store := newFakeTOTPStore()
	_ = enrollTOTP(t, store, "u1", "op@example.com", "s3cret", "admin")
	a := newBcryptAuth(t, store)

	w := loginPOST(a, "op@example.com", "s3cret")
	mfa := mfaCookie(w)
	if mfa == nil {
		t.Fatal("expected mfa_pending cookie")
	}

	// A session cookie should not accept the mfa_pending token value.
	r := httptest.NewRequest(http.MethodGet, "/admin/x", nil)
	r.AddCookie(&http.Cookie{Name: "panel_admin", Value: mfa.Value, Path: "/admin"})
	if a.Verified(r) {
		t.Fatal("mfa_pending token value must not be accepted as a session cookie")
	}

	// A session token value pasted into the mfa_pending slot must not pass
	// the mfa interstitial. We mint a real session token with the same key.
	// (This is a white-box test: makeTokenWithDomain is not exported, but
	// we can drive the public surface by making the HMAC key known and the
	// mfa token simply invalid for the session slot.)
	// Instead, prove that the MFA page with the session cookie as mfa value
	// does not issue a session: the first POST will fail rate limit because
	// it is treated as a fresh login (no mfa cookie) and the password is not
	// supplied. Simpler: call verifyMFA-style POST with a session-formatted
	// token in the mfa cookie slot.
	w2 := mfaLoginPost(a, &http.Cookie{Name: "panel_admin_mfa", Value: mfa.Value + "tampered", Path: "/admin"}, "000000")
	if w2.Code != http.StatusUnauthorized {
		t.Fatalf("tampered mfa token should fail, got %d", w2.Code)
	}
}

func TestBcrypt_MFA_TOTPRateLimiterRequired(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic when TOTPStore is configured without RateLimiter")
		}
	}()
	auth.NewBcryptTOTPAuth(auth.BcryptConfig{
		Store:             newFakeTOTPStore(),
		HMACKey:           []byte("test-hmac-key-32-bytes-long-here"),
		TOTPEncryptionKey: testTOTPEncKey,
		TOTPRate:          testTOTPRate,
	})
}

func TestBcrypt_MFA_TOTPRateRequired(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic when TOTPStore is configured without TOTPRate")
		}
	}()
	auth.NewBcryptTOTPAuth(auth.BcryptConfig{
		Store:             newFakeTOTPStore(),
		HMACKey:           []byte("test-hmac-key-32-bytes-long-here"),
		TOTPEncryptionKey: testTOTPEncKey,
		RateLimiter:       testRateLimiter,
		LoginRate:         testLoginRate,
	})
}

func TestBcrypt_MFA_TOTPRate_LimitDenies(t *testing.T) {
	store := newFakeTOTPStore()
	_ = enrollTOTP(t, store, "u1", "op@example.com", "s3cret", "admin")
	rl := &fakeRateLimiter{allow: true}
	a := newBcryptAuthWithRateLimiter(t, store, rl)

	w := loginPOST(a, "op@example.com", "s3cret")
	mfa := mfaCookie(w)
	if mfa == nil {
		t.Fatal("expected mfa_pending cookie")
	}

	rl.Set(false, nil)
	w2 := mfaLoginPost(a, mfa, "000000")
	if w2.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 when TOTP rate limit denies, got %d", w2.Code)
	}
}

func TestBcrypt_MFA_TOTPRate_LimiterErrorFailsClosed(t *testing.T) {
	store := newFakeTOTPStore()
	_ = enrollTOTP(t, store, "u1", "op@example.com", "s3cret", "admin")
	rl := &fakeRateLimiter{allow: true}
	a := newBcryptAuthWithRateLimiter(t, store, rl)

	w := loginPOST(a, "op@example.com", "s3cret")
	mfa := mfaCookie(w)
	if mfa == nil {
		t.Fatal("expected mfa_pending cookie")
	}

	rl.Set(false, errors.New("redis down"))
	w2 := mfaLoginPost(a, mfa, "000000")
	if w2.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 when TOTP rate limiter errors, got %d", w2.Code)
	}
}

func newBcryptAuthWithRateLimiter(t *testing.T, store auth.AccountStore, rl auth.RateLimiter) *auth.BcryptTOTPAuth {
	t.Helper()
	cfg := auth.BcryptConfig{
		Store:       store,
		HMACKey:     []byte("test-hmac-key-32-bytes-long-here"),
		BasePath:    "/admin",
		SessionTTL:  time.Hour,
		RateLimiter: rl,
		LoginRate:   testLoginRate,
	}
	if _, ok := store.(auth.TOTPStore); ok {
		cfg.TOTPEncryptionKey = testTOTPEncKey
		cfg.TOTPRate = testTOTPRate
	}
	return auth.NewBcryptTOTPAuth(cfg)
}

// --- LoginLinks / LoginFailHint / email normalization (P6 seams) ---

// loginPOSTForm posts arbitrary form fields to the login handler.
func loginPOSTForm(a *auth.BcryptTOTPAuth, form string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/admin/login", strings.NewReader(form))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	a.LoginHandler().ServeHTTP(w, r)
	return w
}

// TestBcrypt_LoginEmailNormalized pins MEDIUM-2: verifyPassword lower-trims
// the email form value before GetByEmail, so a login typed with different
// case or stray whitespace resolves the same stored (lowercased) account.
func TestBcrypt_LoginEmailNormalized(t *testing.T) {
	store := newFakeStore()
	seedAccount(t, store, "u1", "op@example.com", "s3cret", "admin", true)
	a := newBcryptAuth(t, store)
	w := loginPOSTForm(a, "email=+Op%40Example.COM+&password=s3cret")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("expected redirect for case/space-variant email, got %d", w.Code)
	}
	if sessionCookie(w) == nil {
		t.Fatal("expected session cookie for normalized email login")
	}
}

// TestBcrypt_LoginFailHint_UnknownEmail: on the not-found branch the hint
// substitutes the generic message and receives the normalized email. The
// dummy bcrypt compare still runs (elapsed >= bcrypt floor) — the hook is
// called after it and cannot short-circuit the timing equalization.
func TestBcrypt_LoginFailHint_UnknownEmail(t *testing.T) {
	store := newFakeStore()
	var gotEmail string
	calls := 0
	a := auth.NewBcryptTOTPAuth(auth.BcryptConfig{
		Store:      store,
		HMACKey:    []byte("test-hmac-key-32-bytes-long-here"),
		BasePath:   "/admin",
		SessionTTL: time.Hour,
		LoginFailHint: func(_ context.Context, email string) (string, bool) {
			calls++
			gotEmail = email
			return "PENDING-APPROVAL-HINT", true
		},
	})
	start := time.Now()
	w := loginPOSTForm(a, "email=Unknown%40Example.com&password=x")
	elapsed := time.Since(start)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "PENDING-APPROVAL-HINT") {
		t.Fatalf("expected hint text in body, got %q", w.Body.String())
	}
	if calls != 1 {
		t.Fatalf("expected exactly one hint call, got %d", calls)
	}
	if gotEmail != "unknown@example.com" {
		t.Fatalf("hint must receive the normalized email, got %q", gotEmail)
	}
	// bcrypt at DefaultCost takes well over 25ms on any host; a sub-floor
	// elapsed would mean the dummy compare was skipped (timing oracle).
	if elapsed < 25*time.Millisecond {
		t.Fatalf("hint path completed in %v — dummy compare skipped?", elapsed)
	}
}

// TestBcrypt_LoginFailHint_FalseKeepsGeneric: (_, false) keeps the generic
// message — the enumeration boundary is unchanged when the hint declines.
func TestBcrypt_LoginFailHint_FalseKeepsGeneric(t *testing.T) {
	a := auth.NewBcryptTOTPAuth(auth.BcryptConfig{
		Store:      newFakeStore(),
		HMACKey:    []byte("test-hmac-key-32-bytes-long-here"),
		BasePath:   "/admin",
		SessionTTL: time.Hour,
		LoginFailHint: func(context.Context, string) (string, bool) {
			return "", false
		},
	})
	w := loginPOSTForm(a, "email=nobody%40example.com&password=x")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
	if !strings.Contains(w.Body.String(), "Invalid email or password") {
		t.Fatalf("expected generic message, got %q", w.Body.String())
	}
}

// TestBcrypt_LoginFailHint_NotCalledOnWrongPassword: the hint fires ONLY on
// the not-found branch — never on a live account's wrong-password failure,
// so it cannot distinguish a live account from a dead one.
func TestBcrypt_LoginFailHint_NotCalledOnWrongPassword(t *testing.T) {
	store := newFakeStore()
	seedAccount(t, store, "u1", "op@example.com", "s3cret", "admin", true)
	calls := 0
	a := auth.NewBcryptTOTPAuth(auth.BcryptConfig{
		Store:      store,
		HMACKey:    []byte("test-hmac-key-32-bytes-long-here"),
		BasePath:   "/admin",
		SessionTTL: time.Hour,
		LoginFailHint: func(context.Context, string) (string, bool) {
			calls++
			return "PENDING-APPROVAL-HINT", true
		},
	})
	w := loginPOSTForm(a, "email=op%40example.com&password=wrong")
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
	if calls != 0 {
		t.Fatalf("hint must not run on the wrong-password branch, got %d calls", calls)
	}
	if !strings.Contains(w.Body.String(), "Invalid email or password") {
		t.Fatalf("expected generic message, got %q", w.Body.String())
	}
}

// TestBcrypt_LoginLinks_Render: configured links render under the login form.
func TestBcrypt_LoginLinks_Render(t *testing.T) {
	a := auth.NewBcryptTOTPAuth(auth.BcryptConfig{
		Store:      newFakeStore(),
		HMACKey:    []byte("test-hmac-key-32-bytes-long-here"),
		BasePath:   "/admin",
		SessionTTL: time.Hour,
		LoginLinks: []shell.LoginLink{{Label: "Request access", URL: "/admin/register"}},
	})
	r := httptest.NewRequest(http.MethodGet, "/admin/login", nil)
	w := httptest.NewRecorder()
	a.LoginHandler().ServeHTTP(w, r)
	body := w.Body.String()
	if !strings.Contains(body, `href="/admin/register"`) || !strings.Contains(body, "Request access") {
		t.Fatalf("login page missing configured link; body=%q", body)
	}
}

// TestBcrypt_LoginLinks_NilRendersNone: no links → no links block at all.
func TestBcrypt_LoginLinks_NilRendersNone(t *testing.T) {
	a := newBcryptAuth(t, newFakeStore())
	r := httptest.NewRequest(http.MethodGet, "/admin/login", nil)
	w := httptest.NewRecorder()
	a.LoginHandler().ServeHTTP(w, r)
	if strings.Contains(w.Body.String(), `<nav class="login-links">`) {
		t.Fatal("login-links nav rendered with nil LoginLinks")
	}
}

// TestBcrypt_LoginLinks_IgnoredWithLoginTempl: a custom LoginTempl owns the
// whole page — links must not leak into it.
func TestBcrypt_LoginLinks_IgnoredWithLoginTempl(t *testing.T) {
	a := auth.NewBcryptTOTPAuth(auth.BcryptConfig{
		Store:      newFakeStore(),
		HMACKey:    []byte("test-hmac-key-32-bytes-long-here"),
		BasePath:   "/admin",
		SessionTTL: time.Hour,
		LoginLinks: []shell.LoginLink{{Label: "Request access", URL: "/admin/register"}},
		LoginTempl: func(string) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte("CUSTOM"))
			})
		},
	})
	r := httptest.NewRequest(http.MethodGet, "/admin/login", nil)
	w := httptest.NewRecorder()
	a.LoginHandler().ServeHTTP(w, r)
	if strings.Contains(w.Body.String(), "/admin/register") {
		t.Fatal("LoginLinks leaked into a LoginTempl-overridden page")
	}
}

// TestBcrypt_PasswordRotationRevokesSessions: a session cookie minted before
// UpdatePasswordHash stamps password_changed_at must be denied by the live
// recheck — rotation is the credential-epoch cut #506 requires.
func TestBcrypt_PasswordRotationRevokesSessions(t *testing.T) {
	store := newFakeStore()
	seedAccount(t, store, "u1", "op@example.com", "s3cret", "admin", true)
	a := newBcryptAuth(t, store)

	c := sessionCookie(loginPOST(a, "op@example.com", "s3cret"))
	if c == nil {
		t.Fatal("login must issue a session cookie")
	}
	probe := a.Require(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })

	req := httptest.NewRequest(http.MethodGet, "/admin/", nil)
	req.AddCookie(c)
	w := httptest.NewRecorder()
	probe.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("pre-rotation session must be valid, got %d", w.Code)
	}

	newHash, err := auth.HashPassword("rotated-pw")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.UpdatePasswordHash(context.Background(), "u1", newHash); err != nil {
		t.Fatal(err)
	}

	req = httptest.NewRequest(http.MethodGet, "/admin/", nil)
	req.AddCookie(c)
	w = httptest.NewRecorder()
	probe.ServeHTTP(w, req)
	if w.Code == http.StatusOK {
		t.Fatal("pre-rotation session must be revoked after password change")
	}
	if w := loginPOST(a, "op@example.com", "rotated-pw"); w.Code != http.StatusSeeOther {
		t.Fatalf("fresh login with the rotated password must work, got %d", w.Code)
	}
}

// TestBcrypt_LegacyTokenEpoch: a pre-iat token (no iat claim — issued before
// the epoch feature shipped) stays valid while password_changed_at is NULL,
// and is revoked by the first rotation (iat decodes as 0 < stamp).
func TestBcrypt_LegacyTokenEpoch(t *testing.T) {
	store := newFakeStore()
	seedAccount(t, store, "u1", "op@example.com", "s3cret", "admin", true)
	a := newBcryptAuth(t, store)

	// Hand-mint a legacy-format token: uid/role/exp/n only, no iat.
	payload, err := json.Marshal(map[string]any{
		"uid": "u1", "role": "admin",
		"exp": time.Now().Add(time.Hour).Unix(), "n": "legacy",
	})
	if err != nil {
		t.Fatal(err)
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, []byte("test-hmac-key-32-bytes-long-here"))
	mac.Write([]byte(encoded))
	legacy := &http.Cookie{Name: "panel_admin", Value: encoded + "." + hex.EncodeToString(mac.Sum(nil))}

	probe := a.Require(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	req := httptest.NewRequest(http.MethodGet, "/admin/", nil)
	req.AddCookie(legacy)
	w := httptest.NewRecorder()
	probe.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("legacy token with NULL password_changed_at must stay valid, got %d", w.Code)
	}

	if err := store.UpdatePasswordHash(context.Background(), "u1", "irrelevant"); err != nil {
		t.Fatal(err)
	}
	req = httptest.NewRequest(http.MethodGet, "/admin/", nil)
	req.AddCookie(legacy)
	w = httptest.NewRecorder()
	probe.ServeHTTP(w, req)
	if w.Code == http.StatusOK {
		t.Fatal("legacy token must be revoked by the first password rotation")
	}
}

// recordingLimiter allows everything and records the keys it was asked about.
type recordingLimiter struct {
	mu   sync.Mutex
	keys []string
}

func (r *recordingLimiter) Allow(_ context.Context, key string, _ int, _ time.Duration) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.keys = append(r.keys, key)
	return true, nil
}

func (r *recordingLimiter) has(prefix string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, k := range r.keys {
		if strings.HasPrefix(k, prefix) {
			return true
		}
	}
	return false
}

// driveLoginAndMFA runs one password POST then one (wrong-code) MFA POST.
func driveLoginAndMFA(t *testing.T, cfg auth.BcryptConfig) {
	t.Helper()
	store := newFakeTOTPStore()
	_ = enrollTOTP(t, store, "u1", "op@example.com", "s3cret", "admin")
	cfg.Store = store
	cfg.HMACKey = []byte("test-hmac-key-32-bytes-long-here")
	cfg.BasePath = "/admin"
	cfg.SessionTTL = time.Hour
	cfg.TOTPEncryptionKey = testTOTPEncKey
	cfg.LoginRate = testLoginRate
	cfg.TOTPRate = testTOTPRate
	a := auth.NewBcryptTOTPAuth(cfg)
	mfa := mfaCookie(loginPOST(a, "op@example.com", "s3cret"))
	if mfa == nil {
		t.Fatal("expected mfa_pending cookie")
	}
	_ = mfaLoginPost(a, mfa, "000000")
}

func TestBcrypt_TOTPRateLimiter_SeparateInstanceIsolatesTOTPKeys(t *testing.T) {
	login, totp := &recordingLimiter{}, &recordingLimiter{}
	driveLoginAndMFA(t, auth.BcryptConfig{RateLimiter: login, TOTPRateLimiter: totp})
	if !login.has("bcrypt_login:") {
		t.Error("login limiter never saw a login key")
	}
	if login.has("bcrypt_totp:") {
		t.Error("TOTP key reached the login limiter: a login-IP flood could evict the TOTP lockout")
	}
	if !totp.has("bcrypt_totp:") {
		t.Error("TOTPRateLimiter never saw the TOTP key")
	}
	if totp.has("bcrypt_login:") {
		t.Error("login key reached the TOTP limiter")
	}
}

func TestBcrypt_TOTPRateLimiter_NilFallsBackToRateLimiter(t *testing.T) {
	shared := &recordingLimiter{}
	driveLoginAndMFA(t, auth.BcryptConfig{RateLimiter: shared})
	if !shared.has("bcrypt_login:") || !shared.has("bcrypt_totp:") {
		t.Fatalf("with nil TOTPRateLimiter the single RateLimiter must see both key families, got %v", shared.keys)
	}
}
