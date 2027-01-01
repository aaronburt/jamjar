import type { ReactNode } from "react";
import { Spinner } from "./Spinner";

interface ButtonProps {
  children: ReactNode;
  type: "button" | "submit";
  busy?: boolean;
  unavailable?: boolean;
  pressed?: boolean;
  controls?: string;
  kind?:
    "primary" | "secondary" | "danger" | "quiet" | "on-jam" | "on-jam-outline";
  wide?: boolean;
  onPress?: () => void;
}

const shared =
  "inline-flex min-h-control cursor-pointer items-center justify-center gap-2 rounded-pill border-2 px-5 text-ui font-bold transition-colors duration-fast ease-standard select-none active:translate-y-px aria-disabled:cursor-not-allowed aria-disabled:opacity-50 aria-disabled:active:translate-y-0";

const kinds = {
  primary: "border-transparent bg-ink text-on-ink hover:bg-ink-hover",
  secondary: "border-ink bg-transparent text-ink hover:bg-surface-hover",
  danger: "border-danger bg-transparent text-danger hover:bg-danger-tint",
  quiet:
    "border-transparent bg-transparent text-ink underline decoration-2 underline-offset-4 hover:bg-surface-hover",
  "on-jam": "border-on-jam bg-on-jam text-jam-solid",
  "on-jam-outline":
    "border-on-jam bg-transparent text-on-jam hover:bg-jam-shade",
};

export function Button({
  children,
  type,
  busy = false,
  unavailable = false,
  pressed,
  controls,
  kind = "primary",
  wide = false,
  onPress,
}: ButtonProps) {
  const held = busy || unavailable;
  return (
    <button
      type={type}
      aria-disabled={held || undefined}
      aria-busy={busy || undefined}
      aria-pressed={pressed}
      aria-controls={controls}
      className={`${shared} ${kinds[kind]} ${wide ? "w-full" : "flex-none"}`}
      onClick={(event) => {
        if (held) {
          event.preventDefault();
          return;
        }
        onPress?.();
      }}
    >
      {busy ? <Spinner /> : null}
      {children}
    </button>
  );
}
