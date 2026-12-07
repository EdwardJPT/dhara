import { GroupWithHabitsStats } from "./types";

/**
 * Pads an array with nulls up to the maxLength, returning a sliced version of exactly that length.
 * Example: padList([1, 2], 4) becomes [1, 2, null, null], and padList([1, 2, 3], 2) becomes [1, 2].
 *
 * @param list - The array to pad.
 * @param maxLength - The exact length of the returned array.
 * @returns A new array of exactly maxLength items, padded with nulls or truncated as needed.
 */
export function padList<T>(list: T[], maxLength: number): (T | null)[] {
    const padded: (T | null)[] = [...list];
    while (padded.length < maxLength) {
        padded.push(null);
    }
    return padded.slice(0, maxLength);
}

/**
 * Checks if a "YYYY-MM-DD" date string is within the given date range (inclusive).
 * When isAllTime is true, the range is ignored and every date is considered in range.
 *
 * @param dateStr - The date string to check, in the form of YYYY-MM-DD.
 * @param rangeDate - An object containing the start and end Date objects of the range.
 * @param isAllTime - Whether to skip the range check entirely.
 * @returns True if the date is within the range or isAllTime is true, otherwise false.
 */
export function isDateWithinRange(
    dateStr: string,
    rangeDate: { start: Date, end: Date },
    isAllTime: boolean,
): boolean {
    if (isAllTime) return true;
    const dateObj = new Date(dateStr);
    return dateObj >= rangeDate.start && dateObj <= rangeDate.end;
}

/**
 * Checks if a UNIX timestamp (in seconds) is within the given date range (inclusive).
 * When isAllTime is true, the range is ignored and every timestamp is considered in range.
 *
 * @param timestamp - The UNIX timestamp in seconds.
 * @param start - The start of the range.
 * @param end - The end of the range.
 * @param isAllTime - Whether to skip the range check entirely.
 * @returns True if the timestamp is within the range or isAllTime is true, otherwise false.
 */
export function isTimestampWithinRange(
    timestamp: number,
    start: Date,
    end: Date,
    isAllTime: boolean,
): boolean {
    if (isAllTime) return true;
    const dateObj = new Date(timestamp * 1000);
    return dateObj >= start && dateObj <= end;
}

/**
 * Builds a lookup of habit_id to created_at from the grouped habit stats.
 * Example: [{ habits: [{ habit_id: 1, created_at: "2026-05-21 02:00:00" }] }]
 * becomes { 1: "2026-05-21 02:00:00" }.
 *
 * @param data - The list of habit groups, each containing its habits.
 * @returns An object mapping each habit_id to its created_at (in the form of YYYY-MM-DD HH:mm:ss).
 */
export function getHabitCreatedAtMap(
    data: GroupWithHabitsStats[]
): Record<number, string> {
    return Object.fromEntries(
        data.flatMap((group) =>
            group.habits.map((habit) => [habit.habit_id, habit.created_at] as const)
        )
    );
}

/**
 * Converts a SQLite "YYYY-MM-DD HH:mm:ss" timestamp (stored in UTC) into a Date object.
 * The string is first rewritten as a UTC ISO string, so the resulting Date represents the
 * correct moment in time, and its local getters and formatters use the browser's timezone.
 * Example: "2026-11-12 10:29:15" is read as 10:29:15 UTC, so in a UTC+7 timezone
 * getHours() returns 17.
 *
 * @param value - The UTC timestamp string, in the form of YYYY-MM-DD HH:mm:ss.
 * @returns A Date object for that moment, which reads as local time when displayed.
 */
export function utcStringToLocalDate(value: string): Date {
    // "2026-11-12 10:29:15" becomes "2026-11-12T10:29:15Z" (the Z marks it as UTC)
    const utcString = value.replace(" ", "T") + "Z";
    return new Date(utcString);
}
