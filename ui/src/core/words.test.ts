import { expect, test } from "vitest";
import type { Check } from "./jobs";
import {
  deviceName,
  foldedWords,
  foundTime,
  markedPieces,
  momentWords,
  queueLine,
  requestWords,
  sizeWords,
  shortDay,
  sinceWords,
  statusLine,
  timeBeside,
  verdictLine,
} from "./words";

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
  ["open_site", "shoes", "Open this website"],
  ["send_mail", "send_mail · shoes", "Allow this call"],
])("a request to use %s names the call", (tool, call, allow) => {
  expect(requestWords({ ...check, tool })).toMatchObject({ call, allow });
});

test.each([
  ["web_search", "Allow this web search?"],
  ["read_page", "Allow this web page?"],
  ["run_command", "Allow this command?"],
  ["open_site", "Open this website to commands?"],
  ["other", "Allow this call?"],
])("with the safety check off, a %s call asks %s", (tool, question) => {
  expect(requestWords({ ...check, tool, verdict: "unchecked" })).toEqual({
    question,
    call: check.call,
    allow: "Allow",
    deny: "Deny",
  });
});

test.each([
  [0, "0 bytes"],
  [1, "1 byte"],
  [999, "999 bytes"],
  [1000, "1 KB"],
  [4321, "4 KB"],
  [999_999, "1 MB"],
  [2_120_000, "2.1 MB"],
  [100_000_000, "100 MB"],
])("%i bytes read %s", (bytes, words) => {
  expect(sizeWords(bytes)).toBe(words);
});

test.each([
  [{ verdict: "allowed" }, "Allowed by the safety check."],
  [{ verdict: "refused" }, "Refused by the safety check."],
  [{ verdict: "refused", waiting: true }, undefined],
  [{ verdict: "refused", answer: "allowed" }, "You allowed this."],
  [{ verdict: "unclear", answer: "denied" }, "You denied this."],
  [{ verdict: "unchecked", answer: "allowed" }, "You allowed this."],
  [{ verdict: "unchecked" }, undefined],
] as const)("the verdict %o reads %s", (change, words) => {
  expect(verdictLine({ ...check, ...change })).toBe(words);
});

test.each([
  [2, 3, undefined],
  [
    3,
    3,
    "3 chats are working, which is the limit in Settings. This one starts when one of them finishes.",
  ],
  [
    1,
    1,
    "1 chat is working, which is the limit in Settings. This one starts when it finishes.",
  ],
  [
    5,
    3,
    "5 chats are working and the limit in Settings is 3. This one starts when enough of them finish.",
  ],
])("a queued job behind %i of %i says why", (working, limit, words) => {
  expect(queueLine(working, limit)).toBe(words);
});

test.each([
  [new Date(2027, 0, 1, 9, 14), "today at 09:14"],
  [new Date(2026, 11, 31, 21, 30), "yesterday at 21:30"],
  [new Date(2027, 0, 2, 9, 14), "tomorrow at 09:14"],
  [new Date(2026, 11, 28, 9, 14), "on 28 December 2026 at 09:14"],
])("%s reads %s", (moment, words) => {
  expect(momentWords(moment, now)).toBe(words);
});

test.each([
  [new Date(2027, 0, 1, 13, 59), "just now"],
  [new Date(2027, 0, 1, 13, 55), "5 minutes ago"],
  [new Date(2027, 0, 1, 12, 50), "1 hour ago"],
  [new Date(2027, 0, 1, 11, 30), "2 hours ago"],
  [new Date(2026, 11, 31, 22, 5), "yesterday at 22:05"],
])("%s was %s", (moment, words) => {
  expect(sinceWords(moment, now)).toBe(words);
});

test.each([
  [
    "Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:146.0) Gecko/20100101 Firefox/146.0",
    "Firefox on Windows",
  ],
  [
    "Mozilla/5.0 (iPhone; CPU iPhone OS 18_7 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Mobile/15E148 Safari/604.1",
    "Safari on iPhone",
  ],
  [
    "Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Mobile Safari/537.36",
    "Chrome on Android",
  ],
  [
    "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36 Edg/143.0.0.0",
    "Edge on Windows",
  ],
  [
    "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Safari/605.1.15",
    "Safari on Mac",
  ],
  ["curl/8.17.0", "Unknown browser"],
])("%s is %s", (userAgent, name) => {
  expect(deviceName(userAgent)).toBe(name);
});

test.each([
  [200, ["done"], "1 sec · 1 step"],
  [42_000, ["done", "done"], "42 sec · 2 steps"],
  [360_000, ["done", "failed"], "6 min · 2 steps · 1 failed"],
  [3_600_000, ["done"], "1 hr · 1 step"],
  [7_500_000, ["done"], "2 hr 5 min · 1 step"],
] as const)("%i ms of steps %o fold into %s", (took, states, words) => {
  const steps = states.map((state) => ({
    id: state,
    description: "",
    command: "ls",
    state,
  }));
  expect(foldedWords(took, steps)).toBe(words);
});

test.each([
  ["running", at(2027, 0, 1, 13, 56), "4 min"],
  ["running", at(2027, 0, 1, 14, 0), undefined],
  ["waiting", at(2027, 0, 1, 10, 12), undefined],
  ["done", at(2027, 0, 1, 10, 12), "10:12"],
  ["failed", at(2026, 11, 30, 10, 12), "30 Dec"],
] as const)(
  "the time beside a %s chat of %s is %s",
  (status, moment, words) => {
    expect(timeBeside(status, moment, now)).toBe(words);
  },
);

test("the words looked for are marked wherever they are", () => {
  expect(markedPieces("Two Dryers (new)", "dryer (new")).toEqual([
    { text: "Two ", found: false },
    { text: "Dryer", found: true },
    { text: "s ", found: false },
    { text: "(new", found: true },
    { text: ")", found: false },
  ]);
  expect(markedPieces("Dryers", "")).toEqual([
    { text: "Dryers", found: false },
  ]);
});

test("a found chat shows the time today and the day before that", () => {
  expect(foundTime(at(2027, 0, 1, 10, 8), now)).toBe("10:08");
  expect(foundTime(at(2026, 11, 28, 10, 8), now)).toBe("28 December 2026");
  expect(shortDay(new Date(at(2027, 0, 1, 10, 8)), now)).toBe("Today");
});
