import { ArrowUpIcon, PaperclipIcon, StopIcon } from "@phosphor-icons/react";
import {
  useEffect,
  useId,
  useRef,
  useState,
  useSyncExternalStore,
} from "react";
import {
  createAddedFiles,
  type FileLimits,
  type Uploads,
} from "../core/added-files";
import { ChosenFiles } from "./ChosenFiles";
import { FieldError } from "./Field";
import { IconButton } from "./IconButton";

interface MessageBoxProps {
  label: string;
  action: string;
  prompt?: string;
  stopping?: boolean;
  uploads: Uploads;
  takes: FileLimits | undefined;
  onStop?: () => void;
  onSend: (message: string, files: string[]) => Promise<string | undefined>;
}

export function MessageBox({
  label,
  action,
  prompt,
  stopping = false,
  uploads,
  takes,
  onStop,
  onSend,
}: MessageBoxProps) {
  const id = useId();
  const box = useRef<HTMLTextAreaElement>(null);
  const picker = useRef<HTMLInputElement>(null);
  const [added] = useState(() => createAddedFiles(uploads));
  const files = useSyncExternalStore(added.subscribe, added.get);
  useEffect(() => added.leave, [added]);
  const [text, setText] = useState("");
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const empty = text.trim() === "" && files.length === 0;
  const stops = onStop !== undefined && empty && !busy;

  const send = async () => {
    if (busy || stops) {
      return;
    }
    if (empty) {
      setError(
        takes ? "Type a message or add a file first." : "Type a message first.",
      );
      box.current?.focus();
      return;
    }
    setBusy(true);
    await added.settled();
    const refused = added.refused()
      ? "Take out the files that could not be added, then send."
      : await onSend(text, added.held());
    setBusy(false);
    setError(refused);
    if (refused === undefined) {
      setText("");
      added.forget();
    }
    box.current?.focus();
  };

  const clip = takes ? (
    <IconButton
      type="button"
      quiet
      name="Add files"
      icon={PaperclipIcon}
      onPress={() => {
        if (!busy) {
          picker.current?.click();
        }
      }}
    />
  ) : null;

  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={(event) => {
        event.preventDefault();
        void send();
      }}
    >
      <div
        data-message-box
        className="flex flex-wrap items-end gap-1 rounded-lg border-2 border-outline bg-page p-1 hover:border-ink has-aria-invalid:border-danger"
      >
        {files.length > 0 ? (
          <div className="w-full p-1">
            <ChosenFiles
              files={files}
              onRemove={(file) => {
                added.remove(file.key);
                setError(undefined);
                box.current?.focus();
              }}
            />
          </div>
        ) : null}
        <input
          ref={picker}
          type="file"
          multiple
          hidden
          onChange={(event) => {
            if (takes) {
              added.add([...(event.target.files ?? [])], takes);
            }
            event.target.value = "";
            box.current?.focus();
          }}
        />
        {clip}
        <textarea
          ref={box}
          id={id}
          rows={1}
          value={text}
          aria-label={label}
          placeholder={prompt}
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? `${id}-error` : undefined}
          className="field-sizing-content min-h-control min-w-0 flex-1 resize-none rounded-lg bg-transparent px-3 py-2 text-body text-ink placeholder:text-ink-muted"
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
        <div className="ml-auto flex flex-none">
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
