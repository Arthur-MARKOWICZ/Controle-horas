package auth_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"testing"
	"time"

	"controle-horas/backend-go/internal/auth"
	"controle-horas/backend-go/internal/testutil"
)

const (
	accessSecret  = "integration-access-secret-that-is-long-enough"
	refreshSecret = "integration-refresh-secret-that-is-long-enough"
	userID        = "00000000-0000-4000-8000-000000000001"
)

// Tokens signed by the TS backend (@fastify/jwt 10 / fast-jwt 6) with the secrets of
// postgres-integration.test.ts and Date.now() fixed at 2026-07-14T15:00:00Z:
//
//	app.jwt.access.sign({ sub, jti, type: 'access' }, { expiresIn: 900 })
//	app.jwt.refresh.sign({ sub, jti, type: 'refresh', family }, { expiresIn: 2592000 })
const (
	tsAccessToken  = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIwMDAwMDAwMC0wMDAwLTQwMDAtODAwMC0wMDAwMDAwMDAwMDEiLCJqdGkiOiIxMTExMTExMS0xMTExLTQxMTEtODExMS0xMTExMTExMTExMTEiLCJ0eXBlIjoiYWNjZXNzIiwiaWF0IjoxNzg0MDQxMjAwLCJleHAiOjE3ODQwNDIxMDB9.HHZfyA9sdQYqNPjusQffTg0s4Q2_B9htAfomlhxF97w"
	tsRefreshToken = "eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIwMDAwMDAwMC0wMDAwLTQwMDAtODAwMC0wMDAwMDAwMDAwMDEiLCJqdGkiOiIyMjIyMjIyMi0yMjIyLTQyMjItODIyMi0yMjIyMjIyMjIyMjIiLCJ0eXBlIjoicmVmcmVzaCIsImZhbWlseSI6IjMzMzMzMzMzLTMzMzMtNDMzMy04MzMzLTMzMzMzMzMzMzMzMyIsImlhdCI6MTc4NDA0MTIwMCwiZXhwIjoxNzg2NjMzMjAwfQ.6KKAHhFaOdZd1tDSJqmBsBo5urIn14yrBzDKPJAlw98"
)

var tsSignedAt = testutil.MustTime("2026-07-14T15:00:00Z")

