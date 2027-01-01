import { useRef, useState } from "react";
import { Button } from "../parts/Button";
import { TextField } from "../parts/Field";

interface ModelFieldProps {
  current: string;
  hint: string;
  action?: string;
  onSave: (model: string) => Promise<string | undefined>;
}

export function ModelField({ current, hint, action, onSave }: ModelFieldProps) {
  const [model, setModel] = useState(current);
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const input = useRef<HTMLInputElement>(null);

  const save = async () => {
    if (!/^[^/\s]+\/\S+$/.test(model)) {
      setError(
        "Write it as provider/model, such as anthropic/claude-sonnet-5-6.",
      );
      return false;
    }
    setBusy(true);
    const refused = await onSave(model);
    setBusy(false);
    setError(refused);
    return refused === undefined;
  };

  return (
    <form
      noValidate
      className="flex flex-col items-start gap-4"
      onSubmit={(event) => {
        event.preventDefault();
        void save().then((saved) => {
          if (!saved) {
            input.current?.focus();
          }
        });
      }}
    >
      <TextField
        label="Default model"
        hint={hint}
        value={model}
        error={error}
        inputRef={input}
        onChange={setModel}
        onLeave={
          action === undefined
            ? () => {
                if (model !== current) {
                  void save();
                }
              }
            : undefined
        }
      />
      {action === undefined ? null : (
        <Button type="submit" busy={busy}>
          {action}
        </Button>
      )}
    </form>
  );
}
