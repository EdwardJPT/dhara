package service

import (
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"tasksmanagement/internal/database"
	errs "tasksmanagement/internal/errors"
	"tasksmanagement/internal/models"
	"tasksmanagement/internal/repository"
)

func TestHabitCheckInDates(t *testing.T) {
	for _, test := range []struct {
		name, now, last string
		frequency       int
		offset          int
		want            []string
	}{
		{
			name: "first daily check-in", now: "2026-11-11T14:30:45.987Z", frequency: 1,
			want: []string{"2026-11-11 14:30:45"},
		},
		{
			name: "first check-in backfills three days", now: "2026-11-11T14:30:45Z", frequency: 3,
			want: []string{"2026-11-09 14:30:45", "2026-11-10 14:30:45", "2026-11-11 14:30:45"},
		},
		{
			name: "long gap resets to frequency window", now: "2026-11-11T14:30:45Z", frequency: 3, last: "2026-10-01 09:00:00",
			want: []string{"2026-11-09 14:30:45", "2026-11-10 14:30:45", "2026-11-11 14:30:45"},
		},
		{
			name: "recent check-in preserves forward credit", now: "2026-11-11T14:30:45Z", frequency: 3, last: "2026-11-10 22:00:00",
			want: []string{"2026-11-11 14:30:45", "2026-11-12 14:30:45", "2026-11-13 14:30:45"},
		},
		{
			name: "recent date-only check-in preserves forward credit", now: "2026-11-11T14:30:45Z", frequency: 3, last: "2026-11-10",
			want: []string{"2026-11-11 14:30:45", "2026-11-12 14:30:45", "2026-11-13 14:30:45"},
		},
		{
			name: "same day continues after latest credited date", now: "2026-11-11T14:30:45Z", frequency: 3, last: "2026-11-11 01:00:00",
			want: []string{"2026-11-12 14:30:45", "2026-11-13 14:30:45", "2026-11-14 14:30:45"},
		},
		{
			name: "future credited date is preserved", now: "2026-11-11T14:30:45Z", frequency: 3, last: "2026-11-12 09:00:00",
			want: []string{"2026-11-13 14:30:45", "2026-11-14 14:30:45", "2026-11-15 14:30:45"},
		},
		{
			name: "midnight boundary with short elapsed gap", now: "2027-01-01T00:01:00Z", frequency: 1, last: "2026-12-31 23:59:00",
			want: []string{"2027-01-01 00:01:00"},
		},
		{
			name: "UTC credited days regardless of clock location", now: "2026-11-12T00:30:45+07:00", frequency: 3,
			want: []string{"2026-11-09 17:30:45", "2026-11-10 17:30:45", "2026-11-11 17:30:45"},
		},
		{
			name: "Jakarta local midnight inside same UTC day", now: "2026-11-23T20:19:40Z", frequency: 1, last: "2026-11-23 07:39:34", offset: 420,
			want: []string{"2026-11-23 20:19:40"},
		},
		{
			name: "negative offset local midnight inside same UTC day", now: "2026-11-24T05:01:00Z", frequency: 1, last: "2026-11-24 04:59:00", offset: -300,
			want: []string{"2026-11-24 05:01:00"},
		},
		{
			name: "legacy date stays literal west of UTC", now: "2026-11-24T05:01:00Z", frequency: 3, last: "2026-11-23", offset: -300,
			want: []string{"2026-11-24 05:01:00", "2026-11-25 05:01:00", "2026-11-26 05:01:00"},
		},
		{
			name: "backfill across leap day", now: "2028-03-01T14:30:45Z", frequency: 3,
			want: []string{"2028-02-28 14:30:45", "2028-02-29 14:30:45", "2028-03-01 14:30:45"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			now, err := time.Parse(time.RFC3339Nano, test.now)
			if err != nil {
				t.Fatal(err)
			}
			got, err := habitCheckInDates(now, test.frequency, test.last, test.offset)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("credited timestamps = %v, want %v", got, test.want)
			}
		})
	}
}

