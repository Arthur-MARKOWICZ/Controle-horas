package config

import (
	"strings"
	"testing"
)

func baseEnvironment() map[string]string {
	return map[string]string{
		"DATABASE_URL":       "postgres://localhost/test",
		"JWT_ACCESS_SECRET":  strings.Repeat("a", 32),
		"JWT_REFRESH_SECRET": strings.Repeat("b", 32),
		"NODE_ENV":           "test",
	}
}

func with(overrides map[string]string) map[string]string {
	environment := baseEnvironment()
	for key, value := range overrides {
		environment[key] = value
	}
	return environment
}

func TestLoadConservativeDefaults(t *testing.T) {
	config, err := Load(baseEnvironment())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if config.DatabasePoolMax != 5 || config.JWTAccessTTLSeconds != 900 || config.CookieSecure {
		t.Fatalf("unexpected defaults: %+v", config)
	}
	if config.JWTRefreshTTLSeconds != 2_592_000 || config.BcryptRounds != 10 || config.Port != 8080 {
		t.Fatalf("unexpected defaults: %+v", config)
	}
	if config.TimeZone != "America/Sao_Paulo" || config.NodeEnv != "test" || !config.OpenAPIEnabled {
		t.Fatalf("unexpected defaults: %+v", config)
	}
	if config.LogLevel != "info" || config.SMTPURL != nil || config.SMTPFrom != nil || config.PublicAppURL != nil {
		t.Fatalf("unexpected defaults: %+v", config)
	}
	if config.CORSAllowedOrigins == nil || len(config.CORSAllowedOrigins) != 0 {
		t.Fatalf("CORS origins must be an empty, non-nil slice: %#v", config.CORSAllowedOrigins)
	}
}

func TestLoadHolidayProviderDefaults(t *testing.T) {
	config, err := Load(baseEnvironment())
	if err != nil {
		t.Fatal(err)
	}
	if config.NagerBaseURL != "https://date.nager.at" || config.NagerTimeoutMs != 5_000 || config.HolidaySyncRateLimitPerMinute != 5 {
		t.Fatalf("unexpected holiday defaults: %+v", config)
	}
}

func TestLoadProductionDefaults(t *testing.T) {
	config, err := Load(with(map[string]string{"NODE_ENV": "production"}))
	if err != nil {
		t.Fatal(err)
	}
	if !config.CookieSecure || config.OpenAPIEnabled || config.LogLevel != "warn" {
		t.Fatalf("unexpected production defaults: %+v", config)
	}
}

func TestLoadDefaultsNodeEnvToDevelopment(t *testing.T) {
	environment := baseEnvironment()
	delete(environment, "NODE_ENV")
	config, err := Load(environment)
	if err != nil {
		t.Fatal(err)
	}
	if config.NodeEnv != "development" {
		t.Fatalf("NodeEnv = %q", config.NodeEnv)
	}
}

