import {
  commandTool,
  isEnded,
  siteTool,
  type Check,
  type Job,
  type JobStatus,
  type ShownStep,
} from "./jobs";

const words: Record<JobStatus, string> = {
  queued: "Queued",
  running: "Working",
  waiting: "Waiting for you",
  done: "Done",
  failed: "Failed",
  stopped: "Stopped",
};

export const pausedQuestion = "Keep going with this chat?";

export function isPaused(job: Job): boolean {
  return job.status === "waiting" && job.status_note.startsWith("Paused after");
}

export function queueLine(working: number, limit: number): string | undefined {
  if (working < limit) {
    return undefined;
  }
  if (working > limit) {
    return `${working} chats are working and the limit in Settings is ${limit}. This one starts when enough of them finish.`;
  }
  return working === 1
    ? "1 chat is working, which is the limit in Settings. This one starts when it finishes."
    : `${working} chats are working, which is the limit in Settings. This one starts when one of them finishes.`;
}

export function statusWord(status: JobStatus): string {
  return words[status];
}

export function statusLine(
  status: JobStatus,
  updatedAt: string,
  now: Date,
): string {
  const word = words[status];
  if (!isEnded(status)) {
    return word;
  }
  const ended = new Date(updatedAt);
  return ended.toDateString() === now.toDateString()
    ? `${word} at ${clockTime(ended)}`
    : `${word} on ${dayOf(ended, now)}`;
}

export function timeBeside(
  status: JobStatus,
  updatedAt: string,
  now: Date,
): string | undefined {
  const moment = new Date(updatedAt);
  if (status === "running") {
    const minutes = Math.floor((now.getTime() - moment.getTime()) / 60_000);
    return minutes < 1 ? undefined : durationWords(minutes * 60_000);
  }
  if (!isEnded(status)) {
    return undefined;
  }
  return moment.toDateString() === now.toDateString()
    ? clockTime(moment)
    : moment.toLocaleDateString("en-GB", { day: "numeric", month: "short" });
}

export function durationWords(milliseconds: number): string {
  const seconds = Math.max(1, Math.round(milliseconds / 1000));
  if (seconds < 60) {
    return `${seconds} sec`;
  }
  const minutes = Math.round(seconds / 60);
  if (minutes < 60) {
    return `${minutes} min`;
  }
  const hours = Math.floor(minutes / 60);
  return minutes % 60 === 0 ? `${hours} hr` : `${hours} hr ${minutes % 60} min`;
}

export function sizeWords(bytes: number): string {
  if (bytes < 1000) {
    return bytes === 1 ? "1 byte" : `${bytes} bytes`;
  }
  const kilobytes = Math.round(bytes / 1000);
  return kilobytes < 1000
    ? `${kilobytes} KB`
    : `${Number((bytes / 1_000_000).toFixed(1))} MB`;
}

export function countWords(count: number): string {
  return count === 1 ? "1 step" : `${count} steps`;
}

export function foldedWords(took: number, steps: ShownStep[]): string {
  const failed = steps.filter((step) => step.state === "failed").length;
  return [
    durationWords(took),
    countWords(steps.length),
    failed > 0 ? `${failed} failed` : "",
  ]
    .filter(Boolean)
    .join(" · ");
}

function clockTime(moment: Date): string {
  return moment.toLocaleTimeString("en-GB", {
    hour: "2-digit",
    minute: "2-digit",
  });
}

export function dayOf(moment: Date, now: Date): string {
  return moment.toLocaleDateString("en-GB", {
    day: "numeric",
    month: "long",
    year: moment.getFullYear() === now.getFullYear() ? undefined : "numeric",
  });
}

export function momentWords(moment: Date, now: Date): string {
  const near = [
    [-1, "yesterday"],
    [0, "today"],
    [1, "tomorrow"],
  ] as const;
  const found = near.find(([days]) => {
    const day = new Date(now);
    day.setDate(day.getDate() + days);
    return day.toDateString() === moment.toDateString();
  });
  const day = found ? found[1] : `on ${dayOf(moment, now)}`;
  return `${day} at ${clockTime(moment)}`;
}

