import { Signal, useComputed, useSignal } from "@preact/signals";

import {
  AllPeaksMap,
  GroupWithHabitsStats,
  HabitBestWorstStats,
  HabitDoneToday,
  HabitPerformance,
  MonthlyConsistency,
  WeeklyConsistency,
} from "./types";

import TimeToggle from "./reports.timeToggle";
import { formattingDateTask } from "../utils";
import { ReportsTimeRange } from "../constants";
import { useDateRange, TimeRangeType } from "./hooks";
import { getHabitCreatedAtMap, utcStringToLocalDate } from "./utils";

interface ProgressBarProps {
  value: number;
  max?: number;
  color?: string;
}

const ProgressBar = ({ value, max = 100 }: ProgressBarProps) => (
  <div className="group w-full bg-gray-200 rounded-full h-2 mt-2 sm:mt-3">
    <div
      className="bg-indigo-300 h-full rounded-full transition-all duration-1000 ease-out group-hover:bg-indigo-400 relative"
      style={{ width: `${(value / max) * 100}%` }}
    />
  </div>
);

interface HeatmapDataItem {
  rate: number;
  day?: string;
  month?: string;
}

interface HeatmapGridProps {
  data: HeatmapDataItem[];
  maxValue?: number;
}

const HeatmapGrid = ({ data, maxValue = 100 }: HeatmapGridProps) => {
  // Dynamically switch the grid layout based on how many items are passed in.
  // Defaults to 7 if the data length is something else.
  const gridColsClass = data.length === 6 ? "grid-cols-6" : "grid-cols-7";

  return (
    <div className={`grid ${gridColsClass} gap-1 sm:gap-2 mt-4`}>
      {data.map((item, index) => (
        <div key={index} className="text-center">
          <div
            className="bg-blue-500 rounded-md sm:rounded-lg h-10 sm:h-16 flex items-center justify-center text-white font-bold text-xs sm:text-base"
            style={{ opacity: 0.3 + (item.rate / maxValue) * 0.7 }}
          >
            {item.rate}%
          </div>
          <p className="text-[10px] sm:text-xs text-gray-500 mt-1 truncate">{item.day || item.month}</p>
        </div>
      ))}
    </div>
  );
};

interface HabitStreakProps {
  title: string;
  icon: string;
  bestStreak: number;
}

function HabitStreak({ title, icon, bestStreak }: HabitStreakProps) {
  return (
    <div class="flex items-center bg-slate-100 justify-between rounded-lg p-3 sm:p-4 border border-gray-100">
      <div class="flex items-center">
        <span class="text-lg sm:text-xl mr-2 sm:mr-3">{icon}</span>
        <div>
          <h3 class="font-medium text-gray-900 text-sm sm:text-base">{title}</h3>
          <p class="text-xs sm:text-sm text-gray-500">
            Best streak: {bestStreak} day{bestStreak === 1 ? "" : "s"}
          </p>
        </div>
      </div>
    </div>
  );
}

// Helper function to calculate adherence safely
const calculateAdherence = (
  count: number,
  created_at: string,
  start: Date,
  end: Date,
) => {
  // Catch the "All" time range edge case based on your max/min dates
  if (start.getTime() === -8640000000000000 || end.getTime() === 8640000000000000) {
    return null;
  }

  // if startDate is earlier than created_at, simply use created_at
  // as the start day. because it doesn't make sense to calculate the
  // consistency when the habit is not even created yet
  let createdAt: Date = utcStringToLocalDate(created_at);
  // convert it to local start of the day after converting from UTC
  createdAt = new Date(new Date(createdAt).setHours(0, 0, 0, 0));
  let startDate = start;
  startDate = createdAt.getTime() > startDate.getTime() ? createdAt : startDate;

  // if endDate is later than today, simply use today as the last day
  // because it doesn't make sense to calculate the consistency of the
  // days that not happened yet
  // for example, we're still wednesday, so no need to count the consistency
  // until the end of the week, when the dataKey is "this_week"
  const today = new Date(new Date().setHours(23, 59, 59, 1000));
  let endDate = end;
  endDate = today.getTime() < endDate.getTime() ? today : endDate;

  const oneDay = 1000 * 60 * 60 * 24; // in ms
  const totalDays = (endDate.getTime() - startDate.getTime()) / oneDay;

  if (totalDays <= 0) return 0;

  // calculate > 100% without breaking.
  // sometimes when a habit frequency is more than 1, it's possible the done_date
  // that being checked in is also including tomorrow or even more, that's why
  // the percentage can be more than 100 when we just count the total days
  // up to today
  // for example, a habit has frequency of 3, then we immediately checked in.
  // the totalDays would be only 1, but  the total checkIns is 3.
  // without the following code, the consistency would be 300%
  let consistency = Math.round((count / totalDays) * 100);
  return Math.min(consistency, 100);
};