func TestCodec_VerifiesTokensSignedByTheTSBackend(t *testing.T) {
	access, err := auth.NewCodec(accessSecret).Verify(tsAccessToken, tsSignedAt.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if access.Subject != userID || access.ID != "11111111-1111-4111-8111-111111111111" || access.Type != auth.TokenAccess ||
		access.Family != "" || access.ExpiresAt == nil || *access.ExpiresAt != 1784042100 {
		t.Fatalf("access claims %+v", access)
	}
	refresh, err := auth.NewCodec(refreshSecret).Verify(tsRefreshToken, tsSignedAt.Add(29*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if refresh.Type != auth.TokenRefresh || refresh.Family != "33333333-3333-4333-8333-333333333333" || refresh.ID != "22222222-2222-4222-8222-222222222222" {
		t.Fatalf("refresh claims %+v", refresh)
	}
}

func TestCodec_SignsByteIdenticalTokensToTheTSBackend(t *testing.T) {
	access, err := auth.NewCodec(accessSecret).Sign(auth.TokenPayload{
		Subject: userID, ID: "11111111-1111-4111-8111-111111111111", Type: auth.TokenAccess,
	}, tsSignedAt, 900)
	if err != nil || access != tsAccessToken {
		t.Fatalf("got %s, %v", access, err)
	}
	refresh, err := auth.NewCodec(refreshSecret).Sign(auth.TokenPayload{
		Subject: userID, ID: "22222222-2222-4222-8222-222222222222", Type: auth.TokenRefresh,
		Family: "33333333-3333-4333-8333-333333333333",
	}, tsSignedAt, 2_592_000)
	if err != nil || refresh != tsRefreshToken {
		t.Fatalf("got %s, %v", refresh, err)
	}
}

func TestCodec_RejectsInvalidTokens(t *testing.T) {
	codec := auth.NewCodec(accessSecret)
	expiresAt := time.Unix(1784042100, 0)
	cases := []struct {
		name  string
		token string
		now   time.Time
	}{
		{"expired one millisecond after exp", tsAccessToken, expiresAt.Add(time.Millisecond)},
		{"wrong secret", tsRefreshToken, tsSignedAt},
		{"tampered payload", tamper(tsAccessToken), tsSignedAt},
		{"garbage", "not-a-token", tsSignedAt},
		{"empty", "", tsSignedAt},
		{"alg none", unsigned(`{"alg":"none","typ":"JWT"}`, `{"sub":"x","jti":"y","type":"access"}`), tsSignedAt},
		{"not yet valid", sign(accessSecret, `{"alg":"HS256","typ":"JWT"}`, `{"sub":"x","jti":"y","type":"access","nbf":1784041260}`), tsSignedAt},
		{"string exp", sign(accessSecret, `{"alg":"HS256","typ":"JWT"}`, `{"sub":"x","jti":"y","type":"access","exp":"1784042100"}`), tsSignedAt},
		{"unsupported crit header", sign(accessSecret, `{"alg":"HS256","typ":"JWT","crit":["b64"],"b64":true}`, `{"sub":"x"}`), tsSignedAt},
		{"RS256 header", sign(accessSecret, `{"alg":"RS256","typ":"JWT"}`, `{"sub":"x"}`), tsSignedAt},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			if claims, err := codec.Verify(testCase.token, testCase.now); err == nil {
				t.Fatalf("accepted %+v", claims)
			}
		})
	}
}

func TestCodec_AcceptsFastJWTBoundariesAndAlgorithms(t *testing.T) {
	codec := auth.NewCodec(accessSecret)
	if _, err := codec.Verify(tsAccessToken, time.Unix(1784042100, 0)); err != nil {
		t.Fatalf("fast-jwt accepts a token at exactly exp: %v", err)
	}
	noExp := sign(accessSecret, `{"alg":"HS256","typ":"JWT"}`, `{"sub":"x","jti":"y","type":"access"}`)
	if _, err := codec.Verify(noExp, tsSignedAt); err != nil {
		t.Fatalf("token without exp: %v", err)
	}
	hs512 := signWith(accessSecret, "HS512", `{"alg":"HS512","typ":"JWT"}`, `{"sub":"x","jti":"y","type":"access","exp":1784042100}`)
	if _, err := codec.Verify(hs512, tsSignedAt); err != nil {
		t.Fatalf("fast-jwt accepts HS512 for an HMAC secret: %v", err)
	}
}

func TestDenylist(t *testing.T) {
	now := testutil.MustTime("2026-07-14T15:00:00Z")
	clk := &mutableClock{now: now}
	denylist := auth.NewDenylist(clk)
	denylist.Revoke("jti", float64(now.Unix()+60))
	if !denylist.Has("jti") || denylist.Has("other") {
		t.Fatal("revoked jti must be denied")
	}
	clk.now = now.Add(time.Minute)
	if denylist.Has("jti") {
		t.Fatal("entries expire with the token")
	}
	if denylist.Len() != 0 {
		t.Fatalf("expired entries must be cleaned, %d left", denylist.Len())
	}
}

func TestBearerToken(t *testing.T) {
	cases := map[string]string{
		"Bearer abc":       "abc",
		"Bearer   abc  ":   "abc",
		"Bearer ":          "",
		"bearer abc":       "",
		"Basic abc":        "",
		"":                 "",
		"Bearer \ufeffabc": "abc",
	}
	for header, want := range cases {
		if got := auth.BearerToken(header); got != want {
			t.Errorf("BearerToken(%q) = %q, want %q", header, got, want)
		}
	}
}

type mutableClock struct{ now time.Time }

func (c *mutableClock) Now() time.Time { return c.now }

func encode(value string) string { return base64.RawURLEncoding.EncodeToString([]byte(value)) }

func unsigned(header, payload string) string { return encode(header) + "." + encode(payload) + "." }

func sign(secret, header, payload string) string { return signWith(secret, "HS256", header, payload) }

func signWith(secret, algorithm, header, payload string) string {
	input := encode(header) + "." + encode(payload)
	hash := sha256.New
	if algorithm == "HS512" {
		hash = sha512.New
	}
	mac := hmac.New(hash, []byte(secret))
	mac.Write([]byte(input))
	return input + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func tamper(token string) string {
	forged := encode(`{"sub":"00000000-0000-4000-8000-000000000002","jti":"x","type":"access","iat":1784041200,"exp":1784042100}`)
	first := len(encode(`{"alg":"HS256","typ":"JWT"}`))
	signature := token[len(token)-43:]
	return token[:first] + "." + forged + "." + signature
}
