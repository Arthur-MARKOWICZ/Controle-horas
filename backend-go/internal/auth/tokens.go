package auth

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"controle-horas/backend-go/internal/clock"
	"controle-horas/backend-go/internal/users"
)

// Token types carried in the "type" claim.
const (
	TokenAccess  = "access"
	TokenRefresh = "refresh"
)

// hmacAlgorithms are the algorithms fast-jwt accepts for a string secret.
var hmacAlgorithms = []string{"HS256", "HS384", "HS512"}

var errInvalidToken = errors.New("invalid token")

// TokenPayload is what the TS code passes to jwt.sign; Family is set only on refresh tokens.
type TokenPayload struct {
	Subject string
	ID      string
	Type    string
	Family  string
}

// Claims are the verified claims. String claims of another JSON type come back empty; ExpiresAt is
// nil when the token has no exp (fast-jwt then accepts it forever, and so does Verify).
type Claims struct {
	Subject   string
	ID        string
	Type      string
	Family    string
	ExpiresAt *float64
}

// signedClaims serializes in the exact order @fastify/jwt produces: payload keys, then iat, exp.
type signedClaims struct {
	Subject   string `json:"sub"`
	ID        string `json:"jti"`
	Type      string `json:"type"`
	Family    string `json:"family,omitempty"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
}

func (signedClaims) GetExpirationTime() (*jwt.NumericDate, error) { return nil, nil }
func (signedClaims) GetIssuedAt() (*jwt.NumericDate, error)       { return nil, nil }
func (signedClaims) GetNotBefore() (*jwt.NumericDate, error)      { return nil, nil }
func (signedClaims) GetIssuer() (string, error)                   { return "", nil }
func (signedClaims) GetSubject() (string, error)                  { return "", nil }
func (signedClaims) GetAudience() (jwt.ClaimStrings, error)       { return nil, nil }

// Codec signs and verifies HS256 JWTs exactly like one @fastify/jwt namespace (fast-jwt): same
// header, same claim order, same exp/nbf rules, so tokens are interchangeable between backends.
type Codec struct{ secret []byte }

func NewCodec(secret string) *Codec { return &Codec{secret: []byte(secret)} }

// Sign is jwt.sign(payload, { expiresIn: ttlSeconds }) at instant issuedAt:
// iat = floor(now/1000), exp = floor((now + ttl*1000)/1000).
func (c *Codec) Sign(payload TokenPayload, issuedAt time.Time, ttlSeconds int) (string, error) {
	nowMillis := issuedAt.UnixMilli()
	claims := signedClaims{
		Subject: payload.Subject, ID: payload.ID, Type: payload.Type, Family: payload.Family,
		IssuedAt:  floorDiv(nowMillis, 1_000),
		ExpiresAt: floorDiv(nowMillis+int64(ttlSeconds)*1_000, 1_000),
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(c.secret)
}

func floorDiv(value, divisor int64) int64 {
	quotient := value / divisor
	if value%divisor != 0 && (value < 0) != (divisor < 0) {
		quotient--
	}
	return quotient
}

// Verify checks signature (HS256/384/512), crit, exp (valid while now <= exp*1000 ms) and nbf
// (valid once now >= nbf*1000 ms), like fast-jwt with clockTolerance 0.
func (c *Codec) Verify(token string, now time.Time) (Claims, error) {
	parser := jwt.NewParser(jwt.WithValidMethods(hmacAlgorithms), jwt.WithoutClaimsValidation(), jwt.WithJSONNumber())
	parsed, err := parser.Parse(token, func(*jwt.Token) (any, error) { return c.secret, nil })
	if err != nil {
		return Claims{}, err
	}
	if _, hasCrit := parsed.Header["crit"]; hasCrit {
		// fast-jwt is configured without allowedCritHeaders, so any crit header is rejected.
		return Claims{}, errInvalidToken
	}
	payload, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		return Claims{}, errInvalidToken
	}
	nowMillis := float64(now.UnixMilli())
	expiresAt, err := numericClaim(payload, "exp")
	if err != nil || (expiresAt != nil && !(nowMillis <= *expiresAt*1_000)) {
		return Claims{}, errInvalidToken
	}
	notBefore, err := numericClaim(payload, "nbf")
	if err != nil || (notBefore != nil && !(nowMillis >= *notBefore*1_000)) {
		return Claims{}, errInvalidToken
	}
	return Claims{
		Subject: stringClaim(payload, "sub"), ID: stringClaim(payload, "jti"), Type: stringClaim(payload, "type"),
		Family: stringClaim(payload, "family"), ExpiresAt: expiresAt,
	}, nil
}

func numericClaim(payload jwt.MapClaims, name string) (*float64, error) {
	raw, present := payload[name]
	if !present {
		return nil, nil
	}
	number, ok := raw.(json.Number)
	if !ok {
		return nil, errInvalidToken
	}
	value, err := number.Float64()
	if err != nil || math.IsNaN(value) {
		return nil, errInvalidToken
	}
	return &value, nil
}

func stringClaim(payload jwt.MapClaims, name string) string {
	value, _ := payload[name].(string)
	return value
}

// Denylist ports AccessTokenDenylist: revoked access-token ids kept in memory until their exp.
// Like the TS version it is per process, so a logout is not seen by other replicas.
type Denylist struct {
	mutex  sync.Mutex
	tokens map[string]float64 // jti -> expiration in Unix milliseconds
	clock  clock.Clock
}

func NewDenylist(clk clock.Clock) *Denylist {
	return &Denylist{tokens: map[string]float64{}, clock: clk}
}

// Revoke denies jti until expirationSeconds (the exp claim).
func (d *Denylist) Revoke(jti string, expirationSeconds float64) {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	d.cleanup()
	d.tokens[jti] = expirationSeconds * 1_000
}

// Has reports whether jti is revoked and not yet expired.
func (d *Denylist) Has(jti string) bool {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	d.cleanup()
	return d.tokens[jti] > d.nowMillis()
}

// Len returns the number of live entries (after cleanup).
func (d *Denylist) Len() int {
	d.mutex.Lock()
	defer d.mutex.Unlock()
	d.cleanup()
	return len(d.tokens)
}

func (d *Denylist) nowMillis() float64 { return float64(d.clock.Now().UnixMilli()) }

func (d *Denylist) cleanup() {
	now := d.nowMillis()
	for jti, expiration := range d.tokens {
		if expiration <= now {
			delete(d.tokens, jti)
		}
	}
}

// BearerToken ports bearer() of app.ts: the trimmed token after "Bearer ", or "" (TS null).
func BearerToken(header string) string {
	token, found := strings.CutPrefix(header, "Bearer ")
	if !found {
		return ""
	}
	return users.TrimSpace(token)
}
