const assert = require("node:assert/strict");
const { beforeEach, test } = require("node:test");
const path = require("node:path");
const Module = require("node:module");
const { buildSync } = require("esbuild");
const signals = require("@preact/signals");

function loadComponent(file) {
  const filename = path.resolve(__dirname, file);
  const result = buildSync({
    entryPoints: [filename], bundle: true, write: false, platform: "node", format: "cjs",
    jsx: "automatic", jsxImportSource: "preact", external: ["@preact/signals"],
  });
  const compiled = new Module(filename, module);
  compiled.paths = module.paths;
  compiled._compile(result.outputFiles[0].text, filename);
  return compiled.exports;
}

const { habitDateKey, formattingDateObj } = loadComponent("../utils.ts");
const { HabitCard } = loadComponent("habits.card.tsx");
const { SummaryStats } = loadComponent("habits.stats.tsx");

beforeEach(t => {
  // Exercise the components' computed values and event handlers without a DOM.
  t.mock.method(signals, "useSignal", signals.signal);
  t.mock.method(signals, "useComputed", signals.computed);
  t.mock.timers.enable({ apis: ["Date"], now: Date.UTC(2026, 10, 11, 14, 30) });
});

function text(node) {
  if (node == null || typeof node === "boolean") return "";
  if (Array.isArray(node)) return node.map(text).join("");
  if (typeof node === "object") {
    if ("value" in node) return text(node.value);
    return text(node.props?.children);
  }
  return String(node);
}

function nodes(node, predicate) {
  if (Array.isArray(node)) return node.flatMap(child => nodes(child, predicate));
  if (!node?.props) return [];
  return [...(predicate(node) ? [node] : []), ...nodes(node.props.children, predicate)];
}

function habit(doneDates = {}, frequency = 1) {
  return {
    habit: { habit_id: 11, habits_group_id: 1, frequency, habit_title: "Read", habit_icon: "R", created_at: "2026-10-01 00:00:00" },
    done_dates: Object.fromEntries(doneDates.map?.(date => [date, { habit_date_id: 1, done_date: date }]) ?? Object.entries(doneDates)),
  };
}

function card(entry, range, parent = signals.signal([entry])) {
  return HabitCard({
    habitObj: entry, dateRange: signals.signal(range), habitsDoneDates: parent,
    errorMessage: signals.signal(""), showHabitDetails: signals.signal(0), isDemo: false,
  });
}

test("SQLite timestamps become local date keys; date-only keys stay literal", () => {
  for (const hour of [1, 23]) {
    const time = `${String(hour).padStart(2, "0")}:30:00`;
    const expected = formattingDateObj(new Date(Date.UTC(2026, 9, 21, hour, 30)));
    assert.equal(habitDateKey(`2026-10-21 ${time}`), expected);
    assert.equal(habitDateKey(`2026-10-21T${time}Z`), expected);
  }
  assert.equal(habitDateKey("2026-10-21"), "2026-10-21");
  assert.equal(habitDateKey(""), "");
});

test("streaks sort local date keys, respect the range, and preserve frequency", () => {
  const entry = habit(["2026-10-26", "2026-10-25", "2026-10-20", "2026-10-23", "2026-10-19", "2026-10-21", "2026-10-24", "2026-10-22"], 3);
  const range = Array.from({ length: 6 }, (_, i) => new Date(2026, 9, 20 + i));
  assert.match(text(card(entry, range)), /Best streak: 2 times/);
});

test("streaks include both range boundaries across daylight-saving changes", () => {
  for (const [month, firstDay] of [[2, 7], [10, 1]]) {
    const range = Array.from({ length: 3 }, (_, i) => new Date(2026, month, firstDay + i));
    const entry = habit(range.map(formattingDateObj).reverse());
    assert.match(text(card(entry, range)), /Best streak: 3 times/);
  }
});

test("check-in responses preserve three credited rows under local date keys", async t => {
  const timestamps = [9, 10, 11].map(day => `2026-11-${String(day).padStart(2, "0")} 23:30:00`);
  t.mock.method(globalThis, "fetch", async () => ({
    redirected: false,
    json: async () => ({ success: true, done_dates: Object.fromEntries(timestamps.map((date, i) => [date, 41 + i])) }),
  }));
  const entry = habit({}, 3);
  const parent = signals.signal([entry]);
  const range = Array.from({ length: 4 }, (_, i) => new Date(2026, 10, 9 + i));
  const tree = card(entry, range, parent);
  const button = nodes(tree, node => node.type === "button" && text(node) === "Check In")[0];
  assert.ok(button);
  await button.props.onClick();
  const completions = parent.value[0].done_dates;
  assert.equal(Object.keys(completions).length, 3);
  timestamps.forEach((timestamp, i) => {
    const key = formattingDateObj(new Date(Date.UTC(2026, 10, 9 + i, 23, 30)));
    assert.equal(completions[key].habit_date_id, 41 + i);
    assert.equal(completions[key].done_date, timestamp);
  });
});

