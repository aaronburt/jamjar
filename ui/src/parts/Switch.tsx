import type { Icon } from "@phosphor-icons/react";

interface SwitchProps {
  icon?: Icon;
  label: string;
  hint?: string;
  on: boolean;
  unavailable?: boolean;
  onChange: (on: boolean) => void;
}

export function Switch({
  icon: Drawing,
  label,
  hint,
  on,
  unavailable = false,
  onChange,
}: SwitchProps) {
  return (
    <label className="relative flex min-h-control cursor-pointer flex-wrap items-center gap-x-3 gap-y-2 py-2 text-ui text-ink has-aria-disabled:cursor-not-allowed has-aria-disabled:opacity-50">
      {Drawing ? (
        <Drawing
          weight="bold"
          className={`size-5 flex-none ${on ? "" : "text-ink-muted"}`}
          aria-hidden="true"
        />
      ) : null}
      <span
        className={`flex min-w-0 flex-1 basis-16 flex-col wrap-anywhere ${Drawing && !on ? "text-ink-muted" : ""}`}
      >
        <span className="font-semibold">{label}</span>
        {hint ? (
          <span className="text-small text-ink-muted">{hint}</span>
        ) : null}
      </span>
      <span className="ml-auto flex flex-none items-center gap-3">
        <input
          type="checkbox"
          role="switch"
          checked={on}
          aria-checked={on}
          aria-disabled={unavailable || undefined}
          className="peer sr-only"
          onChange={(event) => {
            if (!unavailable) {
              onChange(event.target.checked);
            }
          }}
        />
        <span
          aria-hidden="true"
          className="w-8 flex-none text-right text-small font-semibold"
        >
          {on ? "On" : "Off"}
        </span>
        <span
          aria-hidden="true"
          className="flex h-6 w-12 flex-none items-center rounded-pill border-2 border-outline bg-page px-1 transition-colors duration-fast ease-standard peer-checked:border-ink peer-checked:bg-ink peer-focus-visible:outline-3 peer-focus-visible:outline-offset-3 peer-focus-visible:outline-ink"
        >
          <span
            className={`size-4 rounded-pill transition-transform duration-fast ease-standard ${on ? "translate-x-5 bg-on-ink" : "bg-outline"}`}
          />
        </span>
      </span>
    </label>
  );
}
