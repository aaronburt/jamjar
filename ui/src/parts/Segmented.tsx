import type { Icon } from "@phosphor-icons/react";
import { useId } from "react";

interface SegmentedProps<Value extends string> {
  label: string;
  options: { value: Value; label: string; icon?: Icon }[];
  value: Value;
  onChange: (value: Value) => void;
}

export function Segmented<Value extends string>({
  label,
  options,
  value,
  onChange,
}: SegmentedProps<Value>) {
  const name = useId();
  return (
    <fieldset className="w-full min-w-0 max-wide:@container">
      <legend className="sr-only">{label}</legend>
      <div className="flex rounded-pill bg-surface @max-name:flex-col @max-name:rounded-md">
        {options.map(({ value: option, label: words, icon: Drawing }) => (
          <label
            key={option}
            className="relative flex min-h-control flex-1 cursor-pointer items-center justify-center gap-2 rounded-pill px-2 text-small font-semibold has-checked:bg-ink has-checked:font-bold has-checked:text-on-ink has-focus-visible:outline-3 has-focus-visible:outline-offset-3 has-focus-visible:outline-ink wide:min-h-control-sm wide:px-4"
          >
            <input
              type="radio"
              name={name}
              checked={option === value}
              className="sr-only"
              onChange={() => onChange(option)}
            />
            {Drawing ? (
              <Drawing
                weight="bold"
                className="size-5 flex-none"
                aria-hidden="true"
              />
            ) : null}
            {words}
          </label>
        ))}
      </div>
    </fieldset>
  );
}
