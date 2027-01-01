import type { ReactNode, Ref } from "react";

interface ShellProps {
  title: string;
  titleRef: Ref<HTMLHeadingElement>;
  children: ReactNode;
}

export function Shell({ title, titleRef, children }: ShellProps) {
  return (
    <div className="flex min-h-dvh flex-col bg-page font-sans text-ink wide:flex-row">
      <nav
        aria-label="Jobs"
        className="flex flex-col gap-5 bg-surface px-5 py-6 wide:w-full wide:max-w-sidebar wide:flex-none"
      >
        <span className="px-3 font-display text-title-sm">JamJar</span>
        <p className="px-3 text-small text-ink-muted">
          No jobs yet. Jobs you start are listed here, newest first.
        </p>
      </nav>
      <main className="flex min-w-0 flex-1 flex-col items-center px-5 py-6 wide:p-12">
        <div className="flex w-full max-w-measure flex-col gap-6">
          <h1
            ref={titleRef}
            tabIndex={-1}
            className="font-display text-title-lg"
          >
            {title}
          </h1>
          {children}
        </div>
      </main>
    </div>
  );
}
