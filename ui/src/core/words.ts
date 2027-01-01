import type { Check, Job, JobStatus } from "./jobs";

const words: Record<JobStatus, string> = {
  queued: "Queued",
  running: "Working",
  waiting: "Waiting for you",
  done: "Done",
  failed: "Failed",
  stopped: "Stopped",
};

export function isEnded(status: JobStatus): boolean {
  return status === "done" || status === "failed" || status === "stopped";
}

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
  if (ended.toDateString() === now.toDateString()) {
    const time = ended.toLocaleTimeString("en-GB", {
      hour: "2-digit",
      minute: "2-digit",
    });
    return `${word} at ${time}`;
  }
  const day = ended.toLocaleDateString("en-GB", {
    day: "numeric",
    month: "long",
    year: ended.getFullYear() === now.getFullYear() ? undefined : "numeric",
  });
  return `${word} on ${day}`;
}

interface Request {
  question: string;
  call: string;
  allow: string;
}

export function requestWords(check: Check): Request {
  switch (check.tool) {
    case "web_search":
      return {
        question: "Let this chat search the web?",
        call: `Web search · “${check.call}”`,
        allow: "Allow this search",
      };
    case "read_page":
      return {
        question: "Let this chat open a web page?",
        call: `Web page · ${check.call}`,
        allow: "Allow this page",
      };
  }
  return {
    question: "Let this chat make this call?",
    call: `${check.tool} · ${check.call}`,
    allow: "Allow this call",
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
  return check.verdict === "allowed"
    ? "Allowed by the safety check."
    : "Refused by the safety check.";
}
