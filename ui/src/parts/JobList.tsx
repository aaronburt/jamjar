import { useRef, useState } from "react";
import type { Job } from "../core/jobs";
import { statusLine, statusWord, isEnded } from "../core/words";
import { Button } from "./Button";
import { FieldError } from "./Field";
import { Lid } from "./Lid";
import { Link } from "./Link";
import { useNow } from "./useNow";

interface JobListProps {
  jobs: Job[];
  currentID?: number;
  onOlder?: () => Promise<string | undefined>;
}

export function JobList({ jobs, currentID, onOlder }: JobListProps) {
  const now = useNow();
  const list = useRef<HTMLUListElement>(null);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();

  const showOlder = async (read: () => Promise<string | undefined>) => {
    const shown = jobs.length;
    setBusy(true);
    const refused = await read();
    setBusy(false);
    setProblem(refused);
    if (refused === undefined) {
      list.current?.querySelectorAll("a")[shown]?.focus();
    }
  };

  if (jobs.length === 0) {
    return (
      <p className="px-3 text-small text-ink-muted">
        No chats yet. Chats you start are listed here, newest first.
      </p>
    );
  }
  return (
    <div className="flex flex-col gap-3">
      <ul ref={list} className="flex flex-col gap-1">
        {jobs.map((job) => (
          <li key={job.id}>
            <Link
              to={`/chats/${job.id}`}
              jam={job.jam}
              current={job.id === currentID}
              className={`flex items-center gap-3 rounded-xl p-2 pr-5 text-ink no-underline hover:bg-surface-hover ${job.id === currentID ? "bg-page" : ""}`}
            >
              <Lid status={job.status} size="medium" />
              <span className="flex min-w-0 flex-col">
                <span
                  className={`text-ui wrap-anywhere ${job.id === currentID ? "font-bold" : "font-semibold"}`}
                >
                  {job.title}
                </span>
                <span className="text-small text-ink-muted">
                  {statusLine(job.status, job.updated_at, now)}
                </span>
              </span>
            </Link>
          </li>
        ))}
      </ul>
      {onOlder ? (
        <Button
          type="button"
          kind="secondary"
          busy={busy}
          onPress={() => void showOlder(onOlder)}
        >
          Show older chats
        </Button>
      ) : null}
      {problem ? <FieldError>{problem}</FieldError> : null}
    </div>
  );
}

export const settingsLink =
  "inline-flex min-h-control flex-none items-center rounded-sm text-ui underline underline-offset-4";

interface JobBarProps {
  jobs: Job[];
  currentID?: number;
  showSettings: boolean;
  atSettings: boolean;
}

export function JobBar({
  jobs,
  currentID,
  showSettings,
  atSettings,
}: JobBarProps) {
  const active = jobs.filter(
    (job) => !isEnded(job.status) && job.id !== currentID,
  );
  return (
    <nav
      aria-label="Chats"
      className="flex flex-none items-center justify-between gap-3 bg-surface px-5 py-2 wide:hidden"
    >
      <Link
        to="/chats"
        className="inline-flex min-h-control flex-none items-center rounded-sm text-ui font-semibold no-underline"
      >
        All chats
      </Link>
      {active.length > 0 ? (
        <ul
          aria-label="Other chats in progress"
          className="flex overflow-x-auto"
        >
          {active.map((job) => (
            <li key={job.id}>
              <Link
                to={`/chats/${job.id}`}
                jam={job.jam}
                className="inline-flex size-control items-center justify-center rounded-pill"
              >
                <Lid status={job.status} size="small" />
                <span className="sr-only">
                  {job.title}, {statusWord(job.status)}
                </span>
              </Link>
            </li>
          ))}
        </ul>
      ) : null}
      {showSettings ? (
        <Link
          to="/settings"
          current={atSettings}
          className={`${settingsLink} ${atSettings ? "font-bold" : ""}`}
        >
          Settings
        </Link>
      ) : null}
    </nav>
  );
}
