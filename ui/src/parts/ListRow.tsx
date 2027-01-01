import type { ReactNode } from "react";

interface ListRowProps {
  title: string;
  tag?: string;
  lines: string[];
  children: ReactNode;
}

export function ListRow({ title, tag, lines, children }: ListRowProps) {
  return (
    <li className="flex flex-col gap-3 border-t-2 border-hairline py-5 wide:flex-row wide:items-center wide:gap-6">
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
          <span className="text-ui font-semibold wrap-anywhere">{title}</span>
          {tag ? <Tag>{tag}</Tag> : null}
        </div>
        {lines.map((line) => (
          <p key={line} className="text-small text-ink-muted tabular-nums">
            {line}
          </p>
        ))}
      </div>
      <div className="flex flex-none">{children}</div>
    </li>
  );
}

function Tag({ children }: { children: string }) {
  return (
    <span className="rounded-pill bg-surface px-3 text-small font-bold">
      {children}
    </span>
  );
}
