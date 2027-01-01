import { useId, useRef, useState } from "react";
import { Button } from "./Button";
import { FieldError } from "./Field";

interface MessageBoxProps {
  label: string;
  action: string;
  hint?: string;
  prompt?: string;
  tall?: boolean;
  onSend: (message: string) => Promise<string | undefined>;
}

export function MessageBox({
  label,
  action,
  hint,
  prompt,
  tall = false,
  onSend,
}: MessageBoxProps) {
  const id = useId();
  const box = useRef<HTMLTextAreaElement>(null);
  const [text, setText] = useState("");
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);

  const send = async () => {
    if (busy) {
      return;
    }
    if (text.trim() === "") {
      setError("Type a message first.");
      box.current?.focus();
      return;
    }
    setBusy(true);
    const refused = await onSend(text);
    setBusy(false);
    setError(refused);
    if (refused === undefined) {
      setText("");
    }
    box.current?.focus();
  };

  const described = [hint ? `${id}-hint` : "", error ? `${id}-error` : ""]
    .filter(Boolean)
    .join(" ");
  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={(event) => {
        event.preventDefault();
        void send();
      }}
    >
      <label
        htmlFor={id}
        className={tall ? "block text-ui font-semibold text-ink" : "sr-only"}
      >
        {label}
      </label>
      <div className={tall ? "flex flex-col gap-4" : "flex items-end gap-3"}>
        <textarea
          ref={box}
          id={id}
          rows={tall ? 5 : 1}
          value={text}
          placeholder={prompt}
          aria-invalid={error ? true : undefined}
          aria-describedby={described || undefined}
          className={`min-h-control-lg min-w-0 flex-1 resize-none rounded-lg border-2 border-outline bg-page px-5 py-3 text-body text-ink placeholder:text-ink-muted hover:border-ink aria-invalid:border-danger ${tall ? "" : "field-sizing-content"}`}
          onChange={(event) => setText(event.target.value)}
          onKeyDown={(event) => {
            if (
              event.key === "Enter" &&
              !event.shiftKey &&
              !event.nativeEvent.isComposing
            ) {
              event.preventDefault();
              void send();
            }
          }}
        />
        <Button type="submit" busy={busy}>
          {action}
        </Button>
      </div>
      {error ? <FieldError id={`${id}-error`}>{error}</FieldError> : null}
      {hint ? (
        <p id={`${id}-hint`} className="text-small text-ink-muted">
          {hint}
        </p>
      ) : null}
    </form>
  );
}
