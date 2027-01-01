import {
  ArrowCounterClockwiseIcon,
  WarningCircleIcon,
} from "@phosphor-icons/react";
import { useId, useRef, useState, type ReactNode, type Ref } from "react";
import { Button } from "./Button";
import { IconButton } from "./IconButton";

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
  "block h-control w-full min-w-0 rounded-pill border-2 border-outline bg-page text-body text-ink hover:border-ink disabled:cursor-not-allowed disabled:opacity-50 aria-invalid:border-danger";

interface TextFieldProps {
  label: string;
  value: string;
  example?: string;
  person?: boolean;
  hint?: string;
  error?: string;
  inputRef?: Ref<HTMLInputElement>;
  onChange: (value: string) => void;
  onLeave?: () => void;
}

export function TextField({
  label,
  value,
  example,
  person = false,
  hint,
  error,
  inputRef,
  onChange,
  onLeave,
}: TextFieldProps) {
  const id = useId();
  const described = [hint ? `${id}-hint` : "", error ? `${id}-error` : ""]
    .filter(Boolean)
    .join(" ");
  return (
    <div className="flex w-full max-w-field flex-col gap-2">
      <label htmlFor={id} className="block text-ui font-semibold text-ink">
        {label}
      </label>
      {hint ? (
        <p id={`${id}-hint`} className="text-small text-ink-muted">
          {hint}
        </p>
      ) : null}
      <input
        ref={inputRef}
        id={id}
        type="text"
        autoCapitalize={person ? "words" : "none"}
        autoComplete={person ? "name" : "off"}
        spellCheck={false}
        placeholder={example}
        value={value}
        aria-invalid={error ? true : undefined}
        aria-describedby={described || undefined}
        className={`${inputLook} px-5 placeholder:text-ink-muted`}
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
          className={`${inputLook} px-5`}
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

interface TextAreaProps {
  label: string;
  value: string;
  most: number;
  example?: string;
  onChange: (value: string) => void;
}

export function TextArea({
  label,
  value,
  most,
  example,
  onChange,
}: TextAreaProps) {
  const id = useId();
  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-baseline justify-between gap-3">
        <label htmlFor={id} className="text-ui font-semibold text-ink">
          {label}
        </label>
        {value === "" ? null : (
          <span className="text-small text-ink-muted tabular-nums">
            {value.length} of {most.toLocaleString("en-GB")}
          </span>
        )}
      </div>
      <textarea
        id={id}
        maxLength={most}
        placeholder={example}
        value={value}
        className="block field-sizing-content min-h-16 w-full resize-none rounded-md border-2 border-outline bg-page px-4 py-2 text-ui text-ink placeholder:text-ink-muted hover:border-ink"
        onChange={(event) => onChange(event.target.value)}
      />
    </div>
  );
}

interface FieldRowProps {
  id: string;
  label: string;
  error?: string;
  children: ReactNode;
}

export function FieldRow({ id, label, error, children }: FieldRowProps) {
  return (
    <div className="flex min-h-control-lg flex-wrap items-center gap-x-3 gap-y-1 py-1">
      <label htmlFor={id} className="flex-auto text-ui font-semibold text-ink">
        {label}
      </label>
      <div className="ml-auto flex min-w-0 items-center justify-end gap-2">
        {children}
      </div>
      {error ? (
        <div className="w-full">
          <FieldError id={`${id}-error`}>{error}</FieldError>
        </div>
      ) : null}
    </div>
  );
}

interface BackButtonProps {
  to: string;
  onPress: () => void;
}

export function BackButton({ to, onPress }: BackButtonProps) {
  return (
    <IconButton
      type="button"
      quiet
      name={`Back to ${to}`}
      icon={ArrowCounterClockwiseIcon}
      onPress={onPress}
    />
  );
}

interface NameFieldProps {
  label: string;
  value: string;
  example: string;
  most: number;
  capitals: "words" | "sentences";
  onSave: (value: string) => Promise<string | undefined>;
}

export function NameField({
  label,
  value,
  example,
  most,
  capitals,
  onSave,
}: NameFieldProps) {
  const id = useId();
  const input = useRef<HTMLInputElement>(null);
  const [text, setText] = useState(value);
  const [error, setError] = useState<string>();

  const keep = async (name: string) => {
    setText(name);
    setError(name === value ? undefined : await onSave(name));
  };

  const leave = () => {
    const name = text.trim();
    const length = [...name].length;
    if (length > most) {
      setError(`That has ${length} characters. It can have at most ${most}.`);
      return;
    }
    void keep(name);
  };

  return (
    <FieldRow id={id} label={label} error={error}>
      {value === "" ? null : (
        <BackButton
          to={example}
          onPress={() => {
            void keep("");
            input.current?.focus();
          }}
        />
      )}
      <div className="w-name min-w-0">
        <input
          ref={input}
          id={id}
          type="text"
          autoCapitalize={capitals}
          autoComplete="off"
          spellCheck={false}
          placeholder={example}
          value={text}
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? `${id}-error` : undefined}
          className={`${inputLook} px-5 placeholder:text-ink-muted`}
          onChange={(event) => setText(event.target.value)}
          onBlur={leave}
          onKeyDown={(event) => {
            if (event.key === "Enter" && !event.nativeEvent.isComposing) {
              leave();
            }
          }}
        />
      </div>
    </FieldRow>
  );
}

