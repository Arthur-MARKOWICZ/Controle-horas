package holidays

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"time"

	"controle-horas/backend-go/internal/apperr"
	"controle-horas/backend-go/internal/clock"
)

// FailureCooldown is how long a failed year is left alone before read paths try it again.
const FailureCooldown = 60 * time.Second

// SyncStore is what SyncService needs from the repository.
type SyncStore interface {
	FindHolidayYearSyncs(ctx context.Context, countryCode string, years []int) ([]YearSync, error)
	ReplaceSyncedHolidayYear(ctx context.Context, countryCode string, year int, provided []ProvidedHoliday, force bool) (YearSync, error)
	RecordHolidaySyncFailure(ctx context.Context, countryCode string, year int, message string) error
}

// SyncService ports HolidaySyncService (holiday-sync-service.ts): keeps the local holiday
// catalogue filled, one year at a time.
//
// A year is fetched from the provider only once: holiday_year_syncs records the outcome and a
// successful row stops any further request. Failures are retried, but not before a cooldown
// (kept in memory, per process), so a burst of reads cannot hammer the provider while it is down.
// Safe for concurrent use.
type SyncService struct {
	store    SyncStore
	provider Provider
	clock    clock.Clock
	logger   *slog.Logger

	mutex    sync.Mutex
	cooldown map[string]time.Time
}

// NewSyncService wires the service; logger may be nil (failures of read paths are then silent).
func NewSyncService(store SyncStore, provider Provider, clk clock.Clock, logger *slog.Logger) *SyncService {
	return &SyncService{store: store, provider: provider, clock: clk, logger: logger, cooldown: map[string]time.Time{}}
}

// EnsureYears is the best-effort synchronisation used by read paths. Provider and write failures
// are logged and swallowed: a missing year simply yields an empty calendar, which is how the
// system behaved before holidays existed. Failing to read the sync state itself is returned.
func (s *SyncService) EnsureYears(ctx context.Context, years []int, countryCode string) error {
	pending, err := s.pendingYears(ctx, years, countryCode)
	if err != nil {
		return err
	}
	for _, year := range pending {
		if _, err := s.syncYear(ctx, year, countryCode, false); err != nil && s.logger != nil {
			s.logger.WarnContext(ctx, "Holiday synchronisation failed", "err", err, "year", year, "countryCode", countryCode)
		}
	}
	return nil
}

// Resync is the administrative resync. Unlike EnsureYears it always reaches the provider and
// reports failures (as 502) to the caller.
func (s *SyncService) Resync(ctx context.Context, year int, countryCode string) (YearSync, error) {
	return s.syncYear(ctx, year, countryCode, true)
}

func (s *SyncService) pendingYears(ctx context.Context, years []int, countryCode string) ([]int, error) {
	unique := uniqueSorted(years)
	if len(unique) == 0 {
		return []int{}, nil
	}
	syncs, err := s.store.FindHolidayYearSyncs(ctx, countryCode, unique)
	if err != nil {
		return nil, err
	}
	succeeded := map[int]bool{}
	for _, sync := range syncs {
		if sync.Status == SyncSuccess {
			succeeded[sync.Year] = true
		}
	}
	pending := []int{}
	for _, year := range unique {
		if !succeeded[year] && !s.inCooldown(year, countryCode) {
			pending = append(pending, year)
		}
	}
	return pending, nil
}

func (s *SyncService) inCooldown(year int, countryCode string) bool {
	s.mutex.Lock()
	defer s.mutex.Unlock()
	until, ok := s.cooldown[cooldownKey(year, countryCode)]
	return ok && until.After(s.clock.Now())
}

func (s *SyncService) syncYear(ctx context.Context, year int, countryCode string, force bool) (YearSync, error) {
	key := cooldownKey(year, countryCode)
	result, err := s.fetchAndStore(ctx, year, countryCode, force)
	if err == nil {
		s.mutex.Lock()
		delete(s.cooldown, key)
		s.mutex.Unlock()
		return result, nil
	}

	s.mutex.Lock()
	s.cooldown[key] = s.clock.Now().Add(FailureCooldown)
	s.mutex.Unlock()
	message := err.Error()
	// Best effort, like `.catch(() => undefined)`: the original failure is what matters.
	_ = s.store.RecordHolidaySyncFailure(ctx, countryCode, year, message)
	var appError *apperr.Error
	if errors.As(err, &appError) && appError.Code == apperr.CodeExternalServiceFail {
		return YearSync{}, appError
	}
	return YearSync{}, apperr.ExternalService(message)
}

func (s *SyncService) fetchAndStore(ctx context.Context, year int, countryCode string, force bool) (YearSync, error) {
	provided, err := s.provider.FetchYear(ctx, year, countryCode)
	if err != nil {
		return YearSync{}, err
	}
	return s.store.ReplaceSyncedHolidayYear(ctx, countryCode, year, provided, force)
}

func cooldownKey(year int, countryCode string) string { return fmt.Sprintf("%s-%d", countryCode, year) }

func uniqueSorted(years []int) []int {
	seen := map[int]bool{}
	result := make([]int, 0, len(years))
	for _, year := range years {
		if !seen[year] {
			seen[year] = true
			result = append(result, year)
		}
	}
	sort.Ints(result)
	return result
}
