import { useState } from "react";
import { Banner } from "./Banner";
import { Button } from "./Button";
import { FieldError, TextArea } from "./Field";

interface InstructionsBoxProps {
  label: string;
  saved: string;
  start: string;
  most: number;
  action: string;
  secondary?: boolean;
  onSave: (text: string) => Promise<string | undefined>;
}

export function InstructionsBox({
  label,
  saved,
  start,
  most,
  action,
  secondary = false,
  onSave,
}: InstructionsBoxProps) {
  const [text, setText] = useState(saved);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();
  const empty = text.trim() === "";

  const save = async () => {
    setBusy(true);
    setProblem(await onSave(text));
    setBusy(false);
  };

  return (
    <div className="flex flex-col gap-4">
      <TextArea label={label} value={text} most={most} onChange={setText} />
      {empty ? (
        <FieldError>
          Write at least a few words, or go back to the default.
        </FieldError>
      ) : null}
      {problem ? (
        <Banner headline="JamJar could not save your instructions.">
          {problem}
        </Banner>
      ) : null}
      <div className="flex flex-wrap gap-3">
        <Button
          type="button"
          kind={secondary ? "secondary" : "primary"}
          busy={busy}
          unavailable={empty || text.trim() === saved}
          onPress={() => void save()}
        >
          {action}
        </Button>
        {text.trim() === start ? null : (
          <Button type="button" kind="quiet" onPress={() => setText(start)}>
            Back to default
          </Button>
        )}
      </div>
    </div>
  );
}
