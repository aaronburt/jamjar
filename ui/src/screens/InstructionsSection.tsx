import { useState } from "react";
import type { Settings } from "../core/jobs";
import { Banner } from "../parts/Banner";
import { Button } from "../parts/Button";
import { FieldError, TextArea } from "../parts/Field";

const longestInstructions = 4000;

interface InstructionsSectionProps {
  settings: Settings;
  onSave: (change: Partial<Settings>) => Promise<string | undefined>;
}

export function InstructionsSection({
  settings,
  onSave,
}: InstructionsSectionProps) {
  const { instructions: saved, default_instructions: first } = settings;
  const [text, setText] = useState(saved);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();
  const empty = text.trim() === "";

  const save = async () => {
    setBusy(true);
    setProblem(await onSave({ instructions: text }));
    setBusy(false);
  };

  return (
    <>
      <TextArea
        label="For every chat"
        value={text}
        most={longestInstructions}
        onChange={setText}
      />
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
          busy={busy}
          unavailable={empty || text.trim() === saved}
          onPress={() => void save()}
        >
          Save instructions
        </Button>
        {text.trim() === first ? null : (
          <Button type="button" kind="quiet" onPress={() => setText(first)}>
            Back to default
          </Button>
        )}
      </div>
    </>
  );
}
