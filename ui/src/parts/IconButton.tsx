import type { Icon } from "@phosphor-icons/react";
import { Spinner } from "./Spinner";

interface IconButtonProps {
  name: string;
  icon: Icon;
  type: "button" | "submit";
  quiet?: boolean;
  busy?: boolean;
  onPress?: () => void;
}

export function IconButton({
  name,
  icon: Drawing,
  type,
  quiet = false,
  busy = false,
  onPress,
}: IconButtonProps) {
  return (
    <button
      type={type}
      aria-label={name}
      title={name}
      aria-disabled={busy || undefined}
      aria-busy={busy || undefined}
      className={`inline-flex size-control flex-none cursor-pointer items-center justify-center rounded-pill transition-colors duration-fast ease-standard active:translate-y-px aria-disabled:cursor-not-allowed ${quiet ? "bg-transparent text-ink hover:bg-surface-hover" : "bg-ink text-on-ink hover:bg-ink-hover"}`}
      onClick={(event) => {
        if (busy) {
          event.preventDefault();
          return;
        }
        onPress?.();
      }}
    >
      {busy ? (
        <Spinner />
      ) : (
        <Drawing weight="bold" className="size-6" aria-hidden="true" />
      )}
    </button>
  );
}
