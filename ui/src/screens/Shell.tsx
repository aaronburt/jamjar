import type { ReactNode } from "react";
import type { Job } from "../core/jobs";
import type { Screen } from "../core/router";
import { ChatList, type Search } from "../parts/ChatList";
import { JobBar } from "../parts/JobList";

interface ShellProps {
  jobs: Job[];
  currentID?: string;
  at: Screen["name"];
  control?: ReactNode;
  owner: ReactNode;
  onOlder?: () => Promise<string | undefined>;
  onSearch: Search;
  children: ReactNode;
}

export function Shell({
  jobs,
  currentID,
  at,
  control,
  owner,
  onOlder,
  onSearch,
  children,
}: ShellProps) {
  return (
    <div className="flex h-dvh flex-col bg-page font-sans text-ink wide:flex-row">
      {at === "jobs" ? null : (
        <JobBar jobs={jobs} currentID={currentID}>
          {control}
        </JobBar>
      )}
      <nav
        aria-label="Chats"
        className="hidden w-full max-w-sidebar flex-none flex-col bg-surface wide:flex"
      >
        <Wordmark />
        <ChatList
          title={<h2 className="text-small font-bold text-ink-muted">Chats</h2>}
          atStart={at === "start"}
          jobs={jobs}
          currentID={currentID}
          onOlder={onOlder}
          onSearch={onSearch}
        />
        {owner}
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
