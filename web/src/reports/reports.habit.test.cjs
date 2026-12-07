const assert = require("node:assert/strict");
const { test } = require("node:test");
const path = require("node:path");
const fs = require("node:fs");
const vm = require("node:vm");
const Module = require("node:module");
const { buildSync } = require("esbuild");
const signals = require("@preact/signals");

const filename = path.resolve(__dirname, "reports.habit.tsx");
const result = buildSync({
  entryPoints: [filename], bundle: true, write: false, platform: "node", format: "cjs",
  jsx: "automatic", jsxImportSource: "preact", external: ["@preact/signals"],
});
const compiled = new Module(filename, module);
compiled.paths = module.paths;
compiled._compile(result.outputFiles[0].text, filename);
const { HabitsReports } = compiled.exports;

function nodes(node, predicate) {
  if (Array.isArray(node)) return node.flatMap(child => nodes(child, predicate));
  if (!node?.props) return [];
  return [...(predicate(node) ? [node] : []), ...nodes(node.props.children, predicate)];
}

function textContent(node) {
  if (Array.isArray(node)) return node.map(textContent).join("");
  if (node?.props) return textContent(node.props.children);
  return node == null ? "" : String(node);
}

function habitReport(props = {}) {
  return HabitsReports({
    habitsDoneToday: [], habitsBestWorstStats: {}, habitsGroupStats: [],
    habitsProductivityPeaks: {}, habitsWeeklyConsistency: {}, habitsMonthlyConsistency: [],
    ...props,
  });
}

for (const timezone of ["America/New_York", "Pacific/Honolulu", "Asia/Jakarta"]) {
  test(`habit count and historical streak labels in ${timezone}`, t => {
    const previousTZ = process.env.TZ;
    process.env.TZ = timezone;
    t.after(() => {
      if (previousTZ === undefined) delete process.env.TZ;
      else process.env.TZ = previousTZ;
    });
    t.mock.method(signals, "useComputed", signals.computed);
    t.mock.method(signals, "useSignal", signals.signal);
    t.mock.timers.enable({ apis: ["Date"], now: Date.parse("2026-11-18T12:00:00Z") });
    const sqlite = date => date.toISOString().slice(0, 19).replace("T", " ");
    const tree = habitReport({
      habitsBestWorstStats: { Week: { best_habits: [
        { habit_id: 1, habit_title: "New habit", created_at: sqlite(new Date(2026, 10, 18)), count: 1 },
      ], worst_habits: [] } },
      habitsDoneToday: [{ habit_id: 1, habit_title: "Streak", best_streak: 3, current_streak: 1, frequency: 7 }],
    });
    const performance = nodes(tree, node => node.type.name === "HabitPerformanceList")[0];
    assert.match(textContent(performance.type(performance.props)), /100%\(1 day\)/);
    const tracker = nodes(tree, node => node.type.name === "HabitStreak")[0];
    assert.match(textContent(tracker.type(tracker.props)), /Best streak: 3 days/);
  });
}

test("All displays raw credits without a percentage or progress bar", t => {
  t.mock.method(signals, "useComputed", signals.computed);
  t.mock.method(signals, "useSignal", () => signals.signal("All"));
  const tree = habitReport({
    habitsGroupStats: [{ habits_group_title: "Credits", habits: [{ all_time: 9 }] }],
    habitsBestWorstStats: { All: { best_habits: [{ count: 9, eligible_days: 0 }], worst_habits: [] } },
  });
  assert.match(textContent(tree), /9 Total/);
  assert.equal(nodes(tree, node => node.type.name === "ProgressBar").length, 0);
  const performance = nodes(tree, node => node.type.name === "HabitPerformanceList")[0];
  const label = textContent(performance.type(performance.props));
  assert.match(label, /9 times/);
  assert.ok(!label.includes("%"));
});

for (const timezone of ["America/New_York", "Pacific/Honolulu", "Asia/Jakarta"]) {
  test(`monthly labels retain backend months in ${timezone}`, t => {
    const previousTZ = process.env.TZ;
    process.env.TZ = timezone;
    t.after(() => {
      if (previousTZ === undefined) delete process.env.TZ;
      else process.env.TZ = previousTZ;
    });
    t.mock.method(signals, "useComputed", signals.computed);
    t.mock.method(signals, "useSignal", signals.signal);
    t.mock.timers.enable({ apis: ["Date"], now: Date.parse("2026-11-18T12:00:00Z") });
    const tree = HabitsReports({
      habitsDoneToday: [], habitsBestWorstStats: {}, habitsGroupStats: [],
      habitsProductivityPeaks: {}, habitsWeeklyConsistency: {},
      habitsMonthlyConsistency: [
        { month: "2026-11", consistency_percentage: 80 },
        { month: "2026-10", consistency_percentage: 60 },
      ],
    });
    const monthlyGrid = nodes(tree, node => node.props.data?.[0]?.month)[0];
    const label = month => new Date(2026, month - 1, 1).toLocaleString("default", { month: "short" });
    assert.deepEqual(monthlyGrid.props.data, [
      { month: label(10), rate: 60 },
      { month: label(11), rate: 80 },
    ]);
  });
}

const template = fs.readFileSync(path.resolve(__dirname, "../../templates/reports/reports.html"), "utf8");
const timezoneScript = template.match(/<script>([\s\S]*?)<\/script>/)[1];
for (const [offsetMinutes, expected] of [
  [-210, "-03:30"], [-570, "-09:30"], [-300, "-05:00"],
  [345, "+05:45"], [420, "+07:00"], [0, "+00:00"],
]) {
  test(`timezone cookie formats ${expected} and reloads only when needed`, () => {
    const document = { cookie: "" };
    let reloads = 0;
    const window = { location: { reload: () => reloads++ } };
    const FakeDate = class { getTimezoneOffset() { return -offsetMinutes; } };
    vm.runInNewContext(timezoneScript, { Date: FakeDate, document, window });
    assert.ok(document.cookie.startsWith(`tz_offset=${expected};`), document.cookie);
    assert.equal(reloads, 1);
    vm.runInNewContext(timezoneScript, { Date: FakeDate, document, window });
    assert.equal(reloads, 1);
  });
}
