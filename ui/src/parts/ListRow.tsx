import type { Icon } from "@phosphor-icons/react";
import type { ReactNode } from "react";

interface ListRowProps {
  title: string;
  sub?: ReactNode;
  icon?: Icon;
  tag?: string;
  under?: boolean;
  children: ReactNode;
}

export function ListRow({
  title,
  icon: Drawing,
  tag,
  sub,
  under = false,
  children,
}: ListRowProps) {
  return (
    <li
      className={`flex min-h-control-lg gap-3 py-1 ${under ? "flex-col justify-center gap-2 py-2 wide:flex-row wide:items-center" : "items-center"}`}
    >
      {Drawing ? (
        <Drawing
          weight="bold"
          className="size-5 flex-none"
          aria-hidden="true"
        />
      ) : null}
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex flex-wrap items-center gap-x-2">
          <span className="text-ui font-semibold wrap-anywhere">{title}</span>
          {tag ? (
            <span className="rounded-pill bg-surface px-3 text-small font-semibold">
              {tag}
            </span>
          ) : null}
        </div>
        {sub ? (
          <div className="text-small wrap-anywhere text-ink-muted tabular-nums">
            {sub}
          </div>
        ) : null}
      </div>
      <div
        className={`flex min-w-0 ${under ? "wide:max-w-field" : "flex-none"}`}
      >
        {children}
      </div>
    </li>
  );
}
