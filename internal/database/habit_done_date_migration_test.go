package database

import (
	"database/sql"
	"reflect"
	"testing"
	"time"

	"github.com/golang-migrate/migrate/v4"
	"github.com/golang-migrate/migrate/v4/database/sqlite3"
	"github.com/golang-migrate/migrate/v4/source/iofs"
)

func habitMigrationDB(t *testing.T) (*sql.DB, *migrate.Migrate) {
	t.Helper()
	// Never use InitSQLite: each test gets its own disposable database.
	db, err := sql.Open("sqlite3", ":memory:?_foreign_keys=on")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	driver, err := sqlite3.WithInstance(db, &sqlite3.Config{})
	if err != nil {
		t.Fatal(err)
	}
	source, err := iofs.New(Migrations(), "migrations")
	if err != nil {
		t.Fatal(err)
	}
	m, err := migrate.NewWithInstance("iofs", source, "sqlite3", driver)
	if err != nil {
		t.Fatal(err)
	}
	return db, m
}

func habitMigrationExec(t *testing.T, db *sql.DB, query string) {
	t.Helper()
	if _, err := db.Exec(query); err != nil {
		t.Fatal(err)
	}
}

func seedHabitMigration(t *testing.T, db *sql.DB) {
	t.Helper()
	habitMigrationExec(t, db, `
		INSERT INTO users (user_id, username, email, password) VALUES (1, 'test', 'test@example.com', 'test');
		INSERT INTO habits_group (habits_group_id, habits_group_title, user_id) VALUES (1, 'test', 1);
		INSERT INTO habits (habit_id, habits_group_id, user_id, habit_title, habit_icon) VALUES (1, 1, 1, 'test', 'test');
	`)
}