interface NumberFieldProps {
  label: string;
  value: number;
  start: number;
  least: number;
  most: number;
  unit?: string;
  onSave: (value: number) => Promise<string | undefined>;
}

function grouped(number: number): string {
  return number.toLocaleString("en-GB");
}

export function NumberField({
  label,
  value,
  start,
  least,
  most,
  unit,
  onSave,
}: NumberFieldProps) {
  const id = useId();
  const input = useRef<HTMLInputElement>(null);
  const [text, setText] = useState(grouped(value));
  const [error, setError] = useState<string>();

  const keep = async (number: number) => {
    setText(grouped(number));
    setError(number === value ? undefined : await onSave(number));
  };

  const leave = () => {
    const typed = text.replaceAll(/[\s,]/g, "");
    const number = Number(typed);
    if (!/^\d+$/.test(typed) || number < least || number > most) {
      setError(
        `Type a whole number from ${grouped(least)} to ${grouped(most)}.`,
      );
      return;
    }
    void keep(number);
  };

  const described = [unit ? `${id}-unit` : "", error ? `${id}-error` : ""]
    .filter(Boolean)
    .join(" ");
  return (
    <FieldRow id={id} label={label} error={error}>
      {value === start ? null : (
        <BackButton
          to={[grouped(start), unit].filter(Boolean).join(" ")}
          onPress={() => {
            void keep(start);
            input.current?.focus();
          }}
        />
      )}
      <div className={most < 10_000 ? "w-16 flex-none" : "w-number flex-none"}>
        <input
          ref={input}
          id={id}
          type="text"
          inputMode="numeric"
          autoComplete="off"
          value={text}
          aria-invalid={error ? true : undefined}
          aria-describedby={described || undefined}
          className={`${inputLook} px-2 text-center tabular-nums`}
          onChange={(event) => setText(event.target.value)}
          onBlur={leave}
        />
      </div>
      {unit ? (
        <span
          id={`${id}-unit`}
          className="text-small whitespace-nowrap text-ink-muted"
        >
          {unit}
        </span>
      ) : null}
    </FieldRow>
  );
}

interface TimeFieldProps {
  label: string;
  value: string;
  start: string;
  onSave: (value: string) => Promise<string | undefined>;
}

export function TimeField({ label, value, start, onSave }: TimeFieldProps) {
  const id = useId();
  const input = useRef<HTMLInputElement>(null);
  const [time, setTime] = useState(value);
  const [error, setError] = useState<string>();

  const keep = async (chosen: string) => {
    setTime(chosen);
    setError(chosen === value ? undefined : await onSave(chosen));
  };

  const leave = () => {
    if (time === "") {
      setError("Type a time.");
      return;
    }
    void keep(time);
  };

  return (
    <FieldRow id={id} label={label} error={error}>
      {value === start ? null : (
        <BackButton
          to={start}
          onPress={() => {
            void keep(start);
            input.current?.focus();
          }}
        />
      )}
      <div className="flex-none">
        <input
          ref={input}
          id={id}
          type="time"
          value={time}
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? `${id}-error` : undefined}
          className={`${inputLook} px-4 tabular-nums`}
          onChange={(event) => setTime(event.target.value)}
          onBlur={leave}
        />
      </div>
    </FieldRow>
  );
}
