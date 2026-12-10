package auth_test

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/anatolykoptev/go-panel/auth"
)

// verifierStore is a store that compares the password itself and hands out no hash. Its GetByEmail
// deliberately returns an account whose hash matches "decoy": a sign-in that still compared against
// GetByEmail's hash would let "decoy" in and keep "right" out.
type verifierStore struct {
	*fakeStore
	password string
	err      error
	nilAcct  bool
	verified int
}

func (v *verifierStore) VerifyCredentials(_ context.Context, email, password string) (*auth.Account, error) {
	v.verified++
	if v.err != nil {
		return nil, v.err
	}
	if v.nilAcct {
		return nil, nil
	}
	if email != "op@example.com" || password != v.password {
		return nil, auth.ErrAccountNotFound
	}
	return &auth.Account{ID: "u1", Email: email, Name: email, Role: "admin", Active: true}, nil
}

func newVerifierStore(t *testing.T) *verifierStore {
	t.Helper()
	fs := newFakeStore()
	seedAccount(t, fs, "u1", "op@example.com", "decoy", "admin", true)
	return &verifierStore{fakeStore: fs, password: "right"}
}

func TestBcrypt_CredentialVerifier_Login(t *testing.T) {
	cases := []struct {
		name     string
		password string
		mutate   func(*verifierStore)
		want     int
	}{
		{"verifier accepts", "right", nil, http.StatusSeeOther},
		{"verifier refuses a password the GetByEmail hash would accept", "decoy", nil, http.StatusUnauthorized},
		{"verifier says not found", "wrong", nil, http.StatusUnauthorized},
		{"verifier store failure refuses", "right", func(v *verifierStore) { v.err = errors.New("db down") }, http.StatusUnauthorized},
		{"verifier returns neither account nor error", "right", func(v *verifierStore) { v.nilAcct = true }, http.StatusUnauthorized},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := newVerifierStore(t)
			if tc.mutate != nil {
				tc.mutate(store)
			}
			w := loginPOST(newBcryptAuth(t, store), "op@example.com", tc.password)
			if w.Code != tc.want {
				t.Fatalf("status = %d, want %d", w.Code, tc.want)
			}
			if (tc.want == http.StatusSeeOther) != (sessionCookie(w) != nil) {
				t.Fatalf("session cookie presence does not match status %d", w.Code)
			}
			if store.verified != 1 || store.getByEmailCalls != 0 {
				t.Fatalf("VerifyCredentials calls = %d, GetByEmail calls = %d, want 1 and 0", store.verified, store.getByEmailCalls)
			}
		})
	}
}

func TestVerifyAccountPassword_CredentialVerifier(t *testing.T) {
	store := newVerifierStore(t)
	ctx := context.Background()
	if !auth.VerifyAccountPassword(ctx, store, "op@example.com", "right") {
		t.Fatal("the verifier's password was refused")
	}
	if auth.VerifyAccountPassword(ctx, store, "op@example.com", "decoy") {
		t.Fatal("the GetByEmail hash was consulted: decoy accepted")
	}
	store.nilAcct = true
	if auth.VerifyAccountPassword(ctx, store, "op@example.com", "right") {
		t.Fatal("a nil account with no error was accepted")
	}
}
