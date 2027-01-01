import {
  CaretLeftIcon,
  GearSixIcon,
  PlusIcon,
  UserIcon,
  type Icon,
} from "@phosphor-icons/react";
import { useRef, useState, type ReactNode } from "react";
import type { Job, JobStatus } from "../core/jobs";
import { statusLine, statusWord, timeBeside } from "../core/words";
import { Button } from "./Button";
import { FieldError } from "./Field";
import { Lid } from "./Lid";
import { Link } from "./Link";
import { useNow } from "./useNow";

interface IconLinkProps {
  to: string;
  name: string;
  icon: Icon;
  current?: boolean;
}

export function IconLink({
  to,
  name,
  icon: Drawing,
  current = false,
}: IconLinkProps) {
  return (
    <Link
      to={to}
      name={name}
      current={current}
      className={`inline-flex size-control flex-none items-center justify-center rounded-md text-ink no-underline hover:bg-surface-hover ${current ? "bg-page" : ""}`}
    >
      <Drawing weight="bold" className="size-5" aria-hidden="true" />
    </Link>
  );
}

interface JobListProps {
  jobs: Job[];
  currentID?: string;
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
        {jobs.map((job) => {
          const current = job.id === currentID;
          return (
            <li key={job.id}>
              <Link
                to={`/chats/${job.id}`}
                jam={job.jam}
                current={current}
                hover={`${job.title}, ${statusLine(job.status, job.updated_at, now)}`}
                className={`flex h-12 items-center gap-3 rounded-md px-2 text-small text-ink no-underline -outline-offset-2 wide:h-control ${current ? "bg-page" : "hover:bg-surface-hover"}`}
              >
                <Lid status={job.status} size="small" />
                <span
                  className={`min-w-0 flex-1 truncate ${current || job.status === "waiting" ? "font-bold" : ""}`}
                >
                  {job.title}
                </span>
                <span className="sr-only">{statusWord(job.status)}</span>
                <span className="flex-none text-ink-muted tabular-nums">
                  {timeBeside(job.status, job.updated_at, now)}
                </span>
              </Link>
            </li>
          );
        })}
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

export function Owner({ atSettings }: { atSettings: boolean }) {
  return (
    <div className="flex flex-none items-center gap-3 border-t-2 border-hairline py-2 pr-2 pl-4">
      <span className="flex size-8 flex-none items-center justify-center rounded-pill bg-ink text-on-ink">
        <UserIcon weight="bold" className="size-5" aria-hidden="true" />
      </span>
      <span className="min-w-0 flex-1 text-small font-bold">You</span>
      <IconLink
        to="/settings"
        name="Settings"
        icon={GearSixIcon}
        current={atSettings}
      />
    </div>
  );
}

export function StartLink({ current = false }: { current?: boolean }) {
  return (
    <IconLink to="/" name="Start a chat" icon={PlusIcon} current={current} />
  );
}

const urgency: Partial<Record<JobStatus, number>> = {
  waiting: 0,
  running: 1,
  queued: 2,
};
const lidsInBar = 2;

interface JobBarProps {
  jobs: Job[];
  currentID?: string;
  children?: ReactNode;
}

export function JobBar({ jobs, currentID, children }: JobBarProps) {
  const active = jobs
    .filter((job) => job.status in urgency && job.id !== currentID)
    .toSorted((a, b) => (urgency[a.status] ?? 0) - (urgency[b.status] ?? 0));
  const more = active.length - lidsInBar;
  return (
    <div className="flex flex-none items-center gap-1 bg-surface py-1 pr-2 pl-1 wide:hidden">
      <nav aria-label="Chats" className="flex flex-none items-center">
        <IconLink to="/chats" name="All chats" icon={CaretLeftIcon} />
        {active.length > 0 ? (
          <ul
            aria-label="Other chats in progress"
            className="flex items-center"
          >
            {active.slice(0, lidsInBar).map((job) => (
              <li key={job.id}>
                <Link
                  to={`/chats/${job.id}`}
                  jam={job.jam}
                  name={`${job.title}, ${statusWord(job.status)}`}
                  className="inline-flex size-control items-center justify-center rounded-pill"
                >
                  <Lid status={job.status} size="medium" />
                </Link>
              </li>
            ))}
            {more > 0 ? (
              <li>
                <Link
                  to="/chats"
                  name={`${more} more in progress`}
                  className="inline-flex size-control items-center justify-center rounded-sm text-small font-semibold text-ink no-underline"
                >
                  +{more}
                </Link>
              </li>
            ) : null}
          </ul>
        ) : null}
      </nav>
      <div className="flex min-w-0 flex-1 justify-end">{children}</div>
    </div>
  );
}
