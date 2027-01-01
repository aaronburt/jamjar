import type { Icon } from "@phosphor-icons/react";
import { Spinner } from "./Spinner";

interface IconButtonProps {
  id?: string;
  name: string;
  icon: Icon;
  type: "button" | "submit";
  quiet?: boolean;
  danger?: boolean;
  busy?: boolean;
  held?: boolean;
  describedBy?: string;
  onPress?: () => void;
}

export function IconButton({
  id,
  name,
  icon: Drawing,
  type,
  quiet = false,
  danger = false,
  busy = false,
  held = false,
  describedBy,
  onPress,
}: IconButtonProps) {
  return (
    <button
      id={id}
      type={type}
      aria-describedby={describedBy}
      aria-label={name}
      title={name}
      aria-disabled={busy || held || undefined}
      aria-busy={busy || undefined}
      className={`inline-flex size-control flex-none cursor-pointer items-center justify-center rounded-pill transition-colors duration-fast ease-standard active:translate-y-px aria-disabled:cursor-not-allowed ${held ? "opacity-50" : ""} ${quiet ? `bg-transparent hover:bg-surface-hover ${danger ? "text-danger" : "text-ink"}` : "bg-ink text-on-ink hover:bg-ink-hover"}`}
      onClick={(event) => {
        if (busy || held) {
          event.preventDefault();
          return;
        }
        onPress?.();
      }}
    >
      {busy ? (
        <Spinner />
      ) : (
        <Drawing
          weight="bold"
          className={quiet ? "size-5" : "size-6"}
          aria-hidden="true"
        />
      )}
    </button>
  );
}
