import type { Icon } from "@phosphor-icons/react";
import { Spinner } from "./Spinner";

interface IconButtonProps {
  name: string;
  icon: Icon;
  type: "button" | "submit";
  busy?: boolean;
  onPress?: () => void;
}

export function IconButton({
  name,
  icon: Drawing,
  type,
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
      className="inline-flex size-control flex-none cursor-pointer items-center justify-center rounded-pill bg-ink text-on-ink transition-colors duration-fast ease-standard hover:bg-ink-hover active:translate-y-px aria-disabled:cursor-not-allowed"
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
