package auth

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const issuer = "user"

type testIssuer struct {
	priv  ed25519.PrivateKey
	kid   string
	calls atomic.Int32
}

func newTestIssuer(t *testing.T, kid string) *testIssuer {
	t.Helper()

	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}

	return &testIssuer{priv: priv, kid: kid}
}

func (i *testIssuer) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	i.calls.Add(1)

	pub := i.priv.Public().(ed25519.PublicKey) //nolint:forcetypeassert,errcheck // always ed25519
	_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
		"kty": "OKP", "crv": "Ed25519", "kid": i.kid, "x": base64.RawURLEncoding.EncodeToString(pub),
	}}})
}

func (i *testIssuer) token(t *testing.T, method jwt.SigningMethod, key any, iss string, ttl time.Duration) string {
	t.Helper()

	tok := jwt.NewWithClaims(method, claims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    iss,
			Subject:   strconv.Itoa(42),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(ttl)),
		},
		SessionID: 7,
	})
	tok.Header["kid"] = i.kid

	signed, err := tok.SignedString(key)
	if err != nil {
		t.Fatal(err)
	}

	return signed
}

func TestVerify(t *testing.T) {
	iss := newTestIssuer(t, "k1")
	srv := httptest.NewServer(iss)
	defer srv.Close()

	v := NewVerifier(srv.URL, issuer)
	ctx := context.Background()

	userID, sessionID, err := v.Verify(ctx, iss.token(t, jwt.SigningMethodEdDSA, iss.priv, issuer, time.Minute))
	if err != nil || userID != 42 || sessionID != 7 {
		t.Fatalf("Verify() = %d, %d, %v", userID, sessionID, err)
	}

	for name, token := range map[string]string{
		"expired":      iss.token(t, jwt.SigningMethodEdDSA, iss.priv, issuer, -time.Minute),
		"other issuer": iss.token(t, jwt.SigningMethodEdDSA, iss.priv, "someone", time.Minute),
		"hmac":         iss.token(t, jwt.SigningMethodHS256, []byte("secret"), issuer, time.Minute),
		"garbage":      "not.a.token",
	} {
		if _, _, err = v.Verify(ctx, token); !errors.Is(err, ErrInvalidToken) {
			t.Errorf("%s: Verify() error = %v, want ErrInvalidToken", name, err)
		}
	}

	if calls := iss.calls.Load(); calls != 1 {
		t.Errorf("jwks fetched %d times, want 1", calls)
	}
}

func TestUnknownKidRefetchIsLimited(t *testing.T) {
	iss := newTestIssuer(t, "k1")
	srv := httptest.NewServer(iss)
	defer srv.Close()

	v := NewVerifier(srv.URL, issuer)
	stranger := newTestIssuer(t, "k2")

	for range 3 {
		if _, _, err := v.Verify(context.Background(),
			stranger.token(t, jwt.SigningMethodEdDSA, stranger.priv, issuer, time.Minute)); err == nil {
			t.Fatal("token signed with an unknown key verified")
		}
	}

	if calls := iss.calls.Load(); calls != 1 {
		t.Errorf("jwks fetched %d times, want 1", calls)
	}
}
