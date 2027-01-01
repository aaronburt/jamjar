import { expect, test } from "vitest";
import type { Check } from "./jobs";
import { requestWords, statusLine, verdictLine } from "./words";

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

const check: Check = {
  id: 1,
  message_id: 2,
  step_id: "a",
  tool: "web_search",
  call: "shoes",
  reason: "Find shoes",
  verdict: "refused",
  note: "",
  waiting: false,
  answer: "",
  created_at: "2027-01-01T12:00:00Z",
};

test.each([
  ["web_search", "Web search · “shoes”", "Allow this search"],
  ["read_page", "Web page · shoes", "Allow this page"],
  ["send_mail", "send_mail · shoes", "Allow this call"],
])("a request to use %s names the call", (tool, call, allow) => {
  expect(requestWords({ ...check, tool })).toMatchObject({ call, allow });
});

test.each([
  [{ verdict: "allowed" }, "Allowed by the safety check."],
  [{ verdict: "refused" }, "Refused by the safety check."],
  [{ verdict: "refused", waiting: true }, undefined],
  [{ verdict: "refused", answer: "allowed" }, "You allowed this."],
  [{ verdict: "unclear", answer: "denied" }, "You denied this."],
] as const)("the verdict %o reads %s", (change, words) => {
  expect(verdictLine({ ...check, ...change })).toBe(words);
});
