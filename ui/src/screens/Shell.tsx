import type { ReactNode } from "react";
import type { Job } from "../core/jobs";
import type { Screen } from "../core/router";
import { JobBar, JobList, Owner, StartLink } from "../parts/JobList";
import { ModelName } from "../parts/ModelName";

interface ShellProps {
  jobs: Job[];
  currentID?: string;
  at: Screen["name"];
  model?: string;
  onOlder?: () => Promise<string | undefined>;
  children: ReactNode;
}

export function Shell({
  jobs,
  currentID,
  at,
  model,
  onOlder,
  children,
}: ShellProps) {
  const atSettings = at === "settings" || at === "devices";
  return (
    <div className="flex h-dvh flex-col bg-page font-sans text-ink wide:flex-row">
      {at === "jobs" ? null : (
        <JobBar jobs={jobs} currentID={currentID}>
          {model ? <ModelName model={model} onBar /> : null}
        </JobBar>
      )}
      <nav
        aria-label="Chats"
        className="hidden w-full max-w-sidebar flex-none flex-col bg-surface wide:flex"
      >
        <Wordmark />
        <div className="flex flex-none items-center justify-between py-2 pr-2 pl-5">
          <h2 className="text-small font-bold text-ink-muted">Chats</h2>
          <StartLink current={at === "start"} />
        </div>
        <div className="relative min-h-0 flex-1 overflow-y-auto px-2 pb-2">
          <JobList jobs={jobs} currentID={currentID} onOlder={onOlder} />
        </div>
        <Owner atSettings={atSettings} />
      </nav>
      {children}
    </div>
  );
}

export function Wordmark() {
  return (
    <div className="flex h-16 flex-none items-center border-b-2 border-hairline px-5 font-display text-title-sm">
      JamJar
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
