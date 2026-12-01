// Package config ports backend/src/config.ts: same environment variable names,
// defaults, validation order and error messages.
package config

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
)

// SaoPauloTimeZone is the only accepted TIME_ZONE.
const SaoPauloTimeZone = "America/Sao_Paulo"

// Config mirrors AppConfig from the TypeScript backend. Nullable values are pointers.
type Config struct {
	DatabaseURL                   string
	DatabasePoolMax               int
	JWTAccessSecret               string
	JWTRefreshSecret              string
	JWTAccessTTLSeconds           int
	JWTRefreshTTLSeconds          int
	BcryptRounds                  int
	CookieSecure                  bool
	CORSAllowedOrigins            []string
	TimeZone                      string
	Port                          int
	NodeEnv                       string // "development" | "test" | "production"
	OpenAPIEnabled                bool
	LogLevel                      string
	SMTPURL                       *string
	SMTPFrom                      *string
	PublicAppURL                  *string
	NagerBaseURL                  string
	NagerTimeoutMs                int
	HolidaySyncRateLimitPerMinute int
}

// LoadFromEnv reads the process environment.
func LoadFromEnv() (Config, error) {
	environment := map[string]string{}
	for _, pair := range os.Environ() {
		if key, value, found := strings.Cut(pair, "="); found {
			environment[key] = value
		}
	}
	return Load(environment)
}

// Load validates the given environment. A missing variable and an empty or blank one are equivalent.
func Load(environment map[string]string) (Config, error) {
	get := func(name string) string { return strings.TrimSpace(environment[name]) }

	nodeEnv := get("NODE_ENV")
	if nodeEnv == "" {
		nodeEnv = "development"
	}
	if nodeEnv != "development" && nodeEnv != "test" && nodeEnv != "production" {
		return Config{}, errors.New("NODE_ENV must be development, test or production")
	}

	jwtAccessSecret, err := required(get, "JWT_ACCESS_SECRET")
	if err != nil {
		return Config{}, err
	}
	jwtRefreshSecret, err := required(get, "JWT_REFRESH_SECRET")
	if err != nil {
		return Config{}, err
	}
	if len(jwtAccessSecret) < 32 || len(jwtRefreshSecret) < 32 {
		return Config{}, errors.New("JWT secrets must contain at least 32 bytes")
	}
	if jwtAccessSecret == jwtRefreshSecret {
		return Config{}, errors.New("JWT_ACCESS_SECRET and JWT_REFRESH_SECRET must be different")
	}

	timeZone := get("TIME_ZONE")
	if timeZone == "" {
		timeZone = SaoPauloTimeZone
	}
	if timeZone != SaoPauloTimeZone {
		return Config{}, fmt.Errorf("TIME_ZONE must be %s", SaoPauloTimeZone)
	}

	config := Config{
		JWTAccessSecret:  jwtAccessSecret,
		JWTRefreshSecret: jwtRefreshSecret,
		TimeZone:         timeZone,
		NodeEnv:          nodeEnv,
	}
	// Same order as the object literal in config.ts, so the first reported error matches.
	steps := []func() error{
		func() (err error) { config.DatabaseURL, err = required(get, "DATABASE_URL"); return },
		func() (err error) { config.DatabasePoolMax, err = integer(get, "DB_POOL_MAX", 5, 1, 5); return },
		func() (err error) {
			config.JWTAccessTTLSeconds, err = integer(get, "JWT_ACCESS_TTL_SECONDS", 900, 60, 86_400)
			return
		},
		func() (err error) {
			config.JWTRefreshTTLSeconds, err = integer(get, "JWT_REFRESH_TTL_SECONDS", 2_592_000, 3_600, 31_536_000)
			return
		},
		func() (err error) { config.BcryptRounds, err = integer(get, "BCRYPT_ROUNDS", 10, 10, 14); return },
		func() (err error) {
			config.CookieSecure, err = boolean(get, "COOKIE_SECURE", nodeEnv == "production")
			return
		},
		func() (err error) { config.Port, err = integer(get, "PORT", 8080, 1, 65_535); return },
		func() (err error) {
			config.OpenAPIEnabled, err = boolean(get, "OPENAPI_ENABLED", nodeEnv != "production")
			return
		},
		func() (err error) {
			config.NagerTimeoutMs, err = integer(get, "NAGER_TIMEOUT_MS", 5_000, 500, 30_000)
			return
		},
		func() (err error) {
			config.HolidaySyncRateLimitPerMinute, err = integer(get, "HOLIDAY_SYNC_RATE_LIMIT_PER_MINUTE", 5, 1, 1_000)
			return
		},
	}
	for _, step := range steps {
		if err := step(); err != nil {
			return Config{}, err
		}
	}

	config.CORSAllowedOrigins = []string{}
	for _, origin := range strings.Split(environment["CORS_ALLOWED_ORIGINS"], ",") {
		if trimmed := strings.TrimSpace(origin); trimmed != "" {
			config.CORSAllowedOrigins = append(config.CORSAllowedOrigins, trimmed)
		}
	}

	config.LogLevel = get("LOG_LEVEL")
	if config.LogLevel == "" {
		config.LogLevel = "info"
		if nodeEnv == "production" {
			config.LogLevel = "warn"
		}
	}
	config.SMTPURL = optional(get("SMTP_URL"))
	config.SMTPFrom = optional(get("SMTP_FROM"))
	config.PublicAppURL = optional(strings.TrimSuffix(get("PUBLIC_APP_URL"), "/"))
	nagerBaseURL := get("NAGER_BASE_URL")
	if nagerBaseURL == "" {
		nagerBaseURL = "https://date.nager.at"
	}
	config.NagerBaseURL = strings.TrimSuffix(nagerBaseURL, "/")
	return config, nil
}

func optional(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func required(get func(string) string, name string) (string, error) {
	value := get(name)
	if value == "" {
		return "", fmt.Errorf("%s is required", name)
	}
	return value, nil
}

func integer(get func(string) string, name string, fallback, min, max int) (int, error) {
	value, ok := fallback, true
	if raw := get(name); raw != "" {
		value, ok = parseIntPrefix(raw)
	}
	if !ok || value < min || value > max {
		return 0, fmt.Errorf("%s must be an integer between %d and %d", name, min, max)
	}
	return value, nil
}

func boolean(get func(string) string, name string, fallback bool) (bool, error) {
	switch strings.ToLower(get(name)) {
	case "":
		return fallback, nil
	case "true":
		return true, nil
	case "false":
		return false, nil
	}
	return false, fmt.Errorf("%s must be true or false", name)
}

var integerPrefix = regexp.MustCompile(`^[+-]?\d+`)

// parseIntPrefix reproduces Number.parseInt(raw, 10): it reads the leading integer and ignores the rest.
func parseIntPrefix(raw string) (int, bool) {
	match := integerPrefix.FindString(raw)
	if match == "" {
		return 0, false
	}
	value, err := strconv.Atoi(match)
	if err != nil {
		return 0, false
	}
	return value, true
}
