import type { ReactNode } from "react";

export function Well({ children }: { children: ReactNode }) {
  return <div className="rounded-md bg-surface p-4">{children}</div>;
}
