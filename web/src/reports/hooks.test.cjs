const assert = require("node:assert/strict");
const { test } = require("node:test");
const path = require("node:path");
const Module = require("node:module");
const { buildSync } = require("esbuild");
const signals = require("@preact/signals");

const filename = path.resolve(__dirname, "hooks.ts");
const result = buildSync({
  entryPoints: [filename], bundle: true, write: false, platform: "node", format: "cjs",
  external: ["@preact/signals"],
});
const compiled = new Module(filename, module);
compiled.paths = module.paths;
compiled._compile(result.outputFiles[0].text, filename);
const { useDateRange } = compiled.exports;

const cases = [
  ["America/New_York", "2026-11-01", "Week", "2026-11-01", "2026-11-07"],
  ["America/New_York", "2026-11-01", "Month", "2026-11-01", "2026-11-30"],
  ["America/New_York", "2027-01-01", "3 Months", "2027-01-01", "2027-03-31"],
  ["America/New_York", "2026-07-01", "6 Months", "2026-07-01", "2026-12-31"],
  ["America/New_York", "2027-01-01", "This Year", "2027-01-01", "2027-12-31"],
  ["America/New_York", "2026-11-12", "Last 7 days", "2026-11-06", "2026-11-12"],
  ["America/New_York", "2026-11-12", "Last 30 days", "2026-10-14", "2026-11-12"],
  ["America/New_York", "2026-11-12", "Last 90 days", "2026-08-15", "2026-11-12"],
  ["America/New_York", "2026-11-12", "Last 180 days", "2026-05-17", "2026-11-12"],
  ["Asia/Jakarta", "2026-11-12", "Last 7 days", "2026-11-06", "2026-11-12"],
  ["Asia/Kathmandu", "2026-11-01", "Month", "2026-11-01", "2026-11-30"],
];

for (const [timezone, today, range, expectedStart, expectedEnd] of cases) {
  test(`${timezone}: ${range} on ${today}`, t => {
    const previousTZ = process.env.TZ;
    process.env.TZ = timezone;
    t.after(() => {
      if (previousTZ === undefined) delete process.env.TZ;
      else process.env.TZ = previousTZ;
    });
    t.mock.method(signals, "useComputed", signals.computed);
    t.mock.timers.enable({ apis: ["Date"], now: Date.parse(`${today}T12:00:00Z`) });

    const { start, end } = useDateRange(signals.signal(range)).value;
    const key = date => [
      date.getFullYear(),
      String(date.getMonth() + 1).padStart(2, "0"),
      String(date.getDate()).padStart(2, "0"),
    ].join("-");
    assert.equal(key(start), expectedStart);
    assert.equal(key(end), expectedEnd);
    assert.equal(start.getHours(), 0);
    assert.equal(end.getHours(), 23);
  });
}
