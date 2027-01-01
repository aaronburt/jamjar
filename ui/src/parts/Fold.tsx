import { CaretDownIcon, CaretRightIcon } from "@phosphor-icons/react";
import { useId, useState, type ReactNode } from "react";

interface FoldProps {
  name: string;
  children: ReactNode | ((open: boolean) => ReactNode);
}

export function Fold({ name, children }: FoldProps) {
  const id = useId();
  const [open, setOpen] = useState(false);
  const Caret = open ? CaretDownIcon : CaretRightIcon;
  return (
    <div className="flex flex-col gap-2">
      <button
        type="button"
        aria-expanded={open}
        aria-controls={id}
        className="inline-flex min-h-control cursor-pointer items-center gap-2 self-start rounded-sm text-ui font-semibold"
        onClick={() => setOpen(!open)}
      >
        <Caret weight="bold" className="size-4" aria-hidden="true" />
        {name}
      </button>
      <div id={id} hidden={!open}>
        {typeof children === "function" ? children(open) : children}
      </div>
    </div>
  );
}
