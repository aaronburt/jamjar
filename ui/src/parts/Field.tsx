import { WarningCircleIcon } from "@phosphor-icons/react";
import { useId, useState, type ReactNode, type Ref } from "react";
import { Button } from "./Button";

interface FieldErrorProps {
  id?: string;
  children: ReactNode;
}

export function FieldError({ id, children }: FieldErrorProps) {
  return (
    <p
      id={id}
      className="flex items-center gap-2 text-small font-semibold text-danger"
    >
      <WarningCircleIcon
        weight="bold"
        className="size-5 flex-none"
        aria-hidden="true"
      />
      <span>{children}</span>
    </p>
  );
}

export const inputLook =
  "block h-control w-full min-w-0 rounded-pill border-2 border-outline bg-page px-5 text-body text-ink hover:border-ink disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-danger";

interface TextFieldProps {
  label: string;
  value: string;
  hint: string;
  error?: string;
  inputRef?: Ref<HTMLInputElement>;
  onChange: (value: string) => void;
  onLeave?: () => void;
}

export function TextField({
  label,
  value,
  hint,
  error,
  inputRef,
  onChange,
  onLeave,
}: TextFieldProps) {
  const id = useId();
  return (
    <div className="flex w-full max-w-field flex-col gap-2">
      <label htmlFor={id} className="block text-ui font-semibold text-ink">
        {label}
      </label>
      <p id={`${id}-hint`} className="text-small text-ink-muted">
        {hint}
      </p>
      <input
        ref={inputRef}
        id={id}
        type="text"
        autoCapitalize="none"
        autoComplete="off"
        spellCheck={false}
        value={value}
        aria-invalid={error ? true : undefined}
        aria-describedby={error ? `${id}-hint ${id}-error` : `${id}-hint`}
        className={inputLook}
        onChange={(event) => onChange(event.target.value)}
        onBlur={onLeave}
      />
      {error ? <FieldError id={`${id}-error`}>{error}</FieldError> : null}
    </div>
  );
}

interface PasswordFieldProps {
  label: string;
  purpose: "new-password" | "current-password" | "off";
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
          className={inputLook}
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
      {error ? <FieldError id={errorId}>{error}</FieldError> : null}
    </div>
  );
}

interface NumberFieldProps {
  label: string;
  value: number;
  least: number;
  most: number;
  unit?: string;
  hint: string;
  onSave: (value: number) => Promise<string | undefined>;
}

export function NumberField({
  label,
  value,
  least,
  most,
  unit,
  hint,
  onSave,
}: NumberFieldProps) {
  const id = useId();
  const [text, setText] = useState(String(value));
  const [error, setError] = useState<string>();

  const leave = async () => {
    const typed = text.trim();
    const number = Number(typed);
    if (!/^\d+$/.test(typed) || number < least || number > most) {
      setError(`Type a whole number from ${least} to ${most}.`);
      return;
    }
    setText(String(number));
    setError(number === value ? undefined : await onSave(number));
  };

  const described = [
    unit ? `${id}-unit` : "",
    `${id}-hint`,
    error ? `${id}-error` : "",
  ]
    .filter(Boolean)
    .join(" ");
  return (
    <div className="flex w-full max-w-field flex-col gap-2">
      <label htmlFor={id} className="block text-ui font-semibold text-ink">
        {label}
      </label>
      <div className="flex items-center gap-3">
        <div className="w-number flex-none">
          <input
            id={id}
            type="text"
            inputMode="numeric"
            autoComplete="off"
            value={text}
            aria-invalid={error ? true : undefined}
            aria-describedby={described}
            className={`${inputLook} tabular-nums`}
            onChange={(event) => setText(event.target.value)}
            onBlur={() => void leave()}
          />
        </div>
        {unit ? (
          <span id={`${id}-unit`} className="text-ui text-ink-muted">
            {unit}
          </span>
        ) : null}
      </div>
      <p id={`${id}-hint`} className="text-small text-ink-muted">
        {hint}
      </p>
      {error ? <FieldError id={`${id}-error`}>{error}</FieldError> : null}
    </div>
  );
}
