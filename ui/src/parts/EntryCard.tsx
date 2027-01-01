import type { ReactNode, Ref } from "react";
import { Logo } from "./Logo";

interface EntryCardProps {
  title: string;
  titleRef?: Ref<HTMLHeadingElement>;
  children: ReactNode;
}

export function EntryCard({ title, titleRef, children }: EntryCardProps) {
  return (
    <div className="flex min-h-dvh flex-col items-center justify-center gap-6 bg-surface px-5 py-8 font-sans text-ink wide:py-16">
      <div className="flex flex-col items-center gap-2">
        <Logo size="entry" />
        <span className="font-display text-title-lg">JamJar</span>
      </div>
      <main className="flex w-full max-w-entry flex-col gap-6 rounded-lg bg-page p-6 wide:rounded-xl wide:p-10">
        <h1 ref={titleRef} tabIndex={-1} className="font-display text-title-lg">
          {title}
        </h1>
        {children}
      </main>
    </div>
  );
}
