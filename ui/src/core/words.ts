import type { JobStatus } from "./jobs";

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
