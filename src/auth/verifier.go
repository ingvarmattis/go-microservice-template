package auth

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const (
	fetchTimeout   = 5 * time.Second
	minFetchPeriod = time.Minute
	failedRetry    = 5 * time.Second
	maxJWKSBytes   = 64 << 10
)

var (
	ErrInvalidToken = errors.New("invalid token")
	ErrUnknownKey   = errors.New("unknown signing key")
)

type claims struct {
	jwt.RegisteredClaims
	SessionID int64 `json:"sid"`
}

type jwks struct {
	Keys []struct {
		Kty string `json:"kty"`
		Crv string `json:"crv"`
		X   string `json:"x"`
		Kid string `json:"kid"`
	} `json:"keys"`
}

// Verifier checks the user service's Ed25519 access tokens; its JWKS is refetched on an unknown kid, at most once a minute.
type Verifier struct {
	url    string
	client *http.Client
	parser *jwt.Parser

	fetchMu   sync.Mutex
	nextFetch time.Time

	mu   sync.RWMutex
	keys map[string]ed25519.PublicKey
}

func NewVerifier(jwksURL, issuer string) *Verifier {
	return &Verifier{
		url:    jwksURL,
		client: &http.Client{Timeout: fetchTimeout},
		parser: jwt.NewParser(
			jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}),
			jwt.WithIssuer(issuer),
			jwt.WithExpirationRequired(),
		),
	}
}

func (v *Verifier) Verify(ctx context.Context, token string) (userID, sessionID int64, err error) {
	var c claims
	if _, err = v.parser.ParseWithClaims(token, &c, func(t *jwt.Token) (any, error) { return v.key(ctx, t) }); err != nil {
		return 0, 0, fmt.Errorf("%w: %w", ErrInvalidToken, err)
	}

	userID, err = strconv.ParseInt(c.Subject, 10, 64)
	if err != nil || c.SessionID == 0 {
		return 0, 0, ErrInvalidToken
	}

	return userID, c.SessionID, nil
}

func (v *Verifier) key(ctx context.Context, t *jwt.Token) (any, error) {
	kid, _ := t.Header["kid"].(string)

	if key, ok := v.cached(kid); ok {
		return key, nil
	}

	if err := v.refresh(ctx, kid); err != nil {
		return nil, err
	}

	if key, ok := v.cached(kid); ok {
		return key, nil
	}

	return nil, ErrUnknownKey
}

func (v *Verifier) cached(kid string) (ed25519.PublicKey, bool) {
	v.mu.RLock()
	defer v.mu.RUnlock()

	key, ok := v.keys[kid]

	return key, ok
}

func (v *Verifier) refresh(ctx context.Context, kid string) error {
	v.fetchMu.Lock()
	defer v.fetchMu.Unlock()

	if _, ok := v.cached(kid); ok || time.Now().Before(v.nextFetch) {
		return nil
	}

	keys, err := v.fetch(ctx)
	if err != nil {
		v.nextFetch = time.Now().Add(failedRetry)
		return err
	}
	v.nextFetch = time.Now().Add(minFetchPeriod)

	v.mu.Lock()
	v.keys = keys
	v.mu.Unlock()

	return nil
}

func (v *Verifier) fetch(ctx context.Context) (map[string]ed25519.PublicKey, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.url, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("jwks request | %w", err)
	}

	resp, err := v.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetch jwks | %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("fetch jwks: status %d", resp.StatusCode)
	}

	var set jwks
	if err = json.NewDecoder(http.MaxBytesReader(nil, resp.Body, maxJWKSBytes)).Decode(&set); err != nil {
		return nil, fmt.Errorf("decode jwks | %w", err)
	}

	keys := make(map[string]ed25519.PublicKey, len(set.Keys))
	for _, k := range set.Keys {
		if k.Kty != "OKP" || k.Crv != "Ed25519" {
			continue
		}

		raw, err := base64.RawURLEncoding.DecodeString(k.X)
		if err != nil || len(raw) != ed25519.PublicKeySize {
			continue
		}

		keys[k.Kid] = ed25519.PublicKey(raw)
	}

	return keys, nil
}
