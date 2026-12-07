-- The migration runner wraps this rebuild in a transaction.
CREATE TABLE habits_done_date_new (
    habit_date_id    INTEGER PRIMARY KEY,
    habit_id         INTEGER NOT NULL,
    habits_group_id  INTEGER NOT NULL,
    user_id          INTEGER NOT NULL,
    done_date        TEXT NOT NULL DEFAULT (DATETIME()),
    created_at       TEXT NOT NULL DEFAULT (DATETIME()),
    FOREIGN KEY (habit_id) REFERENCES habits (habit_id),
    FOREIGN KEY (habits_group_id) REFERENCES habits_group (habits_group_id),
    FOREIGN KEY (user_id) REFERENCES users (user_id)
);

-- Copy values verbatim before recreating the insert trigger, so existing
-- completions are preserved without changing habit statistics.
INSERT INTO habits_done_date_new (
    habit_date_id, habit_id, habits_group_id, user_id, done_date, created_at
)
SELECT habit_date_id, habit_id, habits_group_id, user_id, done_date, created_at
FROM habits_done_date;

DROP TABLE habits_done_date;
ALTER TABLE habits_done_date_new RENAME TO habits_done_date;

CREATE INDEX IF NOT EXISTS idx_habits_done_date_habit_id
ON habits_done_date (habit_id);

CREATE INDEX IF NOT EXISTS idx_habits_done_date_user_id_composite
ON habits_done_date (user_id, habit_id, done_date);

CREATE INDEX IF NOT EXISTS idx_habits_done_date_habit_id_composite
ON habits_done_date (habit_id, done_date, created_at);

CREATE INDEX IF NOT EXISTS idx_habits_done_date_user_id_created_at
ON habits_done_date (user_id, created_at);

CREATE TRIGGER IF NOT EXISTS update_habits_stats_after_insert_habits_done_date
AFTER INSERT ON habits_done_date
BEGIN
    UPDATE habits
    SET
        total_completions = total_completions + 1,
        current_streak = CASE
            -- Check if a previous log exists within the last 'frequency' days
            WHEN EXISTS (
                SELECT 1
                FROM habits_done_date
                WHERE habit_id = NEW.habit_id
                  AND date(done_date) >= date(NEW.done_date, '-' || frequency || ' days')
                  AND date(done_date) < date(NEW.done_date)
            )
            -- we increase the streak just 1, because this trigger is run by every insert
            -- and the mechanism we update habit with freq more than 1 is by inserting
            -- to habits_done_date freq times
            THEN current_streak + 1
            -- If no log exists within the frequency window, reset to baseline frequency
            ELSE 1
        END
    WHERE habit_id = NEW.habit_id;
END;
