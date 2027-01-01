import { useId } from "react";

interface RadioGroupProps<Value extends string> {
  label: string;
  hint: string;
  options: { value: Value; label: string; hint: string }[];
  value: Value;
  onChange: (value: Value) => void;
}

export function RadioGroup<Value extends string>({
  label,
  hint,
  options,
  value,
  onChange,
}: RadioGroupProps<Value>) {
  const id = useId();
  return (
    <fieldset
      aria-describedby={`${id}-hint`}
      className="flex max-w-prose min-w-0 flex-col gap-1"
    >
      <legend className="mb-2 text-ui font-semibold text-ink">{label}</legend>
      {options.map((option) => (
        <label
          key={option.value}
          className="group relative flex min-h-control cursor-pointer items-start gap-3 rounded-md px-4 py-3 has-checked:bg-surface"
        >
          <input
            type="radio"
            name={id}
            checked={option.value === value}
            className="peer sr-only"
            onChange={() => onChange(option.value)}
          />
          <span
            aria-hidden="true"
            className="flex size-6 flex-none items-center justify-center rounded-pill border-2 border-outline peer-checked:border-ink peer-focus-visible:outline-3 peer-focus-visible:outline-offset-3 peer-focus-visible:outline-ink"
          >
            <span className="size-3 rounded-pill group-has-checked:bg-ink" />
          </span>
          <span className="flex min-w-0 flex-col">
            <span className="text-ui group-has-checked:font-bold">
              {option.label}
            </span>
            <span className="text-small text-ink-muted">{option.hint}</span>
          </span>
        </label>
      ))}
      <p id={`${id}-hint`} className="text-small text-ink-muted">
        {hint}
      </p>
    </fieldset>
  );
}
