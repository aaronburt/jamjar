import { WarningCircleIcon } from "@phosphor-icons/react";
import { useId, useState, type Ref } from "react";
import { Button } from "./Button";

interface PasswordFieldProps {
  label: string;
  purpose: "new-password" | "current-password";
  value: string;
  hint?: string;
  error?: string;
  unavailable?: boolean;
  inputRef?: Ref<HTMLInputElement>;
  onChange: (value: string) => void;
}

export function PasswordField({
  label,
  purpose,
  value,
  hint,
  error,
  unavailable = false,
  inputRef,
  onChange,
}: PasswordFieldProps) {
  const id = useId();
  const hintId = `${id}-hint`;
  const errorId = `${id}-error`;
  const [shown, setShown] = useState(false);
  const described = [hint ? hintId : "", error ? errorId : ""]
    .filter(Boolean)
    .join(" ");
  return (
    <div className="flex w-full max-w-field flex-col gap-2">
      <label htmlFor={id} className="block text-ui font-semibold text-ink">
        {label}
      </label>
      {hint ? (
        <p id={hintId} className="text-small text-ink-muted">
          {hint}
        </p>
      ) : null}
      <div className="flex gap-2">
        <input
          ref={inputRef}
          id={id}
          type={shown ? "text" : "password"}
          autoComplete={purpose}
          autoCapitalize="none"
          spellCheck={false}
          value={value}
          disabled={unavailable}
          aria-invalid={error ? true : undefined}
          aria-describedby={described || undefined}
          className="block h-control w-full min-w-0 flex-1 rounded-pill border-2 border-outline bg-page px-5 text-body text-ink hover:border-ink disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-danger"
          onChange={(event) => onChange(event.target.value)}
        />
        <Button
          type="button"
          kind="quiet"
          pressed={shown}
          controls={id}
          onPress={() => setShown(!shown)}
        >
          Show
        </Button>
      </div>
      {error ? (
        <p
          id={errorId}
          className="flex items-center gap-2 text-small font-semibold text-danger"
        >
          <WarningCircleIcon
            weight="bold"
            className="size-5 flex-none"
            aria-hidden="true"
          />
          <span>{error}</span>
        </p>
      ) : null}
    </div>
  );
}
