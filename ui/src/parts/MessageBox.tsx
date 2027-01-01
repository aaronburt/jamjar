import { ArrowUpIcon, StopIcon } from "@phosphor-icons/react";
import { useId, useRef, useState } from "react";
import { FieldError } from "./Field";
import { IconButton } from "./IconButton";

interface MessageBoxProps {
  label: string;
  action: string;
  prompt?: string;
  tall?: boolean;
  stopping?: boolean;
  onStop?: () => void;
  onSend: (message: string) => Promise<string | undefined>;
}

export function MessageBox({
  label,
  action,
  prompt,
  tall = false,
  stopping = false,
  onStop,
  onSend,
}: MessageBoxProps) {
  const id = useId();
  const box = useRef<HTMLTextAreaElement>(null);
  const [text, setText] = useState("");
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const empty = text.trim() === "";
  const stops = onStop !== undefined && empty && !busy;

  const send = async () => {
    if (busy || stops) {
      return;
    }
    if (empty) {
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

  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={(event) => {
        event.preventDefault();
        void send();
      }}
    >
      <div
        className={`flex rounded-lg border-2 border-outline bg-page p-1 hover:border-ink has-aria-invalid:border-danger ${tall ? "flex-col gap-1" : "items-end gap-1"}`}
      >
        <textarea
          ref={box}
          id={id}
          rows={tall ? 4 : 1}
          value={text}
          aria-label={label}
          placeholder={prompt}
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? `${id}-error` : undefined}
          className={`min-h-control min-w-0 flex-1 resize-none rounded-lg bg-transparent px-4 py-2 text-body text-ink -outline-offset-4 placeholder:text-ink-muted ${tall ? "" : "field-sizing-content"}`}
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
        <div className="flex flex-none justify-end">
          {stops ? (
            <IconButton
              key="stop"
              type="button"
              name="Stop"
              icon={StopIcon}
              busy={stopping}
              onPress={onStop}
            />
          ) : (
            <IconButton
              key="send"
              type="submit"
              name={action}
              icon={ArrowUpIcon}
              busy={busy}
            />
          )}
        </div>
      </div>
      {error ? <FieldError id={`${id}-error`}>{error}</FieldError> : null}
    </form>
  );
}