func TestHabitCheckInDatesDateOnly(t *testing.T) {
	now := time.Date(2026, time.November, 11, 14, 30, 45, 0, time.UTC)
	want := []string{"2026-11-09 14:30:45", "2026-11-10 14:30:45", "2026-11-11 14:30:45"}
	for _, test := range []struct {
		name, last string
		wantError  bool
	}{
		{name: "date only", last: "2026-10-01"},
		{name: "timestamp", last: "2026-10-01 09:00:00"},
		{name: "invalid date with date-only length", last: "2026-13-01", wantError: true},
		{name: "invalid timestamp", last: "2026-10-01 xx:yy:zz", wantError: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := habitCheckInDates(now, 3, test.last, 0)
			if test.wantError {
				if err == nil || len(got) != 0 {
					t.Fatalf("invalid value %q: timestamps=%v, error=%v", test.last, got, err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatalf("last=%q: timestamps=%v, error=%v; want %v", test.last, got, err, want)
			}
		})
	}
}

func habitServiceTimestampDB(t *testing.T, frequency int) (*HabitService, *sql.DB) {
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
		INSERT INTO users (user_id, username, email, password) VALUES (1, 'test', 'test@example.com', 'test');
		INSERT INTO habits_group (habits_group_id, user_id, habits_group_title) VALUES (1, 1, 'Test group');
		INSERT INTO habits (habit_id, habits_group_id, user_id, habit_title, habit_icon) VALUES (1, 1, 1, 'Test habit', 'test');
	`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE habits SET frequency = ? WHERE habit_id = 1`, frequency); err != nil {
		t.Fatal(err)
	}
	return NewHabitService(db, repository.NewHabitRepository(db)), db
}

func TestHabitServiceCheckInDateOnly(t *testing.T) {
	service, db := habitServiceTimestampDB(t, 3)
	var oldDate string
	if err := db.QueryRow(`INSERT INTO habits_done_date (habit_id, habits_group_id, user_id, done_date, created_at)
		VALUES (1, 1, 1, date('now', '-3 days'), datetime('now', '-3 days')) RETURNING done_date`).Scan(&oldDate); err != nil {
		t.Fatal(err)
	}
	ids, timestamps, err := service.CheckIn(1, models.HabitCheckInRequest{HabitID: 1, HabitsGroupID: 1, UTCOffsetMinutes: new(int)})
	if err != nil || len(ids) != 3 || len(timestamps) != 3 {
		t.Fatalf("check-in after date-only row: ids=%v, timestamps=%v, error=%v", ids, timestamps, err)
	}
	for i, timestamp := range timestamps {
		if _, err := time.Parse(time.DateTime, timestamp); err != nil {
			t.Fatalf("new completion %q is not a full timestamp: %v", timestamp, err)
		}
		var stored string
		if err := db.QueryRow(`SELECT done_date FROM habits_done_date WHERE habit_date_id = ?`, ids[i]).Scan(&stored); err != nil || stored != timestamp {
			t.Fatalf("stored timestamp=%q, want %q; error=%v", stored, timestamp, err)
		}
	}
	var count, oldRows int
	if err := db.QueryRow(`SELECT COUNT(*), COUNT(CASE WHEN done_date = ? THEN 1 END) FROM habits_done_date`, oldDate).Scan(&count, &oldRows); err != nil {
		t.Fatal(err)
	}
	if count != 4 || oldRows != 1 {
		t.Fatalf("completion rows=%d, original date-only rows=%d; want 4 and 1", count, oldRows)
	}
}