func TestLoadParsesOptionalValues(t *testing.T) {
	config, err := Load(with(map[string]string{
		"CORS_ALLOWED_ORIGINS": " https://a.test , ,https://b.test",
		"SMTP_URL":             " smtp://mail ",
		"SMTP_FROM":            "noreply@example.com",
		"PUBLIC_APP_URL":       "https://app.test/",
		"NAGER_BASE_URL":       "https://example.test/",
		"COOKIE_SECURE":        " TRUE ",
		"OPENAPI_ENABLED":      "false",
		"LOG_LEVEL":            "debug",
		"PORT":                 "3000",
		"DB_POOL_MAX":          "3abc",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(config.CORSAllowedOrigins, "|") != "https://a.test|https://b.test" {
		t.Fatalf("CORS = %#v", config.CORSAllowedOrigins)
	}
	if *config.SMTPURL != "smtp://mail" || *config.SMTPFrom != "noreply@example.com" || *config.PublicAppURL != "https://app.test" {
		t.Fatalf("unexpected optional values: %+v", config)
	}
	if config.NagerBaseURL != "https://example.test" || !config.CookieSecure || config.OpenAPIEnabled {
		t.Fatalf("unexpected values: %+v", config)
	}
	if config.LogLevel != "debug" || config.Port != 3000 || config.DatabasePoolMax != 3 {
		t.Fatalf("unexpected values: %+v", config)
	}
}

func TestLoadTreatsSlashOnlyPublicURLAsNull(t *testing.T) {
	config, err := Load(with(map[string]string{"PUBLIC_APP_URL": "/"}))
	if err != nil {
		t.Fatal(err)
	}
	if config.PublicAppURL != nil {
		t.Fatalf("PublicAppURL = %q", *config.PublicAppURL)
	}
}

func TestLoadValidationErrors(t *testing.T) {
	cases := []struct {
		name      string
		overrides map[string]string
		message   string
	}{
		{"missing database URL", map[string]string{"DATABASE_URL": ""}, "DATABASE_URL is required"},
		{"blank database URL", map[string]string{"DATABASE_URL": "   "}, "DATABASE_URL is required"},
		{"missing access secret", map[string]string{"JWT_ACCESS_SECRET": ""}, "JWT_ACCESS_SECRET is required"},
		{"short secret", map[string]string{"JWT_ACCESS_SECRET": strings.Repeat("a", 31)}, "JWT secrets must contain at least 32 bytes"},
		{"equal secrets", map[string]string{"JWT_REFRESH_SECRET": strings.Repeat("a", 32)}, "JWT_ACCESS_SECRET and JWT_REFRESH_SECRET must be different"},
		{"pool limit", map[string]string{"DB_POOL_MAX": "50"}, "DB_POOL_MAX must be an integer between 1 and 5"},
		{"pool not a number", map[string]string{"DB_POOL_MAX": "abc"}, "DB_POOL_MAX must be an integer between 1 and 5"},
		{"timezone", map[string]string{"TIME_ZONE": "UTC"}, "TIME_ZONE must be America/Sao_Paulo"},
		{"node env", map[string]string{"NODE_ENV": "staging"}, "NODE_ENV must be development, test or production"},
		{"cookie secure", map[string]string{"COOKIE_SECURE": "yes"}, "COOKIE_SECURE must be true or false"},
		{"bcrypt", map[string]string{"BCRYPT_ROUNDS": "9"}, "BCRYPT_ROUNDS must be an integer between 10 and 14"},
		{"port", map[string]string{"PORT": "70000"}, "PORT must be an integer between 1 and 65535"},
		{"holiday timeout", map[string]string{"NAGER_TIMEOUT_MS": "10"}, "NAGER_TIMEOUT_MS must be an integer between 500 and 30000"},
		{"holiday rate limit", map[string]string{"HOLIDAY_SYNC_RATE_LIMIT_PER_MINUTE": "0"}, "HOLIDAY_SYNC_RATE_LIMIT_PER_MINUTE must be an integer between 1 and 1000"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := Load(with(testCase.overrides))
			if err == nil || err.Error() != testCase.message {
				t.Fatalf("error = %v, want %q", err, testCase.message)
			}
		})
	}
}

func TestParseIntegerPrefixLikeJavaScript(t *testing.T) {
	cases := []struct {
		raw   string
		value int
		ok    bool
	}{
		{"12", 12, true}, {"+7", 7, true}, {"-3", -3, true}, {"12abc", 12, true}, {"1.9", 1, true},
		{"1e3", 1, true}, {"abc", 0, false}, {"-", 0, false}, {"", 0, false},
	}
	for _, testCase := range cases {
		value, ok := parseIntPrefix(testCase.raw)
		if value != testCase.value || ok != testCase.ok {
			t.Errorf("parseIntPrefix(%q) = %d,%v want %d,%v", testCase.raw, value, ok, testCase.value, testCase.ok)
		}
	}
}
