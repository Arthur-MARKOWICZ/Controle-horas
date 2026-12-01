package files_test

import (
	"context"
	"reflect"
	"testing"

	"controle-horas/backend-go/internal/clock"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/files"
	"controle-horas/backend-go/internal/history"
	"controle-horas/backend-go/internal/holidaycal"
	"controle-horas/backend-go/internal/testutil"
	"controle-horas/backend-go/internal/timeutil"
	"controle-horas/backend-go/internal/users"
	"controle-horas/backend-go/internal/worklogs"
)

// Integration (TEST_DATABASE_URL): import and export over the real repositories. No t.Parallel:
// the package database is shared.

type nopSessions struct{}

func (nopSessions) RevokeAllRefreshTokens(context.Context, string) error        { return nil }
func (nopSessions) RevokeAllBiometricCredentials(context.Context, string) error { return nil }
func (nopSessions) RevokeAllPasswordResetTokens(context.Context, string) error  { return nil }

func realService(t *testing.T) *files.Service {
	t.Helper()
	db := testutil.NewDB(t)
	userRepo := users.NewRepository(db)
	userService := users.NewService(userRepo, nopSessions{}, 10)
	logs := worklogs.NewRepository(db)
	workTime := worklogs.NewWorkTime(timeutil.SaoPaulo)
	historyService := history.NewService(logs, workTime, clock.Fixed(testutil.MustTime("2026-07-20T15:00:00Z")), holidaycal.NoHolidays)
	return files.NewService(userRepo, userService, logs, historyService, timeutil.SaoPaulo)
}

func TestFilesIntegration_ImportPersistsValidRowsAndReportsTheRest(t *testing.T) {
	service := realService(t)
	db := testutil.NewDB(t)
	ctx := context.Background()
	adminParams := testutil.ScheduledUser()
	adminParams.Email = "admin@example.com"
	admin := testutil.InsertUser(t, db, adminParams)
	childParams := testutil.ScheduledUser()
	childParams.Email, childParams.Role, childParams.CreatedByID = "child@example.com", domain.RoleUser, &admin.ID
	child := testutil.InsertUser(t, db, childParams)
	outsiderParams := testutil.ScheduledUser()
	outsiderParams.Email = "outsider@example.com"
	outsider := testutil.InsertUser(t, db, outsiderParams)
	testutil.InsertWorkLog(t, db, testutil.WorkLogParams{
		UserID: child.ID, EntryAt: testutil.MustTime("2026-07-13T11:00:00Z"), ExitAt: testutil.Ptr(testutil.MustTime("2026-07-13T20:00:00Z")),
	})

	result, err := service.ImportFile(ctx, admin, "records.csv", csvFile(csvHeader,
		"child@example.com,14/07/2026,08:00,17:00,EXIT",
		"Child@Example.com,13/07/2026,16:00,18:00,EXIT",
		"outsider@example.com,14/07/2026,08:00,17:00,EXIT",
		"missing@example.com,14/07/2026,08:00,17:00,EXIT",
		"child@example.com,14/07/2026,12:00,13:00,PAUSE",
		"child@example.com,15/07/2026,8:00,17:00,EXIT",
		"admin@example.com,14/07/2026,08:00,12:00,LUNCH",
	))
	if err != nil {
		t.Fatal(err)
	}
	want := files.ImportResult{ImportedCount: 2, ErrorCount: 5, Errors: []files.ImportError{
		{Row: 3, Message: "Overlapping work log already exists for this period"},
		{Row: 4, Message: "No permission to import records for email: outsider@example.com"},
		{Row: 5, Message: "User not found for email: missing@example.com"},
		{Row: 6, Message: "Overlapping work log already exists for this period"},
		{Row: 7, Message: "entry_at must follow format HH:mm (24-hour)"},
	}}
	if !reflect.DeepEqual(result, want) {
		t.Fatalf("result %+v", result)
	}

	count := func(userID string) int {
		var total int
		if err := db.QueryRow(ctx, `SELECT COUNT(*) FROM work_logs WHERE user_id = $1`, userID).Scan(&total); err != nil {
			t.Fatal(err)
		}
		return total
	}
	if count(child.ID) != 2 || count(outsider.ID) != 0 || count(admin.ID) != 1 {
		t.Fatalf("counts child=%d outsider=%d admin=%d", count(child.ID), count(outsider.ID), count(admin.ID))
	}
	var reason string
	if err := db.QueryRow(ctx, `SELECT close_reason FROM work_logs WHERE user_id = $1`, admin.ID).Scan(&reason); err != nil || reason != "LUNCH" {
		t.Fatalf("admin log %q %v", reason, err)
	}
	// Worked-day totals of the users that received rows are recalculated in the same transaction.
	if totals := testutil.FindUser(t, db, child.ID).WorkedDayTotals; totals.Total != 2 {
		t.Fatalf("child totals %+v", totals)
	}
}

func TestFilesIntegration_ImportIntoAUserOutsideTheAdminTreeIsRefused(t *testing.T) {
	service := realService(t)
	db := testutil.NewDB(t)
	rootA := testutil.InsertUser(t, db, testutil.ScheduledUser())
	otherParams := testutil.ScheduledUser()
	otherParams.Email = "other-root@example.com"
	testutil.InsertUser(t, db, otherParams)

	result, err := service.ImportFile(context.Background(), rootA, "records.csv",
		csvFile(csvHeader, "other-root@example.com,14/07/2026,08:00,17:00,EXIT"))
	if err != nil {
		t.Fatal(err)
	}
	want := files.ImportResult{ErrorCount: 1, Errors: []files.ImportError{{Row: 2, Message: "No permission to import records for email: other-root@example.com"}}}
	if !reflect.DeepEqual(result, want) {
		t.Fatalf("result %+v", result)
	}
}

func TestFilesIntegration_ExportUsesTheRealHistory(t *testing.T) {
	service := realService(t)
	db := testutil.NewDB(t)
	params := testutil.ScheduledUser()
	params.Name, params.Email = "Ana", "ana@example.com"
	user := testutil.InsertUser(t, db, params)
	testutil.InsertWorkLog(t, db, testutil.WorkLogParams{
		UserID: user.ID, EntryAt: testutil.MustTime("2026-07-13T11:00:00Z"), ExitAt: testutil.Ptr(testutil.MustTime("2026-07-13T21:30:00Z")),
	})
	ctx := context.Background()

	excel, err := service.ExportExcel(ctx, user, "2026-07-13", "2026-07-14")
	if err != nil {
		t.Fatal(err)
	}
	_, rows := sheetRows(t, excel)
	want := [][]string{
		{"13/07/2026", "13/07/2026, 08:00", "13/07/2026, 18:30", "10h 30m", "'+2h 30m", "Completo"},
		{"14/07/2026", "'-", "'-", "0h 00m", "'-8h 00m", "Completo"},
	}
	if !reflect.DeepEqual(rows[10:], want) || rows[5][1] != "10h 30m" || rows[6][1] != "'-5h 30m" {
		t.Fatalf("rows %q", rows)
	}
	pdf, err := service.ExportPDF(ctx, user, "2026-07-13", "2026-07-14")
	if err != nil {
		t.Fatal(err)
	}
	text := pdfText(t, pdf)
	if text[len(text)-2] != "13/07/2026 | 13/07/2026, 08:00 | 13/07/2026, 18:30 | 10h 30m | +2h 30m | Completo" {
		t.Fatalf("pdf %q", text)
	}
	if _, err := service.ExportPDF(ctx, user, "2026-07-14", "2026-07-13"); err == nil {
		t.Fatal("reversed period must fail")
	}
}