// Compare every column, FK, index, trigger, stored value, and habit statistic.
// Only the done_date default is excluded; it is asserted separately.
func habitMigrationSnapshot(t *testing.T, db *sql.DB) map[string][][]any {
	t.Helper()
	snapshot := make(map[string][][]any)
	for _, query := range []string{
		`SELECT cid, name, type, "notnull", CASE WHEN name = 'done_date' THEN '' ELSE dflt_value END, pk FROM pragma_table_info('habits_done_date') ORDER BY cid`,
		`SELECT * FROM pragma_foreign_key_list('habits_done_date') ORDER BY id, seq`,
		`SELECT type, name, sql FROM sqlite_master WHERE tbl_name = 'habits_done_date' AND type IN ('index', 'trigger') ORDER BY type, name`,
		`SELECT * FROM habits_done_date ORDER BY habit_date_id`,
		`SELECT habit_id, total_completions, current_streak FROM habits ORDER BY habit_id`,
		`PRAGMA foreign_key_check`,
	} {
		rows, err := db.Query(query)
		if err != nil {
			t.Fatal(err)
		}
		columns, err := rows.Columns()
		if err != nil {
			rows.Close()
			t.Fatal(err)
		}
		for rows.Next() {
			values := make([]any, len(columns))
			pointers := make([]any, len(columns))
			for i := range values {
				pointers[i] = &values[i]
			}
			if err := rows.Scan(pointers...); err != nil {
				rows.Close()
				t.Fatal(err)
			}
			snapshot[query] = append(snapshot[query], values)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	if violations := snapshot[`PRAGMA foreign_key_check`]; len(violations) != 0 {
		t.Fatalf("foreign key violations: %v", violations)
	}
	return snapshot
}

func assertHabitDateDefault(t *testing.T, db *sql.DB, want string) {
	t.Helper()
	var columnType, defaultValue string
	var notNull, foreignKeys int
	if err := db.QueryRow(`SELECT type, "notnull", dflt_value FROM pragma_table_info('habits_done_date') WHERE name = 'done_date'`).Scan(&columnType, &notNull, &defaultValue); err != nil {
		t.Fatal(err)
	}
	if columnType != "TEXT" || notNull != 1 || defaultValue != want {
		t.Fatalf("done_date = %s, notnull=%d, default=%s; want TEXT NOT NULL DEFAULT (%s)", columnType, notNull, defaultValue, want)
	}
	if err := db.QueryRow(`PRAGMA foreign_keys`).Scan(&foreignKeys); err != nil || foreignKeys != 1 {
		t.Fatalf("foreign_keys = %d, error = %v", foreignKeys, err)
	}
}

func assertHabitTimestampInsert(t *testing.T, db *sql.DB) {
	t.Helper()
	var before, doneDate, after string
	var previousTotal, total, streak int
	if err := db.QueryRow(`SELECT DATETIME(), total_completions FROM habits WHERE habit_id = 1`).Scan(&before, &previousTotal); err != nil {
		t.Fatal(err)
	}
	// Both timestamp columns are omitted so SQLite generates their values.
	if err := db.QueryRow(`INSERT INTO habits_done_date (habit_id, habits_group_id, user_id) VALUES (1, 1, 1) RETURNING done_date`).Scan(&doneDate); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRow(`SELECT DATETIME(), total_completions, current_streak FROM habits WHERE habit_id = 1`).Scan(&after, &total, &streak); err != nil {
		t.Fatal(err)
	}
	if _, err := time.Parse("2006-01-02 15:04:05", doneDate); err != nil || doneDate < before || doneDate > after {
		t.Fatalf("default timestamp = %q, want SQLite UTC datetime between %q and %q (parse error: %v)", doneDate, before, after, err)
	}
	if total != previousTotal+1 || streak != 1 {
		t.Fatalf("insert trigger: total=%d, streak=%d; want total=%d, streak=1", total, streak, previousTotal+1)
	}
	for _, ids := range []string{"999, 1, 1", "1, 999, 1", "1, 1, 999"} {
		if _, err := db.Exec(`INSERT INTO habits_done_date (habit_id, habits_group_id, user_id) VALUES (` + ids + `)`); err == nil {
			t.Fatalf("foreign key violation accepted for (%s)", ids)
		}
	}
}

func TestHabitDoneDateDefaultMigration(t *testing.T) {
	const versionBeforeDateDefaultChange = 19
	db, m := habitMigrationDB(t)
	if err := m.Migrate(versionBeforeDateDefaultChange); err != nil {
		t.Fatal(err)
	}
	seedHabitMigration(t, db)
	habitMigrationExec(t, db, `
		INSERT INTO habits_done_date (habit_date_id, habit_id, habits_group_id, user_id, done_date, created_at)
		VALUES (41, 1, 1, 1, '2020-01-01', '2020-01-01 10:11:12'), (42, 1, 1, 1, '2020-01-02', '2020-01-02 13:14:15');
	`)
	before := habitMigrationSnapshot(t, db)
	if err := RunMigrations(db); err != nil {
		t.Fatal(err)
	}
	assertHabitDateDefault(t, db, "DATETIME()")
	if after := habitMigrationSnapshot(t, db); !reflect.DeepEqual(before, after) {
		t.Fatalf("upgrade changed more than the default:\nbefore: %v\nafter: %v", before, after)
	}
	assertHabitTimestampInsert(t, db)
	// A second startup is a no-op.
	before = habitMigrationSnapshot(t, db)
	if err := RunMigrations(db); err != nil {
		t.Fatal(err)
	}
	if err := m.Migrate(versionBeforeDateDefaultChange); err != nil {
		t.Fatal(err)
	}
	assertHabitDateDefault(t, db, "DATE()")
	if after := habitMigrationSnapshot(t, db); !reflect.DeepEqual(before, after) {
		t.Fatalf("downgrade changed more than the default:\nbefore: %v\nafter: %v", before, after)
	}
	var doneDate, today string
	if err := db.QueryRow(`INSERT INTO habits_done_date (habit_id, habits_group_id, user_id) VALUES (1, 1, 1) RETURNING done_date, DATE()`).Scan(&doneDate, &today); err != nil || doneDate != today {
		t.Fatalf("downgraded default = %q, want %q; error = %v", doneDate, today, err)
	}
}

func TestHabitDoneDateDefaultFreshDatabase(t *testing.T) {
	db, _ := habitMigrationDB(t)
	if err := RunMigrations(db); err != nil {
		t.Fatal(err)
	}
	assertHabitDateDefault(t, db, "DATETIME()")
	seedHabitMigration(t, db)
	assertHabitTimestampInsert(t, db)
}

func TestHabitDoneDateDefaultMigrationRollback(t *testing.T) {
	db, m := habitMigrationDB(t)
	if err := m.Migrate(19); err != nil {
		t.Fatal(err)
	}
	seedHabitMigration(t, db)
	habitMigrationExec(t, db, `
		INSERT INTO habits_done_date (habit_id, habits_group_id, user_id) VALUES (1, 1, 1);
		DROP INDEX idx_habits_done_date_habit_id;
		CREATE TABLE idx_habits_done_date_habit_id (id INTEGER);
	`)
	before := habitMigrationSnapshot(t, db)
	// The name collision fails index recreation after the old table was dropped.
	if err := m.Steps(1); err == nil {
		t.Fatal("expected migration to fail on index name collision")
	}
	assertHabitDateDefault(t, db, "DATE()")
	if after := habitMigrationSnapshot(t, db); !reflect.DeepEqual(before, after) {
		t.Fatalf("failed rebuild was not rolled back:\nbefore: %v\nafter: %v", before, after)
	}
	var temporaryTables int
	if err := db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE name = 'habits_done_date_new'`).Scan(&temporaryTables); err != nil || temporaryTables != 0 {
		t.Fatalf("temporary tables after rollback = %d, error = %v", temporaryTables, err)
	}
}