func TestHabitServiceCheckInTimestamps(t *testing.T) {
	for _, frequency := range []int{1, 3} {
		t.Run("frequency_"+strconv.Itoa(frequency), func(t *testing.T) {
			service, db := habitServiceTimestampDB(t, frequency)
			req := models.HabitCheckInRequest{HabitID: 1, HabitsGroupID: 1, UTCOffsetMinutes: new(int)}
			before := time.Now().UTC().Truncate(time.Second)
			ids, timestamps, err := service.CheckIn(1, req)
			after := time.Now().UTC().Truncate(time.Second)
			if err != nil || len(ids) != frequency || len(timestamps) != frequency {
				t.Fatalf("check-in: ids=%v, timestamps=%v, error=%v", ids, timestamps, err)
			}
			for i, timestamp := range timestamps {
				parsed, err := time.Parse(time.DateTime, timestamp)
				if err != nil {
					t.Fatal(err)
				}
				clockReading := parsed.AddDate(0, 0, frequency-i-1)
				if clockReading.Before(before) || clockReading.After(after) {
					t.Fatalf("credited timestamp %q does not come from the UTC clock", timestamp)
				}
				var stored string
				if err := db.QueryRow(`SELECT done_date FROM habits_done_date WHERE habit_date_id = ?`, ids[i]).Scan(&stored); err != nil || stored != timestamp {
					t.Fatalf("stored=%q, want=%q, error=%v", stored, timestamp, err)
				}
			}
			if _, _, err := service.CheckIn(1, req); !errors.Is(err, errs.ErrHabitAlreadyCheckedIn) {
				t.Fatalf("second check-in error=%v; want already checked in", err)
			}
			var count, total, streak int
			if err := db.QueryRow(`SELECT COUNT(*) FROM habits_done_date`).Scan(&count); err != nil {
				t.Fatal(err)
			}
			if err := db.QueryRow(`SELECT total_completions, current_streak FROM habits WHERE habit_id = 1`).Scan(&total, &streak); err != nil {
				t.Fatal(err)
			}
			if want := frequency; count != want || total != want || streak != want {
				t.Fatalf("credited rows=%d, total=%d, streak=%d; want each to be %d", count, total, streak, want)
			}
		})
	}
}

