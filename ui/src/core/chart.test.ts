import { expect, test } from "vitest";
import { chartValue, marksFor, readChart, valueAxis } from "./chart";

const written = {
  type: "bar",
  title: "Running cost a year",
  unit: "£",
  labels: ["Bosch", "Beko"],
  series: [{ name: "Cost", values: [57, 71] }],
};
const read = (change: object = {}) =>
  readChart(JSON.stringify({ ...written, ...change }));
const many = (count: number) =>
  Array.from({ length: count }, (_, place) => place + 1);

test("a chart is read from its JSON", () => {
  expect(read()).toEqual(written);
});

test("years can be labels, and the title and unit can be left out", () => {
  expect(
    read({ title: undefined, unit: undefined, labels: [2025, 2026] }),
  ).toMatchObject({ title: "Chart", unit: "", labels: ["2025", "2026"] });
});

test.each([
  ["half-written JSON", '{"type":"bar","lab'],
  ["a list", "[]"],
  ["nothing", "null"],
])("%s is no chart", (_, text) => {
  expect(readChart(text)).toBeUndefined();
});

test.each<[string, object]>([
  ["an unknown type", { type: "radar" }],
  ["no labels", { labels: [], series: [{ name: "Cost", values: [] }] }],
  ["a value too few", { series: [{ name: "Cost", values: [57] }] }],
  ["a value in words", { series: [{ name: "Cost", values: [57, "71"] }] }],
  ["no series", { series: [] }],
  ["no numbers at all", { series: [{ name: "Cost", values: [null, null] }] }],
  [
    "six series",
    { series: many(6).map((name) => ({ name: `${name}`, values: [1, 2] })) },
  ],
  [
    "61 bars",
    { labels: many(61), series: [{ name: "Cost", values: many(61) }] },
  ],
  [
    "a pie with a negative part",
    { type: "pie", series: [{ name: "Cost", values: [5, -1] }] },
  ],
  [
    "a pie with a missing part",
    { type: "pie", series: [{ name: "Cost", values: [5, null] }] },
  ],
  [
    "a pie of nothing",
    { type: "pie", series: [{ name: "Cost", values: [0, 0] }] },
  ],
  [
    "a pie of two series",
    { type: "pie", series: [written.series[0], written.series[0]] },
  ],
])("%s is no chart", (_, change) => {
  expect(read(change)).toBeUndefined();
});

test("a pie of more than five parts and a line of one point become bars", () => {
  const parts = { labels: many(6), series: [{ name: "", values: many(6) }] };
  expect(read({ type: "pie", ...parts })?.type).toBe("bar");
  expect(
    read({
      type: "line",
      labels: ["May"],
      series: [{ name: "", values: [1] }],
    })?.type,
  ).toBe("bar");
});

test.each([
  [1234.5, "£", "£1,234.50"],
  [49.999, "£", "£50"],
  [-0.5, "£", "−£0.50"],
  [0.004, "$", "$0.004"],
  [49.5, "kWh", "49.5 kWh"],
  [-5, "£", "−£5"],
  [12, "%", "12%"],
  [57, "kWh", "57 kWh"],
  [0.0123456, "", "0.0123"],
  [null, "£", "None given"],
])("%s with the unit %j reads %s", (value, unit, expected) => {
  expect(chartValue(value, unit)).toBe(expected);
});

test.each([
  [[3, 97], { from: 0, to: 100, marks: [0, 50, 100] }],
  [[980, 1020], { from: 980, to: 1020, marks: [980, 990, 1000, 1010, 1020] }],
  [[-20, 30], { from: -20, to: 40, marks: [-20, 0, 20, 40] }],
  [[7, 7], { from: 6, to: 8, marks: [6, 6.5, 7, 7.5, 8] }],
])("the axis for %j has round marks", (values, expected) => {
  expect(valueAxis(values)).toEqual(expected);
});

test("the marks under a line are evenly spread and fit the room", () => {
  expect(marksFor(["1", "2", "3"], 600)).toEqual([0, 1, 2]);
  const months = many(8).map((month) => `Month ${month}`);
  expect(marksFor(months, 560)).toEqual([0, 2, 4, 6]);
  expect(marksFor(months, 210)).toEqual([0, 7]);
});
