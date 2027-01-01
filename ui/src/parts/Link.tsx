import { createContext, use, type ReactNode } from "react";

export const Go = createContext<(path: string) => void>((path) => {
  throw new Error(`Nothing handles going to ${path}.`);
});

interface LinkProps {
  to: string;
  className: string;
  current?: boolean;
  jam?: string;
  name?: string;
  hover?: string;
  children: ReactNode;
}

export const textLink =
  "rounded-sm text-ink underline decoration-2 underline-offset-4 hover:decoration-4";

export function Link({
  to,
  className,
  current,
  jam,
  name,
  hover = name,
  children,
}: LinkProps) {
  const go = use(Go);
  return (
    <a
      href={to}
      data-jam={jam}
      aria-label={name}
      title={hover}
      aria-current={current ? "page" : undefined}
      className={className}
      onClick={(event) => {
        if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) {
          return;
        }
        event.preventDefault();
        go(to);
      }}
    >
      {children}
    </a>
  );
}
