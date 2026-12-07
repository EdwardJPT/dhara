package repository

import (
	"database/sql"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"tasksmanagement/internal/database"
	errs "tasksmanagement/internal/errors"
	"tasksmanagement/internal/models"
)

func habitTimestampTestRepository(t *testing.T, frequency int) (*HabitRepository, *sql.DB) {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:?_foreign_keys=on")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if err := database.RunMigrations(db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`
		INSERT INTO users (user_id, username, email, password)
		VALUES (1, 'first', 'first@example.com', 'test'), (2, 'second', 'second@example.com', 'test');
		INSERT INTO habits_group (habits_group_id, user_id, habits_group_title)
		VALUES (1, 1, 'First group'), (2, 2, 'Second group');
		INSERT INTO habits (habit_id, habits_group_id, user_id, habit_title, habit_icon)
		VALUES (11, 1, 1, 'First habit', 'test'), (21, 2, 2, 'Second habit', 'test');
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE habits SET frequency = ? WHERE habit_id = 11`, frequency); err != nil {
		t.Fatal(err)
	}
	return NewHabitRepository(db), db
}

func TestHabitRepositoryCompletionTimestamps(t *testing.T) {
	for _, test := range []struct {
		name      string
		frequency int
	}{
		{name: "daily", frequency: 1},
		{name: "three credited days", frequency: 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo, db := habitTimestampTestRepository(t, test.frequency)
			frequency, latest, err := repo.GetHabitFrequency(1, 11, 1)
			if err != nil || frequency != test.frequency || latest != "" {
				t.Fatalf("before check-in: frequency=%d, latest=%q, error=%v", frequency, latest, err)
			}

			// Keep the fixture within the retrieval window, with non-midnight times.
			var first, second, third string
			if err := db.QueryRow(`SELECT
				date('now', '-3 days') || ' 14:30:45',
				date('now', '-2 days') || ' 14:30:45',
				date('now', '-1 day') || ' 14:30:45'
			`).Scan(&first, &second, &third); err != nil {
				t.Fatal(err)
			}
			timestamps := []string{first, second, third}[3-test.frequency:]
			ids, returned, err := repo.HabitCheckIn(1, models.HabitCheckInRequest{HabitID: 11, HabitsGroupID: 1, UTCOffsetMinutes: new(int)}, timestamps, time.Now().UTC())
			if err != nil {
				t.Fatal(err)
			}
			if len(ids) != test.frequency || !reflect.DeepEqual(returned, timestamps) {
				t.Fatalf("check-in returned ids=%v, timestamps=%v; want %d rows with %v", ids, returned, test.frequency, timestamps)
			}
			for i, id := range ids {
				var stored, createdAt string
				if err := db.QueryRow(`SELECT done_date, created_at FROM habits_done_date WHERE habit_date_id = ?`, id).Scan(&stored, &createdAt); err != nil {
					t.Fatal(err)
				}
				if id <= 0 || stored != timestamps[i] || stored == createdAt {
					t.Fatalf("stored completion: id=%d, done_date=%q, created_at=%q; want done_date=%q", id, stored, createdAt, timestamps[i])
				}
			}
			var count, total, streak int
			if err := db.QueryRow(`SELECT COUNT(*) FROM habits_done_date WHERE habit_id = 11`).Scan(&count); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRow(`SELECT total_completions, current_streak FROM habits WHERE habit_id = 11`).Scan(&total, &streak); err != nil {
				t.Fatal(err)
			}
			if count != test.frequency || total != test.frequency || streak != test.frequency {
				t.Fatalf("credited rows=%d, total=%d, streak=%d; want each to be %d", count, total, streak, test.frequency)
			}

			// Another user's later completion must not leak into these retrievals.
			if _, _, err := repo.HabitCheckIn(2, models.HabitCheckInRequest{HabitID: 21, HabitsGroupID: 2, UTCOffsetMinutes: new(int)}, []string{"2099-12-31 23:59:59"}, time.Now().UTC()); err != nil {
				t.Fatal(err)
			}
			frequency, latest, err = repo.GetHabitFrequency(1, 11, 1)
			if err != nil || frequency != test.frequency || latest != third {
				t.Fatalf("after check-in: frequency=%d, latest=%q, error=%v; want latest=%q", frequency, latest, err, third)
			}
			habits, err := repo.GetUserHabitsDoneDate(1)
			if err != nil {
				t.Fatal(err)
			}
			if len(habits) != 1 || habits[0].Habit.HabitID != 11 || len(habits[0].DoneDates) != test.frequency {
				t.Fatalf("unexpected habit completion history: %+v", habits)
			}
			byTimestamp, err := repo.GetUserHabitsByDoneDate(1)
			if err != nil {
				t.Fatal(err)
			}
			if len(byTimestamp) != test.frequency {
				t.Fatalf("calendar retrieval has %d timestamps, want %d", len(byTimestamp), test.frequency)
			}
			for i, timestamp := range timestamps {
				completion, found := habits[0].DoneDates[timestamp]
				if !found || completion.DoneDate != timestamp || completion.HabitDateID != ids[i] || completion.CreatedAt == "" {
					t.Fatalf("habit history lost timestamp %q: %+v", timestamp, completion)
				}
				entries := byTimestamp[timestamp]
				if len(entries) != 1 || entries[0].HabitID != 11 || entries[0].DoneDate != timestamp {
					t.Fatalf("calendar retrieval lost timestamp %q: %+v", timestamp, entries)
				}
			}
		})
	}
}

func TestHabitRepositoryLatestCompletionIncludesTime(t *testing.T) {
	repo, _ := habitTimestampTestRepository(t, 1)
	timestamps := []string{"2026-10-21 14:30:45", "2026-10-21 09:15:00"}
	if _, _, err := repo.HabitCheckIn(1, models.HabitCheckInRequest{HabitID: 11, HabitsGroupID: 1, UTCOffsetMinutes: new(int)}, timestamps, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	_, latest, err := repo.GetHabitFrequency(1, 11, 1)
	if err != nil || latest != timestamps[0] {
		t.Fatalf("latest=%q, error=%v; want %q", latest, err, timestamps[0])
	}
}

func TestHabitReportRangeBoundaries(t *testing.T) {
	for _, offset := range []string{"+00:00", "+07:00", "-05:00", "-03:30"} {
		t.Run(offset, func(t *testing.T) {
			offsetTime, err := time.Parse("-07:00", offset)
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now().In(offsetTime.Location())
			today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
			week := today.AddDate(0, 0, -int(today.Weekday()))
			month := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
			quarter := time.Date(today.Year(), time.Month((int(today.Month())-1)/3*3+1), 1, 0, 0, 0, 0, today.Location())
			semester := time.Date(today.Year(), time.Month((int(today.Month())-1)/6*6+1), 1, 0, 0, 0, 0, today.Location())
			year := time.Date(today.Year(), time.January, 1, 0, 0, 0, 0, today.Location())
			ranges := []struct {
				name       string
				start, end time.Time
			}{
				{"Week", week, week.AddDate(0, 0, 7)},
				{"Month", month, month.AddDate(0, 1, 0)},
				{"Quarter", quarter, quarter.AddDate(0, 3, 0)},
				{"Semester", semester, semester.AddDate(0, 6, 0)},
				{"Year", year, year.AddDate(1, 0, 0)},
				{"Last7", today.AddDate(0, 0, -6), today.AddDate(0, 0, 1)},
				{"Last30", today.AddDate(0, 0, -29), today.AddDate(0, 0, 1)},
				{"Last90", today.AddDate(0, 0, -89), today.AddDate(0, 0, 1)},
				{"Last180", today.AddDate(0, 0, -179), today.AddDate(0, 0, 1)},
			}
			for i, period := range ranges {
				t.Run(period.name, func(t *testing.T) {
					repo, db := habitTimestampTestRepository(t, 1)
					if _, err := db.Exec(`UPDATE habits SET created_at = ? WHERE habit_id = 11`, period.start.UTC().Format(time.DateTime)); err != nil {
						t.Fatal(err)
					}
					// Exercise both storage formats at inclusive/exclusive boundaries.
					// The final second counts only when it is not a future credit.
					credits := []string{
						period.start.Add(-time.Second).UTC().Format(time.DateTime),
						period.start.Format(time.DateOnly),
						period.end.Add(-time.Second).UTC().Format(time.DateTime),
						period.end.UTC().Format(time.DateTime),
						period.end.Format(time.DateOnly),
					}
					for _, credit := range credits {
						if _, err := db.Exec(`INSERT INTO habits_done_date (habit_id, habits_group_id, user_id, done_date)
							VALUES (11, 1, 1, ?)`, credit); err != nil {
							t.Fatal(err)
						}
					}
					stats, err := repo.GetAllHabitsStatsByUserID(1, offset)
					if err != nil || len(stats) != 1 {
						t.Fatalf("habit stats=%+v, error=%v", stats, err)
					}
					groups, err := repo.GetGroupStatsWithHabitsByUserID(1, offset)
					if err != nil || len(groups) != 1 || len(groups[0].Habits) != 1 {
						t.Fatalf("group stats=%+v, error=%v", groups, err)
					}
					h, g := stats[0], groups[0].Habits[0]
					habitCounts := []int{h.ThisWeek, h.ThisMonth, h.ThreeMonths, h.SixMonths, h.ThisYear, h.Last7Days, h.Last30Days, h.Last90Days, h.Last180Days}
					groupCounts := []int{g.ThisWeek, g.ThisMonth, g.CurrentQuarter, g.CurrentSemester, g.ThisYear, g.Last7Days, g.Last30Days, g.Last90Days, g.Last180Days}
					want := 1
					if !period.end.After(today.AddDate(0, 0, 1)) {
						want = 2
					}
					if habitCounts[i] != want || groupCounts[i] != want {
						t.Fatalf("habit count=%d, group count=%d; want %d for credits %v", habitCounts[i], groupCounts[i], want, credits)
					}
					if h.AllTime != len(credits) || g.AllTime != len(credits) {
						t.Fatalf("all-time counts changed: habit=%d, group=%d", h.AllTime, g.AllTime)
					}
				})
			}
		})
	}
}

func TestHabitDailyStatsUseCreditedLocalDates(t *testing.T) {
	for _, offset := range []string{"+00:00", "+07:00", "-05:00"} {
		t.Run(offset, func(t *testing.T) {
			repo, db := habitTimestampTestRepository(t, 3)
			offsetTime, err := time.Parse("-07:00", offset)
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now().In(offsetTime.Location())
			today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
			yesterday := today.AddDate(0, 0, -1)
			if _, err := db.Exec(`UPDATE habits SET created_at = ? WHERE habit_id = 11;
				INSERT INTO habits (habit_id, habits_group_id, user_id, habit_title, habit_icon, created_at)
				VALUES (12, 1, 1, 'New today', 'test', ?)`,
				yesterday.UTC().Format(time.DateTime), today.UTC().Format(time.DateTime)); err != nil {
				t.Fatal(err)
			}
			for _, credit := range []string{
				yesterday.Format(time.DateOnly),
				today.Add(time.Hour).UTC().Format(time.DateTime),
				today.Add(22 * time.Hour).UTC().Format(time.DateTime),
				today.AddDate(0, 0, 1).UTC().Format(time.DateTime),
			} {
				if _, err := db.Exec(`INSERT INTO habits_done_date (habit_id, habits_group_id, user_id, done_date)
					VALUES (11, 1, 1, ?)`, credit); err != nil {
					t.Fatal(err)
				}
			}
			stats, err := repo.GetAllTimeDailyStats(1, offset)
			if err != nil || len(stats) != 2 {
				t.Fatalf("daily stats=%+v, error=%v; want yesterday and today only", stats, err)
			}
			for i, stat := range stats {
				wantDate := yesterday.AddDate(0, 0, i).Format(time.DateOnly)
				if stat.Date.Format(time.DateOnly) != wantDate || stat.TotalEligible != i+1 || stat.TotalCompleted != 1 {
					t.Fatalf("daily stat=%+v; want date=%s, eligible=%d, completed=1", stat, wantDate, i+1)
				}
			}
			empty, err := repo.GetAllTimeDailyStats(99, offset)
			if err != nil || len(empty) != 1 || empty[0].TotalEligible != 0 || empty[0].TotalCompleted != 0 {
				t.Fatalf("empty daily stats=%+v, error=%v", empty, err)
			}
		})
	}
}

func TestHabitsDoneTodayUsesLocalCreditedDates(t *testing.T) {
	for _, offset := range []string{"+00:00", "+07:00", "-05:00", "-03:30"} {
		t.Run(offset, func(t *testing.T) {
			repo, db := habitTimestampTestRepository(t, 3)
			offsetTime, err := time.Parse("-07:00", offset)
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now().In(offsetTime.Location())
			today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
			if _, err := db.Exec(`UPDATE habits SET created_at = ? WHERE habit_id = 11;
				INSERT INTO habits (habit_id, habits_group_id, user_id, habit_title, habit_icon)
				VALUES (12, 1, 1, 'Yesterday', 'test'), (13, 1, 1, 'Tomorrow', 'test'),
				       (14, 1, 1, 'Legacy today', 'test'), (15, 1, 1, 'Legacy yesterday', 'test')`,
				today.Add(time.Hour).UTC().Format(time.DateTime)); err != nil {
				t.Fatal(err)
			}
			for _, credit := range []struct {
				habitID int
				date    string
			}{
				// Two stored credits on one local date must still return one habit.
				{11, today.Add(time.Hour).UTC().Format(time.DateTime)},
				{11, today.Add(22 * time.Hour).UTC().Format(time.DateTime)},
				{12, today.Add(-time.Second).UTC().Format(time.DateTime)},
				{13, today.AddDate(0, 0, 1).UTC().Format(time.DateTime)},
				{14, today.Format(time.DateOnly)},
				{15, today.AddDate(0, 0, -1).Format(time.DateOnly)},
			} {
				if _, err := db.Exec(`INSERT INTO habits_done_date (habit_id, habits_group_id, user_id, done_date)
					VALUES (?, 1, 1, ?)`, credit.habitID, credit.date); err != nil {
					t.Fatal(err)
				}
			}
			habits, err := repo.GetHabitsDoneToday(1, offset)
			if err != nil {
				t.Fatal(err)
			}
			ids := make(map[int]bool)
			for _, habit := range habits {
				ids[habit.HabitID] = true
				if habit.HabitID == 11 && habit.HabitCreatedDate != today.Format(time.DateOnly) {
					t.Fatalf("creation date=%s; want local date %s", habit.HabitCreatedDate, today.Format(time.DateOnly))
				}
			}
			if len(habits) != 2 || !ids[11] || !ids[14] {
				t.Fatalf("today's habits=%+v; want habits 11 and 14 exactly once", habits)
			}
		})
	}
}

func TestMonthlyConsistencyUsesLocalCalendar(t *testing.T) {
	for _, offset := range []string{"+00:00", "+07:00", "-05:00", "-03:30"} {
		t.Run(offset, func(t *testing.T) {
			repo, db := habitTimestampTestRepository(t, 1)
			offsetTime, err := time.Parse("-07:00", offset)
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now().In(offsetTime.Location())
			monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
			previousMonth := monthStart.AddDate(0, -1, 0)
			// Both habits were created on the first local day of the previous month.
			// Early/late times exercise UTC month/day changes in both offset directions.
			if _, err := db.Exec(`UPDATE habits SET created_at = ? WHERE habit_id = 11;
				INSERT INTO habits (habit_id, habits_group_id, user_id, habit_title, habit_icon, created_at)
				VALUES (12, 1, 1, 'Second habit', 'test', ?)`,
				previousMonth.Add(time.Hour).UTC().Format(time.DateTime),
				previousMonth.Add(23*time.Hour).UTC().Format(time.DateTime)); err != nil {
				t.Fatal(err)
			}
			for _, credit := range []string{
				previousMonth.Format(time.DateOnly),
				monthStart.Add(-time.Second).UTC().Format(time.DateTime),
				monthStart.Format(time.DateOnly),
				monthStart.UTC().Format(time.DateTime),
				monthStart.AddDate(0, 1, 0).UTC().Format(time.DateTime),
			} {
				if _, err := db.Exec(`INSERT INTO habits_done_date (habit_id, habits_group_id, user_id, done_date)
					VALUES (11, 1, 1, ?)`, credit); err != nil {
					t.Fatal(err)
				}
			}
			stats, err := repo.GetLast6MonthsConsistency(1, offset)
			if err != nil || len(stats) != 2 {
				t.Fatalf("monthly stats=%+v, error=%v; want current and previous month", stats, err)
			}
			for i, want := range []struct {
				month     string
				days      int
				completed int
			}{
				{monthStart.Format("2006-01"), 2 * now.Day(), 1},
				{previousMonth.Format("2006-01"), 2 * monthStart.AddDate(0, 0, -1).Day(), 2},
			} {
				if got := stats[i]; got.Month != want.month || got.TotalValidDays != want.days || got.TotalDoneDays != want.completed {
					t.Fatalf("monthly stat=%+v; want month=%s, eligible=%d, credited days=%d", got, want.month, want.days, want.completed)
				}
			}
			// Distinct timestamps mapping to the same local date count once.
			empty, err := repo.GetLast6MonthsConsistency(99, offset)
			if err != nil || len(empty) != 0 {
				t.Fatalf("empty monthly stats=%+v, error=%v", empty, err)
			}
		})
	}
}

func TestHabitReportsCountEligibleCreditedDays(t *testing.T) {
	for _, offset := range []string{"+07:00", "-05:00"} {
		t.Run(offset, func(t *testing.T) {
			repo, db := habitTimestampTestRepository(t, 3)
			zone, _ := time.Parse("-07:00", offset)
			now := time.Now().In(zone.Location())
			today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
			if _, err := db.Exec(`UPDATE habits SET created_at = ? WHERE habit_id = 11;
				INSERT INTO habits_group (habits_group_id, user_id, habits_group_title) VALUES (3, 1, 'Empty')`, today.UTC().Format(time.DateTime)); err != nil {
				t.Fatal(err)
			}
			// Synthetic storage fixtures: backfill, duplicate local date, and forward credit.
			for _, credit := range []string{today.AddDate(0, 0, -1).Format(time.DateOnly), today.Format(time.DateOnly), today.Add(time.Hour).UTC().Format(time.DateTime), today.AddDate(0, 0, 1).Format(time.DateOnly)} {
				if _, err := db.Exec(`INSERT INTO habits_done_date (habit_id, habits_group_id, user_id, done_date) VALUES (11, 1, 1, ?)`, credit); err != nil {
					t.Fatal(err)
				}
			}
			stats, err := repo.GetAllHabitsStatsByUserID(1, offset)
			if err != nil || len(stats) != 1 {
				t.Fatalf("stats=%+v, error=%v", stats, err)
			}
			h := stats[0]
			if got := []int{h.ThisWeek, h.ThisMonth, h.ThreeMonths, h.SixMonths, h.ThisYear, h.Last7Days, h.Last30Days, h.Last90Days, h.Last180Days}; !reflect.DeepEqual(got, []int{1, 1, 1, 1, 1, 1, 1, 1, 1}) || h.AllTime != 4 {
				t.Fatalf("eligible counts or raw total incorrect: %+v", h)
			}
			groups, err := repo.GetGroupStatsWithHabitsByUserID(1, offset)
			if err != nil || len(groups) != 2 || len(groups[1].Habits) != 0 {
				t.Fatalf("groups=%+v, error=%v", groups, err)
			}
			g := groups[0].Habits[0]
			if got := []int{g.ThisWeek, g.ThisMonth, g.CurrentQuarter, g.CurrentSemester, g.ThisYear, g.Last7Days, g.Last30Days, g.Last90Days, g.Last180Days}; !reflect.DeepEqual(got, []int{1, 1, 1, 1, 1, 1, 1, 1, 1}) || g.AllTime != 4 {
				t.Fatalf("group counts: %+v", g)
			}
			monthly, err := repo.GetLast6MonthsConsistency(1, offset)
			if err != nil || len(monthly) != 1 || monthly[0].TotalDoneDays != 1 || monthly[0].TotalValidDays != 1 || monthly[0].ConsistencyPercentage != 100 {
				t.Fatalf("monthly=%+v, error=%v", monthly, err)
			}
		})
	}
}

func TestHabitTrackerHistoricalBestStreak(t *testing.T) {
	for _, offset := range []string{"+07:00", "-05:00"} {
		t.Run(offset, func(t *testing.T) {
			repo, db := habitTimestampTestRepository(t, 3)
			zone, _ := time.Parse("-07:00", offset)
			now := time.Now().In(zone.Location())
			today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
			if _, err := db.Exec(`UPDATE habits SET created_at = ? WHERE habit_id = 11`, today.AddDate(0, 0, -7).UTC().Format(time.DateTime)); err != nil {
				t.Fatal(err)
			}
			// Earlier best run = 3. Current run = 1. Ineligible runs must not win.
			for _, daysAgo := range []int{-12, -11, -10, -9, -8, -7, -6, -5, 0, 1, 2, 3, 4} {
				if _, err := db.Exec(`INSERT INTO habits_done_date (habit_id, habits_group_id, user_id, done_date) VALUES (11, 1, 1, ?)`, today.AddDate(0, 0, daysAgo).Format(time.DateOnly)); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := db.Exec(`INSERT INTO habits_done_date (habit_id, habits_group_id, user_id, done_date) VALUES (11, 1, 1, ?);
				UPDATE habits SET current_streak = 1 WHERE habit_id = 11`, today.AddDate(0, 0, -6).Add(time.Hour).UTC().Format(time.DateTime)); err != nil {
				t.Fatal(err)
			}
			for _, frequency := range []int{3, 1} {
				if _, err := db.Exec(`UPDATE habits SET frequency = ? WHERE habit_id = 11`, frequency); err != nil {
					t.Fatal(err)
				}
				habits, err := repo.GetHabitsDoneToday(1, offset)
				if err != nil || len(habits) != 1 || habits[0].BestStreak != 3 || habits[0].CurrentStreak != 1 {
					t.Fatalf("tracker=%+v, error=%v", habits, err)
				}
			}
		})
	}
}

func TestProductivityLoggingPeriodBoundaries(t *testing.T) {
	for _, offset := range []string{"+00:00", "+07:00", "-05:00"} {
		t.Run(offset, func(t *testing.T) {
			zone, _ := time.Parse("-07:00", offset)
			now := time.Now().In(zone.Location())
			today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
			month := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, today.Location())
			week := today.AddDate(0, 0, -int(today.Weekday()))
			quarter := time.Date(today.Year(), time.Month((int(today.Month())-1)/3*3+1), 1, 0, 0, 0, 0, today.Location())
			semester := time.Date(today.Year(), time.Month((int(today.Month())-1)/6*6+1), 1, 0, 0, 0, 0, today.Location())
			year := time.Date(today.Year(), 1, 1, 0, 0, 0, 0, today.Location())
			periods := []struct{ start, end time.Time }{
				{week, week.AddDate(0, 0, 7)},
				{month, month.AddDate(0, 1, 0)},
				{quarter, quarter.AddDate(0, 3, 0)},
				{semester, semester.AddDate(0, 6, 0)},
				{today.AddDate(0, 0, -6), today.AddDate(0, 0, 1)},
				{today.AddDate(0, 0, -29), today.AddDate(0, 0, 1)},
				{today.AddDate(0, 0, -89), today.AddDate(0, 0, 1)},
				{today.AddDate(0, 0, -179), today.AddDate(0, 0, 1)},
				{year, year.AddDate(1, 0, 0)},
			}
			inverse := "-" + offset[1:]
			if offset[0] == '-' {
				inverse = "+" + offset[1:]
			}
			for i, p := range periods {
				repo, db := habitTimestampTestRepository(t, 1)
				for _, logged := range []time.Time{p.start.Add(-time.Second), p.start, p.end.Add(-time.Second), p.end} {
					if _, err := db.Exec(`INSERT INTO habits_done_date (habit_id, habits_group_id, user_id, done_date, created_at) VALUES (11,1,1,'2099-01-01',?)`, logged.UTC().Format(time.DateTime)); err != nil {
						t.Fatal(err)
					}
				}
				hours, days, err := repo.GetAllProductivityDistributions(1, offset, inverse)
				if err != nil {
					t.Fatal(err)
				}
				for _, distribution := range [][]models.DistributionStats{hours, days} {
					count, all := 0, 0
					for _, s := range distribution {
						counts := []int{s.ThisWeek, s.ThisMonth, s.ThreeMonths, s.SixMonths, s.SevenDays, s.ThirtyDays, s.NinetyDays, s.HundredEightyDays, s.ThisYear}
						count += counts[i]
						all += s.AllTime
					}
					if count != 2 || all != 4 {
						t.Fatalf("period %d count=%d all=%d; want 2 and 4", i, count, all)
					}
				}
			}
		})
	}
}

func TestHabitCheckInLocalDayGuard(t *testing.T) {
	for _, test := range []struct {
		name, now, credit, logged string
		offset                    int
		blocked                   bool
	}{
		{"Jakarta next local day, same UTC date", "2026-11-23T20:19:40Z", "2026-11-23 07:39:34", "2026-11-23 07:39:34", 420, false},
		{"west of UTC next local day", "2026-11-24T05:01:00Z", "2026-11-24 04:59:00", "2026-11-24 04:59:00", -300, false},
		{"today already credited", "2026-11-23T20:19:40Z", "2026-11-23 18:00:00", "2026-11-22 12:00:00", 420, true},
		{"today already logged with future credit", "2026-11-23T20:19:40Z", "2026-12-05 20:25:51", "2026-11-23 20:19:00", 420, true},
		{"legacy date stays literal", "2026-11-24T05:01:00Z", "2026-11-24", "2026-11-22 12:00:00", -300, true},
		{"old logging day allows future credits", "2026-11-23T20:19:40Z", "2026-12-05 20:25:51", "2026-11-22 12:00:00", 420, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			repo, db := habitTimestampTestRepository(t, 3)
			now, err := time.Parse(time.RFC3339, test.now)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO habits_done_date (habit_id, habits_group_id, user_id, done_date, created_at) VALUES (11, 1, 1, ?, ?)`, test.credit, test.logged); err != nil {
				t.Fatal(err)
			}
			req := models.HabitCheckInRequest{HabitID: 11, HabitsGroupID: 1, UTCOffsetMinutes: &test.offset}
			// A whole frequency batch must pass the guard together, even when
			// the first inserted row credits today and would block a later row.
			dates := []string{now.UTC().Format(time.DateTime), now.AddDate(0, 0, 1).UTC().Format(time.DateTime), now.AddDate(0, 0, 2).UTC().Format(time.DateTime)}
			ids, returned, err := repo.HabitCheckIn(1, req, dates, now)
			if test.blocked {
				if !errors.Is(err, errs.ErrHabitAlreadyCheckedIn) || len(ids) != 0 {
					t.Fatalf("blocked check-in: ids=%v, error=%v", ids, err)
				}
			} else {
				if err != nil || len(ids) != 3 || !reflect.DeepEqual(returned, dates) {
					t.Fatalf("allowed batch: ids=%v, dates=%v, error=%v", ids, returned, err)
				}
				var logged string
				if err := db.QueryRow(`SELECT created_at FROM habits_done_date WHERE habit_date_id = ?`, ids[0]).Scan(&logged); err != nil || logged != now.UTC().Format(time.DateTime) {
					t.Fatalf("logging time=%q, error=%v", logged, err)
				}
				if _, _, err := repo.HabitCheckIn(1, req, dates, now); !errors.Is(err, errs.ErrHabitAlreadyCheckedIn) {
					t.Fatalf("repeat check-in error=%v", err)
				}
			}
			want := 4
			if test.blocked {
				want = 1
			}
			var count, total int
			if err := db.QueryRow(`SELECT COUNT(*) FROM habits_done_date WHERE habit_id = 11`).Scan(&count); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRow(`SELECT total_completions FROM habits WHERE habit_id = 11`).Scan(&total); err != nil {
				t.Fatal(err)
			}
			if count != want || total != want {
				t.Fatalf("rows=%d, total=%d; want %d", count, total, want)
			}
		})
	}
}

func TestHabitCheckInConcurrentRequestsInsertOneBatch(t *testing.T) {
	repo, db := habitTimestampTestRepository(t, 3)
	offset := 420
	req := models.HabitCheckInRequest{HabitID: 11, HabitsGroupID: 1, UTCOffsetMinutes: &offset}
	now := time.Date(2026, 11, 23, 20, 19, 40, 0, time.UTC)
	dates := []string{"2026-11-23 20:19:40", "2026-11-24 20:19:40", "2026-11-25 20:19:40"}
	var wg sync.WaitGroup
	results := make(chan error, 8)
	start := make(chan struct{})
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_, _, err := repo.HabitCheckIn(1, req, dates, now)
			results <- err
		}()
	}
	close(start)
	wg.Wait()
	close(results)
	successes := 0
	for err := range results {
		if err == nil {
			successes++
		} else if !errors.Is(err, errs.ErrHabitAlreadyCheckedIn) {
			t.Fatal(err)
		}
	}
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM habits_done_date`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if successes != 1 || count != 3 {
		t.Fatalf("successes=%d, rows=%d; want 1 batch, 3 rows", successes, count)
	}
}