// Map ReportsTimeRange values directly to the backend JSON keys
const timeRangeToKey = (range: TimeRangeType) => {
  switch (range) {
    case ReportsTimeRange.ThisWeek: return "this_week";
    case ReportsTimeRange.ThisMonth: return "this_month";
    case ReportsTimeRange.ThreeMonths: return "current_quarter";
    case ReportsTimeRange.SixMonths: return "current_semester";
    case ReportsTimeRange.SevenDays: return "last_7_days";
    case ReportsTimeRange.ThirtyDays: return "last_30_days";
    case ReportsTimeRange.NinetyDays: return "last_90_days";
    case ReportsTimeRange.HundredEightyDays: return "last_180_days";
    case ReportsTimeRange.ThisYear: return "this_year";
    case ReportsTimeRange.ALL: return "all_time";
    default: return "all_time";
  }
};

interface HabitsReportsProps {
  habitsDoneToday: HabitDoneToday[];
  habitsBestWorstStats: HabitBestWorstStats;
  habitsGroupStats: GroupWithHabitsStats[];
  habitsProductivityPeaks: AllPeaksMap;
  habitsMonthlyConsistency: MonthlyConsistency[];
  habitsWeeklyConsistency: WeeklyConsistency;
}

interface HabitPerformanceListProps {
  habits: HabitPerformance[];
  type: "best" | "worst";
  startDate: Date;
  endDate: Date;
}

const HabitPerformanceList = ({ habits, type, startDate, endDate }: HabitPerformanceListProps) => {
  const isBest = type === "best";
  const colorClass = isBest ? "text-green-600" : "text-red-600";
  const colorClassMuted = isBest ? "text-green-600/70" : "text-red-600/70";
  const alignClass = isBest ? "" : "flex flex-col items-end";
  const justifyClass = isBest ? "" : "justify-end";

  if (habits.length === 0) {
    return <p className="text-sm text-gray-400 italic">No data yet</p>;
  }

  return (
    <>
      {habits.map((habit) => {
        const adherence = calculateAdherence(
          habit.count,
          habit.created_at,
          startDate,
          endDate,
        );

        return (
          <div key={habit.habit_id} className={`mb-3 last:mb-0 ${alignClass}`}>
            <p className={`font-semibold ${colorClass} flex items-center gap-1 sm:gap-1.5 text-xs sm:text-base break-all sm:break-normal`}>
              {isBest ? (
                <><span>{habit.habit_icon}</span> {habit.habit_title}</>
              ) : (
                <>{habit.habit_title} <span>{habit.habit_icon}</span></>
              )}
            </p>
            <div className={`flex items-baseline gap-1 sm:gap-1.5 ${justifyClass} flex-wrap`}>
              {adherence !== null ? (
                <>
                  <p className={`text-lg sm:text-2xl font-bold ${colorClass}`}>{adherence}%</p>
                  <p className={`text-xs sm:text-sm font-normal ${colorClassMuted}`}>({habit.count} {habit.count === 1 ? "day" : "days"})</p>
                </>
              ) : (
                <p className={`text-lg sm:text-2xl font-bold ${colorClass}`}>
                  {habit.count} <span className={`text-xs sm:text-sm font-normal ${colorClassMuted}`}>times</span>
                </p>
              )}
            </div>
          </div>
        );
      })}
    </>
  );
};

