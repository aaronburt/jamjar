import type { Icon } from "@phosphor-icons/react";

interface IconTogglesProps<Key extends string> {
  label: string;
  options: { key: Key; name: string; icon: Icon; on: boolean }[];
  onChange: (key: Key, on: boolean) => void;
}

export function IconToggles<Key extends string>({
  label,
  options,
  onChange,
}: IconTogglesProps<Key>) {
  return (
    <fieldset className="flex min-w-0 gap-2">
      <legend className="sr-only">{label}</legend>
      {options.map(({ key, name, icon: Drawing, on }) => (
        <button
          key={key}
          type="button"
          aria-pressed={on}
          aria-label={name}
          title={name}
          className={`inline-flex size-control flex-none cursor-pointer items-center justify-center rounded-pill border-2 transition-colors duration-fast ease-standard active:translate-y-px ${on ? "border-ink bg-ink text-on-ink hover:bg-ink-hover" : "border-outline bg-page text-ink-muted hover:border-ink"}`}
          onClick={() => onChange(key, !on)}
        >
          <Drawing weight="bold" className="size-5" aria-hidden="true" />
        </button>
      ))}
    </fieldset>
  );
}