export function sinceWords(moment: Date, now: Date): string {
  const minutes = Math.floor((now.getTime() - moment.getTime()) / 60_000);
  if (minutes < 2) {
    return "just now";
  }
  if (moment.toDateString() !== now.toDateString()) {
    return momentWords(moment, now);
  }
  if (minutes < 60) {
    return `${minutes} minutes ago`;
  }
  const hours = Math.floor(minutes / 60);
  return hours === 1 ? "1 hour ago" : `${hours} hours ago`;
}

const browsers: [RegExp, string][] = [
  [/Edg(e|A|iOS)?\//, "Edge"],
  [/OPR\//, "Opera"],
  [/SamsungBrowser\//, "Samsung Internet"],
  [/(Firefox|FxiOS)\//, "Firefox"],
  [/(Chrome|CriOS)\//, "Chrome"],
  [/Version\/.*Safari\//, "Safari"],
];

const systems: [RegExp, string][] = [
  [/iPhone/, "iPhone"],
  [/iPad/, "iPad"],
  [/Android/, "Android"],
  [/Windows/, "Windows"],
  [/CrOS/, "ChromeOS"],
  [/Macintosh/, "Mac"],
  [/Linux/, "Linux"],
];

export function deviceName(userAgent: string): string {
  const named = (list: [RegExp, string][]) =>
    list.find(([pattern]) => pattern.test(userAgent))?.[1];
  const browser = named(browsers);
  const system = named(systems);
  if (!system) {
    return browser ?? "Unknown browser";
  }
  return `${browser ?? "Unknown browser"} on ${system}`;
}

interface Request {
  question: string;
  call: string;
  allow: string;
  deny: string;
}

const uncheckedQuestions: Record<string, string> = {
  web_search: "Allow this web search?",
  read_page: "Allow this web page?",
  [commandTool]: "Allow this command?",
  [siteTool]: "Open this website to commands?",
};

export function requestWords(check: Check): Request {
  if (check.verdict === "unchecked") {
    return {
      question: uncheckedQuestions[check.tool] ?? "Allow this call?",
      call: check.call,
      allow: "Allow",
      deny: "Deny",
    };
  }
  const deny = "Deny and carry on";
  switch (check.tool) {
    case "web_search":
      return {
        question: "Let this chat search the web?",
        call: `Web search · “${check.call}”`,
        allow: "Allow this search",
        deny,
      };
    case "read_page":
      return {
        question: "Let this chat open a web page?",
        call: `Web page · ${check.call}`,
        allow: "Allow this page",
        deny,
      };
    case siteTool:
      return {
        question: "Open this website to commands?",
        call: check.call,
        allow: "Open this website",
        deny,
      };
    case commandTool:
      return {
        question: "Allow this command?",
        call: check.call,
        allow: "Allow this command",
        deny,
      };
  }
  return {
    question: "Let this chat make this call?",
    call: `${check.tool} · ${check.call}`,
    allow: "Allow this call",
    deny,
  };
}

export function verdictLine(check: Check): string | undefined {
  if (check.waiting) {
    return undefined;
  }
  if (check.answer !== "") {
    return check.answer === "allowed"
      ? "You allowed this."
      : "You denied this.";
  }
  if (check.verdict === "unchecked") {
    return undefined;
  }
  return check.verdict === "allowed"
    ? "Allowed by the safety check."
    : "Refused by the safety check.";
}

export function shortDay(moment: Date, now: Date): string {
  return moment.toDateString() === now.toDateString()
    ? "Today"
    : dayOf(moment, now);
}

export function foundTime(updatedAt: string, now: Date): string {
  const moment = new Date(updatedAt);
  return moment.toDateString() === now.toDateString()
    ? clockTime(moment)
    : dayOf(moment, now);
}

export interface Piece {
  text: string;
  found: boolean;
}

export function markedPieces(text: string, asked: string): Piece[] {
  const lookedFor = asked
    .split(/\s+/)
    .filter(Boolean)
    .toSorted((a, b) => b.length - a.length)
    .map((word) => word.replace(/[$()*+./?[\\\]^{|}-]/g, "\\$&"));
  if (lookedFor.length === 0) {
    return [{ text, found: false }];
  }
  return text
    .split(new RegExp(`(${lookedFor.join("|")})`, "giu"))
    .map((piece, place) => ({ text: piece, found: place % 2 === 1 }))
    .filter((piece) => piece.text !== "");
}
