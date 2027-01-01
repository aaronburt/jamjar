import type { ReactNode, Ref } from "react";

interface RowsProps {
  label: string;
  listRef?: Ref<HTMLUListElement>;
  children: ReactNode;
}

export function Rows({ label, listRef, children }: RowsProps) {
  return (
    <ul
      ref={listRef}
      tabIndex={listRef ? -1 : undefined}
      aria-label={label}
      className="flex flex-col divide-y divide-hairline border-b border-hairline empty:border-0"
    >
      {children}
    </ul>
  );
}
