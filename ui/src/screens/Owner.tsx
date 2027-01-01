import { GearSixIcon, UserIcon } from "@phosphor-icons/react";
import { useRef, useState } from "react";
import { Button as Trigger, DialogTrigger } from "react-aria-components";
import type { Jobs } from "../core/jobs";
import { Button } from "../parts/Button";
import { TextField } from "../parts/Field";
import { IconLink } from "../parts/JobList";
import { PanelBody } from "../parts/Panel";
import { problemWords } from "./StartScreen";

const longestName = 50;

interface NameFormProps {
  jobs: Jobs;
  name: string;
  onSaved?: () => void;
}

export function NameForm({ jobs, name, onSaved }: NameFormProps) {
  const [text, setText] = useState(name);
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const input = useRef<HTMLInputElement>(null);

  const save = async () => {
    const chosen = text.trim();
    const length = [...chosen].length;
    const refused =
      length === 0
        ? "Type your name first."
        : length > longestName
          ? `That name has ${length} characters. It can have at most ${longestName}.`
          : undefined;
    setError(refused);
    if (refused) {
      input.current?.focus();
      return;
    }
    setBusy(true);
    const outcome = await jobs.saveSettings({ owner_name: chosen });
    setBusy(false);
    if (!outcome.ok) {
      setError(problemWords(outcome.problem));
      input.current?.focus();
      return;
    }
    onSaved?.();
  };

  return (
    <form
      noValidate
      className="flex w-full max-w-field flex-col items-start gap-4"
      onSubmit={(event) => {
        event.preventDefault();
        if (!busy) {
          void save();
        }
      }}
    >
      <TextField
        label="Your name"
        person
        value={text}
        error={error}
        inputRef={input}
        onChange={setText}
      />
      <Button type="submit" busy={busy}>
        Save
      </Button>
    </form>
  );
}

interface OwnerProps {
  jobs: Jobs;
  name?: string;
  atSettings?: boolean;
}

export function Owner({ jobs, name, atSettings = false }: OwnerProps) {
  const [initial] = name ?? "";
  return (
    <div className="flex flex-none items-center gap-1 border-t-2 border-hairline p-2">
      <div className="flex min-w-0 flex-1">
        {name === undefined ? null : (
          <DialogTrigger>
            <Trigger className="flex min-h-control max-w-full cursor-pointer items-center gap-3 rounded-md pr-3 pl-2 text-left text-small font-bold text-ink -outline-offset-2 hover:bg-surface-hover aria-expanded:bg-surface-hover">
              <span
                aria-hidden="true"
                className="flex size-8 flex-none items-center justify-center rounded-pill bg-ink text-on-ink"
              >
                {initial ? (
                  initial.toLocaleUpperCase()
                ) : (
                  <UserIcon weight="bold" className="size-5" />
                )}
              </span>
              <span className="min-w-0 truncate">
                {name ? <span className="sr-only">Your name: </span> : null}
                {name || "Add your name"}
              </span>
            </Trigger>
            <PanelBody name="Your name" width="form">
              {(close) => <NameForm jobs={jobs} name={name} onSaved={close} />}
            </PanelBody>
          </DialogTrigger>
        )}
      </div>
      <IconLink
        to="/settings"
        name="Settings"
        icon={GearSixIcon}
        current={atSettings}
      />
    </div>
  );
}
