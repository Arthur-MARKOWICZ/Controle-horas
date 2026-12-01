package testutil

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"controle-horas/backend-go/internal/domain"
)

func TestPackageDatabaseNameIsDerivedFromTheBaseAndPackage(t *testing.T) {
	name, err := PackageDatabaseName("postgresql://u:p@127.0.0.1:55432/controle_horas_test?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(name, "controle_horas_test_testutil_") || len(name) > 63 {
		t.Fatalf("name = %s", name)
	}
	long, _ := PackageDatabaseName("postgresql://h/" + strings.Repeat("x", 80))
	if len(long) != 63 {
		t.Fatalf("long name must be cut to 63 bytes, got %d", len(long))
	}
}

func TestDefaultPasswordHashMatchesDefaultPassword(t *testing.T) {
	if bcrypt.CompareHashAndPassword([]byte(DefaultPasswordHash()), []byte(DefaultPassword)) != nil {
		t.Fatal("hash does not match")
	}
}

func TestInsertScheduledUser(t *testing.T) {
	db := NewDB(t)
	user := InsertUser(t, db, ScheduledUser())
	if user.Role != domain.RoleAdmin || user.DailyWorkloadMinutes != 480 || !user.LunchEnabled || user.LunchDurationMinutes != 60 {
		t.Fatalf("unexpected user %+v", user)
	}
	if *user.StandardEntryTime != "08:00:00" || *user.StandardExitTime != "17:00:00" || *user.WorkStartDate != "2026-07-01" {
		t.Fatalf("DATE/TIME must come back as PostgreSQL text: %+v", user)
	}
	if !reflect.DeepEqual(user.WorkDays, ScheduledUser().WorkDays) || user.ManagerID != nil || user.ManagerName != nil {
		t.Fatalf("unexpected user %+v", user)
	}
	var versions int
	if err := db.QueryRow(context.Background(), "SELECT COUNT(*) FROM user_work_schedule_versions WHERE user_id=$1", user.ID).Scan(&versions); err != nil || versions != 1 {
		t.Fatalf("versions = %d, %v", versions, err)
	}
}

func TestInsertTeamMemberResolvesManagerName(t *testing.T) {
	db := NewDB(t)
	manager := InsertUser(t, db, ScheduledUser())
	params := UnscheduledUser()
	params.Name, params.Role, params.ManagerID, params.CreatedByID = "Member", domain.RoleUser, &manager.ID, &manager.ID
	member := InsertUser(t, db, params)
	if *member.ManagerName != manager.Name || *member.CreatedByID != manager.ID || member.StandardEntryTime != nil {
		t.Fatalf("unexpected member %+v", member)
	}
	if member.WorkDays == nil || len(member.WorkDays) != 0 {
		t.Fatalf("work days must be an empty, non-nil slice: %#v", member.WorkDays)
	}
}

func TestInsertWorkLogAndOneOpenSessionPerUser(t *testing.T) {
	db := NewDB(t)
	user := InsertUser(t, db, ScheduledUser())
	exit := MustTime("2026-07-14T15:00:00.123456Z")
	closed := InsertWorkLog(t, db, WorkLogParams{UserID: user.ID, EntryAt: MustTime("2026-07-14T11:00:00Z"), ExitAt: &exit})
	if *closed.CloseReason != domain.CloseExit || domain.ISO(*closed.ExitAt) != "2026-07-14T15:00:00.123Z" || closed.ExitAt.Nanosecond()%1_000_000 != 0 {
		t.Fatalf("unexpected log %+v", closed)
	}
	open := InsertWorkLog(t, db, WorkLogParams{UserID: user.ID, EntryAt: MustTime("2026-07-14T16:00:00Z")})
	if open.ExitAt != nil || open.CloseReason != nil {
		t.Fatalf("unexpected open log %+v", open)
	}
	_, err := db.Exec(context.Background(),
		"INSERT INTO work_logs (id, user_id, entry_at) VALUES (gen_random_uuid(), $1, NOW())", user.ID)
	if err == nil || !strings.Contains(err.Error(), "uk_work_logs_one_open_per_user") {
		t.Fatalf("expected the unique open-session index to reject a second open log, got %v", err)
	}
}

func TestNewDBStartsEmpty(t *testing.T) {
	db := NewDB(t)
	InsertUser(t, db, ScheduledUser())
	db = NewDB(t)
	var count int
	if err := db.QueryRow(context.Background(), "SELECT COUNT(*) FROM users").Scan(&count); err != nil || count != 0 {
		t.Fatalf("users = %d, %v", count, err)
	}
	var migrations int
	if err := db.QueryRow(context.Background(), "SELECT COUNT(*) FROM app_schema_migrations").Scan(&migrations); err != nil || migrations != 19 {
		t.Fatalf("migration history must survive a reset: %d, %v", migrations, err)
	}
}
