package holidays

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/domain"
)

const (
	maxProviderEntriesPerYear = 400
	maxProviderNameLength     = 160
)

// Messages of the provider failures (nager-holiday-provider.ts).
const (
	messageProviderUnavailable = "Holiday provider is unavailable: "
	messageProviderStatus      = "Holiday provider responded with status %d"
	messageProviderPayload     = "Holiday provider returned an invalid payload"
)

// ProvidedHoliday is one row the provider wants persisted (ProvidedHoliday / SyncedHolidayInput).
// SubdivisionCode is nil for a national holiday.
type ProvidedHoliday struct {
	Date            string
	Name            string
	ExternalKey     string
	SubdivisionCode *string
	Scope           domain.HolidayScope
}

// Provider fetches the public holidays of one year (HolidayProvider).
type Provider interface {
	FetchYear(ctx context.Context, year int, countryCode string) ([]ProvidedHoliday, error)
}

// NagerProvider ports NagerHolidayProvider: GET {baseURL}/api/v3/PublicHolidays/{year}/{country}.
type NagerProvider struct {
	baseURL string
	client  *http.Client
}

// NewNagerProvider builds the provider from NAGER_BASE_URL (no trailing slash, as config
// normalizes it) and NAGER_TIMEOUT_MS. The timeout covers the whole request, body included,
// like AbortSignal.timeout on fetch.
func NewNagerProvider(baseURL string, timeout time.Duration) *NagerProvider {
	return &NagerProvider{baseURL: baseURL, client: &http.Client{Timeout: timeout}}
}

func (p *NagerProvider) FetchYear(ctx context.Context, year int, countryCode string) ([]ProvidedHoliday, error) {
	url := fmt.Sprintf("%s/api/v3/PublicHolidays/%d/%s", p.baseURL, year, countryCode)
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, apperr.ExternalService(messageProviderUnavailable + err.Error())
	}
	request.Header.Set("Accept", "application/json")
	response, err := p.client.Do(request)
	if err != nil {
		return nil, apperr.ExternalService(messageProviderUnavailable + err.Error())
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return nil, apperr.ExternalService(fmt.Sprintf(messageProviderStatus, response.StatusCode))
	}

	// response.json(): a body that cannot be read (timeout included) or parsed is an invalid payload.
	body, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, apperr.ExternalService(messageProviderPayload)
	}
	var payload any
	if err := json.Unmarshal(body, &payload); err != nil {
		return nil, apperr.ExternalService(messageProviderPayload)
	}
	entries, ok := payload.([]any)
	if !ok {
		return nil, apperr.ExternalService(messageProviderPayload)
	}
	if len(entries) > maxProviderEntriesPerYear {
		entries = entries[:maxProviderEntriesPerYear]
	}
	result := []ProvidedHoliday{}
	for _, entry := range entries {
		result = append(result, expand(entry)...)
	}
	return result, nil
}

// text ports text(): a trimmed non-empty string cut to 160 characters, or "".
func text(value any) string {
	if value, ok := value.(string); ok {
		return sliceJS(trimJS(value), maxProviderNameLength)
	}
	return ""
}

func counties(value any) []string {
	list, ok := value.([]any)
	if !ok {
		return nil
	}
	result := []string{}
	for _, entry := range list {
		if code, ok := entry.(string); ok && subdivisionPattern.MatchString(code) {
			result = append(result, code)
		}
	}
	if len(result) > maxProviderEntriesPerYear {
		result = result[:maxProviderEntriesPerYear]
	}
	return result
}

// expand turns one Nager entry into the rows we persist: a national row when the holiday is
// country wide, otherwise one subdivision row per county it applies to. Malformed entries yield
// nothing. A non-object entry is skipped too (TS throws on a null entry and fails the year).
func expand(raw any) []ProvidedHoliday {
	entry, ok := raw.(map[string]any)
	if !ok {
		return nil
	}
	date, _ := entry["date"].(string)
	if !datePattern.MatchString(date) {
		return nil
	}
	externalKey := text(entry["name"])
	name := text(entry["localName"])
	if name == "" {
		name = externalKey
	}
	if externalKey == "" || name == "" {
		return nil
	}

	var subdivisions []string
	if global, _ := entry["global"].(bool); !global {
		subdivisions = counties(entry["counties"])
	}
	if len(subdivisions) == 0 {
		return []ProvidedHoliday{{Date: date, Name: name, ExternalKey: externalKey, Scope: domain.ScopeNational}}
	}
	result := make([]ProvidedHoliday, 0, len(subdivisions))
	for _, code := range subdivisions {
		result = append(result, ProvidedHoliday{
			Date: date, Name: name, ExternalKey: externalKey, SubdivisionCode: &code, Scope: domain.ScopeSubdivision,
		})
	}
	return result
}
