import type { Job } from "../core/jobs";
import { statusLine, statusWord, isEnded } from "../core/words";
import { Lid } from "./Lid";
import { Link } from "./Link";
import { useNow } from "./useNow";

interface JobListProps {
  jobs: Job[];
  currentID?: number;
}

export function JobList({ jobs, currentID }: JobListProps) {
  const now = useNow();
  if (jobs.length === 0) {
    return (
      <p className="px-3 text-small text-ink-muted">
        No jobs yet. Jobs you start are listed here, newest first.
      </p>
    );
  }
  return (
    <ul className="flex flex-col gap-1">
      {jobs.map((job) => (
        <li key={job.id}>
          <Link
            to={`/jobs/${job.id}`}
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
  );
}

export const settingsLink =
  "inline-flex min-h-control flex-none items-center rounded-sm text-ui underline underline-offset-4";

interface JobBarProps extends JobListProps {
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
      aria-label="Jobs"
      className="flex flex-none items-center justify-between gap-3 bg-surface px-5 py-2 wide:hidden"
    >
      <Link
        to="/jobs"
        className="inline-flex min-h-control flex-none items-center rounded-sm text-ui font-semibold no-underline"
      >
        All jobs
      </Link>
      {active.length > 0 ? (
        <ul
          aria-label="Other jobs in progress"
          className="flex overflow-x-auto"
        >
          {active.map((job) => (
            <li key={job.id}>
              <Link
                to={`/jobs/${job.id}`}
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
