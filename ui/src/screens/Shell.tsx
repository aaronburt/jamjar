import type { ReactNode } from "react";
import type { Job } from "../core/jobs";
import type { Screen } from "../core/router";
import { JobBar, JobList, settingsLink } from "../parts/JobList";
import { Link } from "../parts/Link";

interface ShellProps {
  jobs: Job[];
  currentID?: string;
  at: Screen["name"];
  onOlder?: () => Promise<string | undefined>;
  children: ReactNode;
}

export const startLink =
  "flex min-h-control flex-none items-center justify-center rounded-pill border-2 border-ink px-5 text-ui font-bold text-ink no-underline hover:bg-surface-hover";

export function Shell({ jobs, currentID, at, onOlder, children }: ShellProps) {
  const atSettings = at === "settings" || at === "devices";
  return (
    <div className="flex h-dvh flex-col bg-page font-sans text-ink wide:flex-row">
      <JobBar
        jobs={jobs}
        currentID={currentID}
        showSettings={at !== "job"}
        atSettings={atSettings}
      />
      <nav
        aria-label="Chats"
        className="relative hidden w-full max-w-sidebar flex-none flex-col gap-5 overflow-y-auto bg-surface px-5 py-6 wide:flex"
      >
        <div className="flex items-center justify-between gap-3 px-3">
          <span className="font-display text-title-sm">JamJar</span>
          <Link
            to="/settings"
            current={atSettings}
            className={`${settingsLink} ${atSettings ? "font-bold" : ""}`}
          >
            Settings
          </Link>
        </div>
        <Link
          to="/"
          current={at === "start"}
          className={`${startLink} ${at === "start" ? "bg-page" : ""}`}
        >
          Start a chat
        </Link>
        <JobList jobs={jobs} currentID={currentID} onOlder={onOlder} />
      </nav>
      {children}
    </div>
  );
}

export function Page({ children }: { children: ReactNode }) {
  return (
    <main className="relative flex min-h-0 min-w-0 flex-1 flex-col items-center overflow-y-auto px-5 py-6 wide:p-12">
      <div className="flex w-full max-w-measure flex-col gap-6">{children}</div>
    </main>
  );
}
