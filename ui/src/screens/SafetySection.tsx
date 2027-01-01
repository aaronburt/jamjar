import {
  CaretDownIcon,
  CaretRightIcon,
  LockSimpleIcon,
} from "@phosphor-icons/react";
import { useEffect, useId, useState } from "react";
import type { Instruction, Jobs, OwnRules, Settings } from "../core/jobs";
import { Banner } from "../parts/Banner";
import { Button } from "../parts/Button";
import { FieldError, TextArea } from "../parts/Field";
import { Link, textLink } from "../parts/Link";
import { ListRow } from "../parts/ListRow";
import { Rows } from "../parts/Rows";
import { Section } from "../parts/Section";
import { Segmented } from "../parts/Segmented";
import { Switch } from "../parts/Switch";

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
