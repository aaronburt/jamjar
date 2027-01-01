import { expect, test } from "vitest";
import { statusLine } from "./words";

const now = new Date(2027, 0, 1, 14, 0);
const at = (...when: [number, number, number, number, number]) =>
  new Date(...when).toISOString();

test.each([
  ["queued", "Queued"],
  ["running", "Working"],
  ["waiting", "Waiting for you"],
] as const)("a %s job reads %s", (status, words) => {
  expect(statusLine(status, at(2027, 0, 1, 10, 12), now)).toBe(words);
});

test.each([
  ["done", "Done at 10:12"],
  ["failed", "Failed at 10:12"],
  ["stopped", "Stopped at 10:12"],
] as const)("a %s job that ended today reads %s", (status, words) => {
  expect(statusLine(status, at(2027, 0, 1, 10, 12), now)).toBe(words);
});

test("a job that ended on another day names the day", () => {
  expect(statusLine("done", at(2026, 11, 30, 10, 12), now)).toBe(
    "Done on 30 December 2026",
  );
  expect(statusLine("done", at(2027, 0, 1, 10, 12), new Date(2027, 2, 1))).toBe(
    "Done on 1 January",
  );
});