function summary(entries, range) {
  const tree = SummaryStats({
    habitsDoneDates: signals.signal(entries), dateRange: signals.signal(range),
    hiddenHabitsGroup: signals.signal([]), calendarRange: signals.signal("1"),
  });
  return nodes(tree, node => node.type === "h2").map(text);
}

test("summary compares completion dates with the local creation date", () => {
  const entry = habit(["2026-11-11"]);
  entry.habit.created_at = "2026-11-10 23:30:00";
  const createdDay = new Date(Date.UTC(2026, 10, 10, 23, 30)).getDate();
  assert.deepEqual(summary([entry], [new Date(2026, 10, 10), new Date(2026, 10, 11)]), [createdDay === 11 ? "100%" : "50%", "1"]);
});

test("summary includes empty habits and finds the earliest credited day", () => {
  const range = [new Date(2026, 10, 10), new Date(2026, 10, 11)];
  assert.deepEqual(summary([habit(range.map(formattingDateObj)), habit()], range), ["50%", "0"]);
  const backfilled = habit(["2026-11-11", "2026-11-09", "2026-11-10"], 3);
  backfilled.habit.created_at = "2026-11-11 14:30:00";
  assert.deepEqual(summary([backfilled], [new Date(2026, 10, 9), ...range]), ["100%", "3"]);
});

test("best streak excludes future credits inside the selected month", () => {
  const entry = habit(["2026-11-08", "2026-11-09", "2026-11-13", "2026-11-14", "2026-11-15", "2026-11-16", "2026-11-17", "2026-11-18"]);
  const range = Array.from({ length: 30 }, (_, i) => new Date(2026, 10, i + 1));
  assert.match(text(card(entry, range)), /Best streak: 2 times/);
});

test("logging today blocks check-in even when its credit is in the future", () => {
  const entry = habit({ "2099-01-01": {
    habit_date_id: 41, done_date: "2099-01-01",
    check_in_created_at: "2026-11-11 14:30:00",
  }});
  const tree = card(entry, [new Date(2026, 10, 11)]);
  const button = nodes(tree, node => node.type === "button" && text(node) === "Done")[0];
  assert.ok(button);
  assert.equal(button.props.disabled, true);
});

test("button and icon share the pending guard; success blocks further requests", async t => {
  // Avoid waiting for the already-checked-in message timeout at the end.
  t.mock.method(globalThis, "setTimeout", () => 0);
  let resolveFetch;
  let requests = 0;
  t.mock.method(globalThis, "fetch", async (_url, options) => {
    requests++;
    assert.equal(JSON.parse(options.body).utc_offset_minutes, -new Date().getTimezoneOffset() || 0);
    return new Promise(resolve => { resolveFetch = resolve; });
  });
  const tree = card(habit(), [new Date(2026, 10, 11)]);
  const button = nodes(tree, node => node.type === "button" && text(node) === "Check In")[0];
  const icon = nodes(tree, node => node.type === "div" && node.props.title === "Click for today's check in!")[0];
  const pending = button.props.onClick();
  await icon.props.onClick();
  assert.equal(requests, 1);
  resolveFetch({ redirected: false, status: 200, json: async () => ({ success: true, done_dates: { "2099-01-01 12:00:00": 41 } }) });
  await pending;
  // Even a future-only response must not permit another logged action today.
  await icon.props.onClick();
  assert.equal(requests, 1);
});

test("failed requests release the pending guard and allow a retry", async t => {
  let requests = 0;
  t.mock.method(globalThis, "fetch", async () => {
    requests++;
    return { redirected: false, status: 500, json: async () => ({ success: false }) };
  });
  const tree = card(habit(), [new Date(2026, 10, 11)]);
  const button = nodes(tree, node => node.type === "button" && text(node) === "Check In")[0];
  await button.props.onClick();
  await button.props.onClick();
  assert.equal(requests, 2);
});

test("a conflict from another tab blocks further attempts in this card", async t => {
  t.mock.method(globalThis, "setTimeout", () => 0);
  let requests = 0;
  t.mock.method(globalThis, "fetch", async () => {
    requests++;
    return { redirected: false, status: 409, json: async () => ({ success: false }) };
  });
  const tree = card(habit(), [new Date(2026, 10, 11)]);
  const button = nodes(tree, node => node.type === "button" && text(node) === "Check In")[0];
  await button.props.onClick();
  await button.props.onClick();
  assert.equal(requests, 1);
});
