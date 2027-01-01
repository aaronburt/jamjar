import type { ReactNode } from "react";
import type { Job } from "../core/jobs";
import { JobBar, JobList } from "../parts/JobList";
import { Link } from "../parts/Link";

interface ShellProps {
  jobs: Job[];
  currentID?: number;
  atStart?: boolean;
  children: ReactNode;
}

export const startLink =
  "flex min-h-control flex-none items-center justify-center rounded-pill border-2 border-ink px-5 text-ui font-bold text-ink no-underline hover:bg-surface-hover";

export function Shell({ jobs, currentID, atStart, children }: ShellProps) {
  return (
    <div className="flex h-dvh flex-col bg-page font-sans text-ink wide:flex-row">
      <JobBar jobs={jobs} currentID={currentID} />
      <nav
        aria-label="Jobs"
        className="hidden w-full max-w-sidebar flex-none flex-col gap-5 overflow-y-auto bg-surface px-5 py-6 wide:flex"
      >
        <span className="px-3 font-display text-title-sm">JamJar</span>
        <Link
          to="/"
          current={atStart}
          className={`${startLink} ${atStart ? "bg-page" : ""}`}
        >
          Start a job
        </Link>
        <JobList jobs={jobs} currentID={currentID} />
      </nav>
      {children}
    </div>
  );
}

export function Page({ children }: { children: ReactNode }) {
  return (
    <main className="flex min-h-0 min-w-0 flex-1 flex-col items-center overflow-y-auto px-5 py-6 wide:p-12">
      <div className="flex w-full max-w-measure flex-col gap-6">{children}</div>
    </main>
  );
}
