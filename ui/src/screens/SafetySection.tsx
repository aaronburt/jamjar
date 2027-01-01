import {
  CaretDownIcon,
  CaretRightIcon,
  CheckCircleIcon,
  LockSimpleIcon,
  QuestionIcon,
  XCircleIcon,
} from "@phosphor-icons/react";
import { useEffect, useId, useState } from "react";
import type {
  Instruction,
  Jobs,
  OwnRules,
  Settings,
  Trial,
  TrialOutcome,
} from "../core/jobs";
import { Banner } from "../parts/Banner";
import { Button } from "../parts/Button";
import { FieldError, TextArea, TextField } from "../parts/Field";
import { Link, textLink } from "../parts/Link";
import { ListRow } from "../parts/ListRow";
import { Rows } from "../parts/Rows";
import { Section } from "../parts/Section";
import { Segmented } from "../parts/Segmented";
import { Select } from "../parts/Select";
import { Switch } from "../parts/Switch";
import { problemWords } from "./StartScreen";

type Save = (change: Partial<Settings>) => Promise<string | undefined>;

interface SafetySectionProps {
  settings: Settings;
  jobs: Jobs;
  onSave: (change: Partial<Settings>) => void;
  onSaveInPlace: Save;
}

const longestRules = 1000;

const levels: {
  value: Settings["classifier_strictness"];
  label: string;
  meaning: string;
}[] = [
  {
    value: "lenient",
    label: "Lenient",
    meaning: "Allows anything that could plausibly help.",
  },
  {
    value: "balanced",
    label: "Balanced",
    meaning: "Allows what your request needs, and what reasonably serves it.",
  },
  {
    value: "strict",
    label: "Strict",
    meaning: "Allows only what your request plainly needs.",
  },
];

export function levelName(level: Settings["classifier_strictness"]): string {
  return levels.find(({ value }) => value === level)?.label ?? "";
}

const none: OwnRules = {
  classifier_relaxed_about: "",
  classifier_strict_about: "",
};

function sameRules(one: OwnRules, other: OwnRules): boolean {
  return (
    one.classifier_relaxed_about.trim() === other.classifier_relaxed_about &&
    one.classifier_strict_about.trim() === other.classifier_strict_about
  );
}

export function SafetySection({
  settings,
  jobs,
  onSave,
  onSaveInPlace,
}: SafetySectionProps) {
  const [rules, setRules] = useState<OwnRules>({
    classifier_relaxed_about: settings.classifier_relaxed_about,
    classifier_strict_about: settings.classifier_strict_about,
  });
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();
  const level = levels.find(
    ({ value }) => value === settings.classifier_strictness,
  );
  const commands = settings.check_commands;

  const save = async () => {
    setBusy(true);
    setProblem(await onSaveInPlace(rules));
    setBusy(false);
  };

  return (
    <>
      {settings.classifier_model === "" ? (
        <p className="text-ui">
          The safety check has no model.{" "}
          <Link to="/settings/models" className={textLink}>
            Choose one in Models
          </Link>
        </p>
      ) : null}
      <Rows label="How the safety check works">
        <ListRow title="Level" under sub={level?.meaning}>
          <Segmented
            label="Level"
            options={levels}
            value={settings.classifier_strictness}
            onChange={(classifier_strictness) =>
              onSave({ classifier_strictness })
            }
          />
        </ListRow>
        <li>
          <Switch
            label="Check commands too"
            hint="One more model call for every command."
            on={commands}
            onChange={(check_commands) => onSave({ check_commands })}
          />
        </li>
      </Rows>
      <Section title="Your own instructions">
        <div className="flex flex-col gap-4">
          <TextArea
            label="Be relaxed about"
            value={rules.classifier_relaxed_about}
            most={longestRules}
            example="For example, reading news sites"
            onChange={(classifier_relaxed_about) =>
              setRules({ ...rules, classifier_relaxed_about })
            }
          />
          <TextArea
            label="Be strict about"
            value={rules.classifier_strict_about}
            most={longestRules}
            example={
              commands
                ? "For example, deleting files"
                : "For example, shops and social media"
            }
            onChange={(classifier_strict_about) =>
              setRules({ ...rules, classifier_strict_about })
            }
          />
          <p className="flex gap-3 text-small text-ink-muted">
            <LockSimpleIcon
              weight="bold"
              className="size-5 flex-none"
              aria-hidden="true"
            />
            <span>
              Always on: refuses to send out a password, key or personal details
              your request doesn’t need.
            </span>
          </p>
          <FullInstructions
            key={[
              settings.classifier_strictness,
              commands,
              settings.classifier_relaxed_about,
              settings.classifier_strict_about,
            ].join("\n")}
            jobs={jobs}
          />
        </div>
      </Section>
      <TryIt jobs={jobs} rules={rules} commands={commands} />
      {problem ? (
        <Banner headline="JamJar could not save your instructions.">
          {problem}
        </Banner>
      ) : null}
      <div className="flex flex-wrap gap-3">
        <Button
          type="button"
          busy={busy}
          unavailable={sameRules(rules, settings)}
          onPress={() => void save()}
        >
          Save instructions
        </Button>
        {sameRules(rules, none) ? null : (
          <Button type="button" kind="quiet" onPress={() => setRules(none)}>
            Back to default
          </Button>
        )}
      </div>
    </>
  );
}