export function HabitsReports({
  habitsDoneToday,
  habitsBestWorstStats,
  habitsGroupStats,
  habitsProductivityPeaks,
  habitsMonthlyConsistency,
  habitsWeeklyConsistency,
}: HabitsReportsProps) {
  const timeRange: Signal<TimeRangeType> = useSignal(ReportsTimeRange.ThisWeek);
  const setTimeRage = (range: TimeRangeType) => (timeRange.value = range);

  const rangeDate = useDateRange(timeRange);

  const currentBestWorstStats = habitsBestWorstStats[timeRange.value] || {
    best_habits: [],
    worst_habits: [],
  };

  const groupPerformance = useComputed(() => {
    const dataKey = timeRangeToKey(timeRange.value);

    // Object of { habit_id: created_at }
    // created_at is SQLite "YYYY-MM-DD HH:mm:ss" timestamp (stored in UTC)
    const habitIdCreatedAtObj = getHabitCreatedAtMap(habitsGroupStats);

    // Map over each group
    return habitsGroupStats.map((group: GroupWithHabitsStats) => {
      // Sum up the completions for all habits in this specific group
      const totalGroupCheckIns = group.habits.reduce((sum, habit) => {
        return sum + (Number(habit[dataKey as keyof typeof habit]) || 0);
      }, 0);

      // Get the actual number of habits in this group (fallback to 1 if empty
      // to prevent division by zero)
      const numberOfHabits = group.habits.length || 1;

      // The total of days of possible check ins since Each Habit created,
      // not since the start of the time range
      let totalDays = 0;
      for (let i = 0; i < numberOfHabits; i++) {
        if (timeRange.value === ReportsTimeRange.ALL) continue;

        const habitId = group.habits[i].habit_id;

        // if startDate is earlier than created_at, simply use created_at
        // as the start day. because it doesn't make sense to calculate the
        // consistency when the habit is not even created yet
        let createdAt: Date = utcStringToLocalDate(habitIdCreatedAtObj[habitId]);
        // convert it to local start of the day after converting from UTC
        createdAt = new Date(new Date(createdAt).setHours(0, 0, 0, 0));
        let startDate = rangeDate.value.start;
        startDate = createdAt.getTime() > startDate.getTime() ? createdAt : startDate;

        // if endDate is later than today, simply use today as the last day
        // because it doesn't make sense to calculate the consistency of the
        // days that not happened yet
        // for example, we're still wednesday, so no need to count the consistency
        // until the end of the week, when the dataKey is "this_week"
        const today = new Date(new Date().setHours(23, 59, 59, 1000));
        let endDate = rangeDate.value.end;
        endDate = today.getTime() < endDate.getTime() ? today : endDate;

        const oneDay = 1000 * 60 * 60 * 24; // in ms
        totalDays += (endDate.getTime() - startDate.getTime()) / oneDay;
      }

      let consistency = 0;

      if (timeRange.value === ReportsTimeRange.ALL) {
        // Just show the raw total count
        consistency = totalGroupCheckIns;
      } else {
        // calculate > 100% without breaking.
        // sometimes when a habit frequency is more than 1, it's possible the done_date
        // that being checked in is also including tomorrow or even more, that's why
        // the percentage can be more than 100 when we just count the total days
        // up to today
        // for example, a habit has frequency of 3, then we immediately checked in.
        // the totalDays would be only 1, but  the total checkIns is 3.
        // without the following code, the consistency would be 300%
        consistency = Math.round((totalGroupCheckIns / totalDays) * 100);
        consistency = Math.min(consistency, 100);
      }

      return {
        name: group.habits_group_title,
        consistency: consistency
      };
    });
  });

  const activePeaks = habitsProductivityPeaks?.[timeRange.value] || {
    peak_hours: "Loading...",
    peak_days: "Loading..."
  };

  const monthlyConsistencyData = habitsMonthlyConsistency.map((item) => {
    // Construct a local date so the label keeps the month supplied by the backend.
    const [year, month] = item.month.split("-").map(Number);
    const date = new Date(year, month - 1, 1);
    const monthLabel = date.toLocaleString('default', { month: 'short' });

    return {
      month: monthLabel,
      // Map backend key to frontend key, and round it so the UI shows "36%" instead of "35.51%"
      rate: Math.round(item.consistency_percentage)
    };
  });

  // The backend sorts newest-to-oldest (July -> Feb). 
  // Heatmaps usually read left-to-right chronologically, so we reverse it.
  const chronologicalData = monthlyConsistencyData.reverse();

  const habitsWeeklyData = useComputed(() => {
    const rawData = habitsWeeklyConsistency[timeRange.value] || [];
    return rawData.map((item: any) => ({
      rate: Math.round(item.consistency_rate || 0),
      day: item.day_of_week ? item.day_of_week.slice(0, 3) : undefined,
    }));
  });

  return (
    <div className="bg-white py-4 sm:py-6 px-4 sm:px-8 w-full max-w-7xl mx-auto text-slate-800">
      <div className="flex flex-col md:flex-row md:items-center justify-between mb-5 gap-4 sm:gap-6">
        <div className="flex flex-col">
          <h1 className="text-[25px] text-background font-semibold">
            Habit Progress
          </h1>
          <div className="flex items-center space-x-1 sm:space-x-2 text-xs sm:text-sm text-hover flex-wrap">
            <span className="font-semibold">
              {formattingDateTask(rangeDate.value.start.toLocaleDateString("en-CA"))}
            </span>
            <span className="text-background">&rarr;</span>
            <span className="font-semibold">
              {formattingDateTask(rangeDate.value.end.toLocaleDateString("en-CA"))}
            </span>
          </div>
        </div>

        <TimeToggle timeRange={timeRange.value} setTimeRange={setTimeRage} />
      </div>

      <section className="grid grid-cols-1 lg:grid-cols-2 gap-4 sm:gap-6 mb-5">
        {/* Best/Worst Habits */}
        <div className="bg-white rounded-xl shadow-sm p-4 sm:p-6 flex flex-col justify-center min-h-40">
          <h3 className="text-lg sm:text-xl font-semibold text-gray-500 mb-4">
            Best & Worst Habits
          </h3>

          <div className="flex justify-between items-start gap-2 sm:gap-4">
            {/* Best Habits Column */}
            <div className="flex-1 overflow-hidden">
              <p className="text-sm sm:text-base text-gray-600 font-medium mb-2">Best</p>
              <div className="max-h-34 overflow-y-auto pr-1 sm:pr-2">
                <HabitPerformanceList
                  habits={currentBestWorstStats.best_habits}
                  type="best"
                  startDate={rangeDate.value.start}
                  endDate={rangeDate.value.end}
                />
              </div>
            </div>

            {/* Worst Habits Column */}
            <div className="flex-1 text-right overflow-hidden">
              <p className="text-sm sm:text-base text-gray-600 font-medium mb-2">Worst</p>
              <div className="max-h-34 overflow-y-auto pl-1 sm:pl-2">
                <HabitPerformanceList
                  habits={currentBestWorstStats.worst_habits}
                  type="worst"
                  startDate={rangeDate.value.start}
                  endDate={rangeDate.value.end}
                />
              </div>
            </div>

          </div>
        </div>

        {/* Group Performance */}
        <div className="bg-white rounded-xl shadow-sm p-4 sm:p-6">
          <h3 className="text-lg sm:text-xl font-semibold text-gray-500 mb-4">
            Group Performance
          </h3>
          <div className="space-y-3 max-h-40 overflow-y-auto pr-2
                  [&::-webkit-scrollbar]:w-1.5
                  [&::-webkit-scrollbar-track]:bg-slate-50
                  [&::-webkit-scrollbar-thumb]:bg-slate-300
                  [&::-webkit-scrollbar-thumb]:rounded-full">
            {groupPerformance.value.map((group, i) => (
              <div key={i}>
                <div className="flex justify-between text-xs sm:text-sm mb-1.5 gap-2">
                  <span className="font-medium truncate">{group.name}</span>

                  <span className="text-blue-600 font-bold shrink-0">
                    {timeRange.value === ReportsTimeRange.ALL
                      ? `${group.consistency} Total`
                      : `${group.consistency}%`}
                  </span>
                </div>

                {timeRange.value !== ReportsTimeRange.ALL
                  ? <ProgressBar value={group.consistency} />
                  : <hr />
                }
              </div>
            ))}
          </div>
        </div>
      </section>

      <section className="grid grid-cols-1 lg:grid-cols-2 gap-4 sm:gap-6 mb-5">
        <div className="bg-white rounded-xl shadow-sm p-4 sm:p-6">
          <h3 className="text-lg sm:text-xl font-semibold text-gray-500 mb-4">Weekly Heatmap</h3>
          <HeatmapGrid data={habitsWeeklyData.value} />
        </div>

        {/* Monthly Consistency */}
        <div className="bg-white rounded-xl shadow-sm p-4 sm:p-6">
          <h3 className="text-lg sm:text-xl font-semibold text-gray-500 mb-4">Monthly Consistency</h3>
          <HeatmapGrid data={chronologicalData} />
        </div>
      </section>

      <section className="grid grid-cols-1 lg:grid-cols-2 gap-4 sm:gap-6">
        <div className="bg-white rounded-xl shadow-sm p-4 sm:p-6 max-h-none sm:max-h-55">
          <h3 className="text-lg sm:text-xl font-semibold text-gray-500 mb-4">Productivity Peaks</h3>
          <div className="space-y-3">
            <div className="flex justify-between items-center p-3 bg-blue-50 rounded-lg text-sm sm:text-base">
              <span className="font-medium">Peak Hours</span>
              <span className="text-blue-600 font-semibold">{activePeaks.peak_hours}</span>
            </div>
            <div className="flex justify-between items-center p-3 bg-green-50 rounded-lg text-sm sm:text-base">
              <span className="font-medium">Peak Days</span>
              <span className="text-green-600 font-semibold">{activePeaks.peak_days}</span>
            </div>
          </div>
        </div>

        <div className="max-h-none sm:max-h-55 flex flex-col">
          <div class="flex flex-col sm:flex-row justify-start sm:justify-between items-start sm:items-center mb-4 gap-1 sm:gap-0">
            <h3 class="text-lg sm:text-xl font-semibold text-gray-500">Habit Tracker</h3>
            <span class="text-xs sm:text-sm text-gray-500">{habitsDoneToday.length} habits done today</span>
          </div>
          <div class="space-y-3 sm:space-y-4 flex-1 overflow-y-auto pr-1">
            {habitsDoneToday.map((habit) => (
              <HabitStreak
                key={habit.habit_id}
                title={habit.habit_title}
                icon={habit.habit_icon}
                bestStreak={habit.best_streak}
              />
            ))}
          </div>
        </div>
      </section>
    </div>
  );
}