func TestHabitServiceCheckInInvalidTimestamp(t *testing.T) {
	service, db := habitServiceTimestampDB(t, 3)
	if _, err := db.Exec(`INSERT INTO habits_done_date (habit_id, habits_group_id, user_id, done_date) VALUES (1, 1, 1, 'invalid')`); err != nil {
		t.Fatal(err)
	}
	ids, timestamps, err := service.CheckIn(1, models.HabitCheckInRequest{HabitID: 1, HabitsGroupID: 1, UTCOffsetMinutes: new(int)})
	if err == nil || !strings.Contains(err.Error(), "parse latest habit completion timestamp") || len(ids) != 0 || len(timestamps) != 0 {
		t.Fatalf("invalid stored timestamp: ids=%v, timestamps=%v, error=%v", ids, timestamps, err)
	}
	var count, total, streak int
	if err := db.QueryRow(`SELECT COUNT(*) FROM habits_done_date`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT total_completions, current_streak FROM habits WHERE habit_id = 1`).Scan(&total, &streak); err != nil {
		t.Fatal(err)
	}
	if count != 1 || total != 1 || streak != 1 {
		t.Fatalf("failed check-in changed stored completions: rows=%d, total=%d, streak=%d", count, total, streak)
	}
}

func TestHabitWeeklyConsistencyUsesBrowserCalendar(t *testing.T) {
	for _, serverHours := range []int{-8, 9} {
		t.Run(fmt.Sprintf("server%+d", serverHours), func(t *testing.T) {
			original := time.Local
			time.Local = time.FixedZone("server", serverHours*60*60)
			t.Cleanup(func() { time.Local = original })
			for _, offset := range []string{"+00:00", "+07:00", "-05:00"} {
				t.Run(offset, func(t *testing.T) {
					service, db := habitServiceTimestampDB(t, 1)
					offsetTime, err := time.Parse("-07:00", offset)
					if err != nil {
						t.Fatal(err)
					}
					now := time.Now().In(offsetTime.Location())
					today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
					sunday := today.AddDate(0, 0, -int(today.Weekday()))
					if _, err := db.Exec(`UPDATE habits SET created_at = ? WHERE habit_id = 1`, sunday.UTC().Format(time.DateTime)); err != nil {
						t.Fatal(err)
					}
					for _, credit := range []string{sunday.Format(time.DateOnly), today.Add(time.Hour).UTC().Format(time.DateTime)} {
						if _, err := db.Exec(`INSERT INTO habits_done_date (habit_id, habits_group_id, user_id, done_date)
							VALUES (1, 1, 1, ?)`, credit); err != nil {
							t.Fatal(err)
						}
					}
					stats, err := service.CalculateWeekdayConsistencyByPeriod(1, offset)
					if err != nil {
						t.Fatal(err)
					}
					week := stats["Week"]
					if len(week) != 7 || week[6].DayOfWeek != "Sunday" || week[6].TotalCompleted != 1 || week[6].ConsistencyRate != 100 {
						t.Fatalf("Sunday missing from current week: %+v", week)
					}
					eligible, completed := 0, 0
					for _, day := range week {
						eligible += day.TotalEligible
						completed += day.TotalCompleted
					}
					wantCompleted := 2
					if today.Weekday() == time.Sunday {
						wantCompleted = 1
					}
					if eligible != int(today.Weekday())+1 || completed != wantCompleted {
						t.Fatalf("week eligible=%d, completed=%d; want %d and %d", eligible, completed, int(today.Weekday())+1, wantCompleted)
					}
				})
			}
		})
	}
}

func TestHabitReportWeekStartsSunday(t *testing.T) {
	for _, date := range []string{"2026-11-08", "2026-11-09", "2026-11-14"} {
		day, err := time.Parse(time.DateOnly, date)
		if err != nil {
			t.Fatal(err)
		}
		if got := getStartOfWeek(day).Format(time.DateOnly); got != "2026-11-08" {
			t.Fatalf("week start for %s=%s; want 2026-11-08", date, got)
		}
	}
}

func TestBestWorstRanksEligibleDayPercentages(t *testing.T) {
	for _, offset := range []string{"+07:00", "-05:00"} {
		t.Run(offset, func(t *testing.T) {
			service, db := habitServiceTimestampDB(t, 3)
			zone, _ := time.Parse("-07:00", offset)
			now := time.Now().In(zone.Location())
			today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
			if _, err := db.Exec(`UPDATE habits SET created_at = ? WHERE habit_id = 1;
				INSERT INTO habits (habit_id, habits_group_id, user_id, habit_title, habit_icon, created_at) VALUES
				(2,1,1,'New','test',?), (3,1,1,'Not eligible yet','test',?)`, today.AddDate(0, 0, -6).UTC().Format(time.DateTime), today.UTC().Format(time.DateTime), today.AddDate(0, 0, 1).UTC().Format(time.DateTime)); err != nil {
				t.Fatal(err)
			}
			for _, ago := range []int{-6, -4, -2, 0} {
				if _, err := db.Exec(`INSERT INTO habits_done_date (habit_id, habits_group_id, user_id, done_date) VALUES (1,1,1,?)`, today.AddDate(0, 0, ago).Format(time.DateOnly)); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := db.Exec(`INSERT INTO habits_done_date (habit_id, habits_group_id, user_id, done_date) VALUES (2,1,1,?)`, today.Format(time.DateOnly)); err != nil {
				t.Fatal(err)
			}
			stats, err := service.GetBestAndWorstHabitsByPeriod(1, offset)
			if err != nil {
				t.Fatal(err)
			}
			period := stats["Last 7 days"]
			if len(period.BestHabits) != 1 || period.BestHabits[0].HabitID != 2 || period.BestHabits[0].EligibleDays != 1 || period.BestHabits[0].Count != 1 {
				t.Fatalf("best=%+v; want new habit at 1/1", period.BestHabits)
			}
			if len(period.WorstHabits) != 1 || period.WorstHabits[0].HabitID != 1 || period.WorstHabits[0].EligibleDays != 7 || period.WorstHabits[0].Count != 4 {
				t.Fatalf("worst=%+v; want old habit at 4/7", period.WorstHabits)
			}
			if all := stats["All"]; len(all.BestHabits) != 1 || all.BestHabits[0].HabitID != 1 || all.BestHabits[0].Count != 4 {
				t.Fatalf("All no longer ranks raw totals: %+v", all)
			}
			// Equal displayed percentages retain all ties, including zero-credit habits.
			if _, err := db.Exec(`DELETE FROM habits_done_date`); err != nil {
				t.Fatal(err)
			}
			stats, err = service.GetBestAndWorstHabitsByPeriod(1, offset)
			if err != nil || len(stats["Last 7 days"].BestHabits) != 2 || len(stats["Last 7 days"].WorstHabits) != 2 {
				t.Fatalf("zero ties=%+v, error=%v", stats, err)
			}
			empty, err := service.GetBestAndWorstHabitsByPeriod(99, offset)
			if err != nil || len(empty["All"].BestHabits) != 0 || len(empty["Month"].WorstHabits) != 0 {
				t.Fatalf("empty=%+v, error=%v", empty, err)
			}
		})
	}
}

func TestProductivityPeakBucketLabels(t *testing.T) {
	for _, test := range []struct {
		bucket int
		want   string
	}{{9, "9AM-10AM"}, {23, "11PM-12AM"}, {0, "12AM-1AM"}} {
		if got := formatHourRange(&maxTracker{MaxCount: 1, Bucket: test.bucket}); got != test.want {
			t.Fatalf("hour %d=%s; want %s", test.bucket, got, test.want)
		}
	}
	if got := formatDayRange(&maxTracker{MaxCount: 3, Bucket: 1}); got != "Monday" {
		t.Fatalf("weekday=%s", got)
	}
	if formatHourRange(&maxTracker{}) != "Not enough data" || formatDayRange(&maxTracker{}) != "Not enough data" {
		t.Fatal("zero-data peak should be empty")
	}
	tracker := &maxTracker{MaxCount: -1}
	updateMax(tracker, 22, 3)
	updateMax(tracker, 9, 3)
	updateMax(tracker, 23, 3)
	if tracker.Bucket != 9 {
		t.Fatalf("tied bucket=%d; want 9", tracker.Bucket)
	}
}

func TestProductivityPeaksUseCreditWeightedLoggingTime(t *testing.T) {
	service, db := habitServiceTimestampDB(t, 3)
	now := time.Now().UTC()
	logged := time.Date(now.Year(), now.Month(), now.Day(), 9, 0, 0, 0, time.UTC)
	// One three-credit batch outweighs a two-credit batch at a different logging hour.
	for i := 0; i < 5; i++ {
		hour := logged
		if i >= 3 {
			hour = logged.Add(time.Hour)
		}
		credit := logged.AddDate(0, 0, i+10)
		if _, err := db.Exec(`INSERT INTO habits_done_date (habit_id, habits_group_id, user_id, done_date, created_at) VALUES (1,1,1,?,?)`, credit.Format(time.DateTime), hour.Format(time.DateTime)); err != nil {
			t.Fatal(err)
		}
	}
	peaks, err := service.CalculateAllProductivityPeaks(1, "+00:00", "-00:00")
	if err != nil || peaks["Last 7 days"].PeakHours != "9AM-10AM" || peaks["Last 7 days"].PeakDays != logged.Weekday().String() {
		t.Fatalf("peaks=%+v, error=%v", peaks, err)
	}
}