function FullInstructions({ jobs }: { jobs: Jobs }) {
  const id = useId();
  const [open, setOpen] = useState(false);
  const [read, setRead] = useState<Instruction[] | "failed">();

  useEffect(() => {
    if (!open) {
      return undefined;
    }
    let left = false;
    void jobs.instructions().then((instructions) => {
      if (!left) {
        setRead(instructions ?? "failed");
      }
    });
    return () => {
      left = true;
    };
  }, [jobs, open]);

  const Caret = open ? CaretDownIcon : CaretRightIcon;
  return (
    <div className="flex flex-col gap-2">
      <button
        type="button"
        aria-expanded={open}
        aria-controls={id}
        className="inline-flex min-h-control cursor-pointer items-center gap-2 self-start rounded-sm text-ui font-semibold"
        onClick={() => setOpen(!open)}
      >
        <Caret weight="bold" className="size-4" aria-hidden="true" />
        Full instructions
      </button>
      <div id={id} hidden={!open}>
        {read === "failed" ? (
          <FieldError>
            JamJar could not read them. Close this and open it again.
          </FieldError>
        ) : read === undefined ? (
          <output className="text-small text-ink-muted">Reading them.</output>
        ) : (
          <div className="flex flex-col gap-3 rounded-md bg-surface p-4 text-small">
            {read.map(({ text, own }) => (
              <p
                key={text}
                className={`border-l-4 pl-3 wrap-anywhere whitespace-pre-wrap ${own ? "border-ink font-semibold" : "border-transparent"}`}
              >
                {text}
              </p>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}

const kinds: { id: Trial["kind"]; label: string; field: string }[] = [
  { id: "command", label: "Run a command", field: "Command" },
  { id: "page", label: "Open a page", field: "Address" },
  { id: "search", label: "Search for", field: "Words" },
];

interface TryItProps {
  jobs: Jobs;
  rules: OwnRules;
  commands: boolean;
}

function TryIt({ jobs, rules, commands }: TryItProps) {
  const offered = kinds.filter(({ id }) => commands || id !== "command");
  const [message, setMessage] = useState("");
  const [chosen, setChosen] = useState<Trial["kind"]>();
  const [call, setCall] = useState("");
  const [busy, setBusy] = useState(false);
  const [empty, setEmpty] = useState(false);
  const [outcome, setOutcome] = useState<TrialOutcome>();
  const kind = offered.find(({ id }) => id === chosen) ?? offered[0];

  const check = async () => {
    if (!kind) {
      return;
    }
    setOutcome(undefined);
    const incomplete = message.trim() === "" || call.trim() === "";
    setEmpty(incomplete);
    if (incomplete) {
      return;
    }
    setBusy(true);
    setOutcome(
      await jobs.trySafetyCheck({ ...rules, message, kind: kind.id, call }),
    );
    setBusy(false);
  };

  return (
    <Section title="Try it">
      <form
        noValidate
        className="flex flex-col items-start gap-4"
        onSubmit={(event) => {
          event.preventDefault();
          if (!busy) {
            void check();
          }
        }}
      >
        <TextField
          label="You ask"
          value={message}
          example="Something you might ask a chat"
          error={
            empty && message.trim() === ""
              ? "Type something you might ask a chat."
              : undefined
          }
          onChange={setMessage}
        />
        <div className="flex w-full flex-col gap-4 wide:flex-row">
          <Select
            label="The chat wants to"
            prompt=""
            choices={offered}
            value={kind?.id ?? null}
            onChange={(id) => setChosen(id as Trial["kind"])}
          />
          <TextField
            label={kind?.field ?? ""}
            value={call}
            error={
              empty && call.trim() === ""
                ? "Type what the chat wants."
                : undefined
            }
            onChange={setCall}
          />
        </div>
        <Button type="submit" kind="secondary" busy={busy}>
          Check this
        </Button>
        {outcome?.ok === false ? (
          <Banner headline="That could not be checked.">
            {problemWords(outcome.problem)}
          </Banner>
        ) : null}
        <output className="w-full">
          {outcome?.ok ? <Verdict {...outcome} /> : null}
        </output>
      </form>
    </Section>
  );
}

const verdicts = {
  allowed: { icon: CheckCircleIcon, words: "Allowed", look: "bg-surface" },
  refused: {
    icon: XCircleIcon,
    words: "Refused",
    look: "bg-danger-tint text-danger",
  },
  unclear: {
    icon: QuestionIcon,
    words: "No clear answer",
    look: "bg-surface",
  },
};

function Verdict({
  verdict,
  note,
}: {
  verdict: keyof typeof verdicts;
  note: string;
}) {
  const { icon: Drawing, words, look } = verdicts[verdict];
  return (
    <p className={`flex gap-3 rounded-md px-4 py-3 text-ui ${look}`}>
      <Drawing weight="bold" className="size-6 flex-none" aria-hidden="true" />
      <span className="text-ink">
        <strong>{words}</strong>
        {note ? `. ${note}` : ""}
      </span>
    </p>
  );
}
