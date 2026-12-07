import { useComputed, useSignal } from "@preact/signals";
import type { ReadonlySignal } from "@preact/signals";
import { addDays, startOfWeek } from "date-fns";
import { useEffect } from "preact/hooks";

import { daysName } from "../constants";
import { formattingDateObj } from "../utils";
import type { Task } from "./types";

export function TaskRhythm({ finishedTasks }: { finishedTasks: ReadonlySignal<Task[]> }) {
  const now = useSignal(new Date());

  useEffect(() => {
    let timer: number;
    function refreshDay() {
      const current = new Date();
      const tomorrow = new Date(current.getFullYear(), current.getMonth(), current.getDate() + 1);
      now.value = current;
      timer = window.setTimeout(refreshDay, tomorrow.getTime() - current.getTime());
    }

    refreshDay();
    return () => window.clearTimeout(timer);
  }, [now]);

  const week = useComputed(() => {
    const today = formattingDateObj(now.value);
    const monday = startOfWeek(now.value, { weekStartsOn: 1 });
    const days = Array.from({ length: 7 }, (_, index) => {
      const day = addDays(monday, index);
      return { date: formattingDateObj(day), name: daysName[day.getDay()], count: 0 };
    });
    const daysByDate = new Map(days.map(day => [day.date, day]));

    for (const task of finishedTasks.value) {
      if (!task.done_date) continue;
      const date = formattingDateObj(new Date(task.done_date * 1000));
      const day = daysByDate.get(date);
      if (day && date <= today) day.count++;
    }

    return {
      days,
      today,
      todayCount: daysByDate.get(today)?.count ?? 0,
      maxCount: Math.max(1, ...days.map(day => day.count)),
    };
  });

  const { days, today, todayCount, maxCount } = week.value;
  return (
    <section class="min-w-0 rounded-xl border border-sky-200 bg-sky-50 p-4 shadow-sm sm:p-5" aria-labelledby="focus-rhythm-heading">
      <div class="flex flex-wrap items-baseline justify-between gap-x-3">
        <h3 id="focus-rhythm-heading" class="text-lg font-semibold text-slate-800">Rhythm</h3>
        <p class="text-sm font-semibold text-teal-800">{todayCount} today</p>
      </div>
      <figure aria-labelledby="focus-rhythm-caption">
        <figcaption id="focus-rhythm-caption" class="text-sm/4 text-slate-600">Tasks finished this week</figcaption>
        <ul class="mt-3 grid grid-cols-7 gap-1" role="list">
          {days.map(({ date, name, count }) => {
            const isToday = date === today;
            const upcoming = date > today;
            const timing = isToday ? ", today" : upcoming ? ", upcoming" : "";
            return (
              <li
                key={date}
                class={`grid min-w-0 grid-rows-[auto_5.75rem_auto] justify-items-center gap-1 text-xs tabular-nums ${isToday ? "font-semibold text-teal-800" : upcoming ? "text-slate-500" : "text-slate-700"}`}
                aria-current={isToday ? "date" : undefined}
                aria-label={`${name}${timing}, ${count} ${count === 1 ? "task" : "tasks"} finished`}
              >
                <span class="max-w-full self-end text-sm/4 wrap-anywhere" aria-hidden="true">{count}</span>
                <span
                  class={`min-h-1 w-4 max-w-full self-end rounded-xs ${isToday ? "bg-teal-600" : upcoming ? "bg-slate-200" : "bg-slate-400"}`}
                  style={{ height: `${count / maxCount * 100}%` }}
                  aria-hidden="true"
                />
                <abbr title={name} class="no-underline" aria-hidden="true">{name.slice(0, 3)}</abbr>
              </li>
            );
          })}
        </ul>
      </figure>
    </section>
  );
}
