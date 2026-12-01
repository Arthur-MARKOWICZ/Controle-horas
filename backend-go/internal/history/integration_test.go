package history_test

import (
	"context"
	"testing"

	"controle-horas/backend-go/internal/clock"
	"controle-horas/backend-go/internal/domain"
	"controle-horas/backend-go/internal/history"
	"controle-horas/backend-go/internal/holidaycal"
	"controle-horas/backend-go/internal/testutil"
	"controle-horas/backend-go/internal/worklogs"
)

// Integration (TEST_DATABASE_URL): the history read path over the real repository, with the logs
// written by worklogs.Service. No t.Parallel: shared per-package database.

func TestHistoryIntegration_AugustRecordsAndPagination(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := context.Background()
	repo := worklogs.NewRepository(db)
	fake := clock.NewFake(testutil.MustTime("2026-08-27T15:00:00Z"))
	logs := worklogs.NewService(repo, workTime, fake, holidaycal.NoHolidays)
	params := testutil.ScheduledUser()
	params.WorkStartDate = testutil.Ptr("2026-08-18")
	params.DailyWorkloadMinutes = 530
	user := testutil.InsertUser(t, db, params)
	for _, pair := range [][2]string{
		{"2026-08-18T11:21:00Z", "2026-08-18T20:20:00Z"}, {"2026-08-19T11:23:00Z", "2026-08-19T20:19:00Z"},
		{"2026-08-20T11:22:00Z", "2026-08-20T20:19:00Z"}, {"2026-08-21T11:06:00Z", "2026-08-21T20:10:00Z"},
		{"2026-08-24T11:13:00Z", "2026-08-24T20:09:00Z"}, {"2026-08-25T11:19:00Z", "2026-08-25T20:19:00Z"},
		{"2026-08-26T11:23:00Z", "2026-08-26T20:19:00Z"},
	} {
		if _, err := logs.CreateAdministrative(ctx, user, testutil.MustTime(pair[0]), testutil.MustTime(pair[1])); err != nil {
			t.Fatal(err)
		}
	}
	user = testutil.FindUser(t, db, user.ID) // persisted totals
	service := history.NewService(repo, workTime, fake, holidaycal.NoHolidays)

	result, err := service.Get(ctx, user, "2026-08-18", "2026-08-26", 90, 0)
	if err != nil {
		t.Fatal(err)
	}
	if result.TotalBalanceMinutes != 58 || result.HourBankMinutes != 58 || len(result.Days) != 7 ||
		result.WorkedDayTotals != (domain.WorkedDayTotals{Total: 7, InSchedule: 7}) {
		t.Fatalf("got %+v", result)
	}
	paged, err := service.Get(ctx, user, "2026-08-18", "2026-08-26", 3, 6)
	if err != nil || len(paged.Days) != 1 || paged.Days[0].Date != "2026-08-26" ||
		paged.Pagination != (domain.Pagination{Limit: 3, Offset: 6, Total: 7}) || paged.TotalBalanceMinutes != 58 {
		t.Fatalf("got %+v %v", paged, err)
	}
	if day := result.Days[0]; *day.FirstEntryAt != "2026-08-18T11:21:00.000Z" || *day.LastExitAt != "2026-08-18T20:20:00.000Z" ||
		day.WorkedMinutes != 539 || day.BalanceMinutes != 9 || !day.IsComplete {
		t.Fatalf("first day %+v", day)
	}
}

func TestHistoryIntegration_RegisterAcrossMidnight(t *testing.T) {
	db := testutil.NewDB(t)
	ctx := context.Background()
	repo := worklogs.NewRepository(db)
	fake := clock.NewFake(testutil.MustTime("2026-07-15T01:00:00Z")) // 14th 22:00 local
	logs := worklogs.NewService(repo, workTime, fake, holidaycal.NoHolidays)
	params := testutil.ScheduledUser()
	params.WorkStartDate = testutil.Ptr("2026-07-14")
	user := testutil.InsertUser(t, db, params)
	if _, err := logs.Register(ctx, user, worklogs.ActionEntry); err != nil {
		t.Fatal(err)
	}
	fake.Set(testutil.MustTime("2026-07-15T05:00:00Z"))
	if _, err := logs.Register(ctx, user, worklogs.ActionExit); err != nil {
		t.Fatal(err)
	}
	result, err := history.NewService(repo, workTime, fake, holidaycal.NoHolidays).Get(ctx, user, "2026-07-14", "2026-07-15", 90, 0)
	if err != nil || len(result.Days) != 2 || result.Days[0].WorkedMinutes != 120 || result.Days[1].WorkedMinutes != 120 ||
		result.TotalWorkedMinutes != 240 || result.HourBankMinutes != -720 {
		t.Fatalf("got %+v %v", result, err)
	}
	outside, err := history.NewService(repo, workTime, fake, holidaycal.NoHolidays).OutsideScheduleDays(ctx, user, 10, 0)
	if err != nil || len(outside.Days) != 0 || outside.Pagination.Total != 0 {
		t.Fatalf("got %+v %v", outside, err)
	}
}
