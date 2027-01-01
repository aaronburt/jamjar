import { useState, type Ref } from "react";
import type { Jobs, Settings } from "../core/jobs";
import { Banner } from "../parts/Banner";
import { RadioGroup } from "../parts/RadioGroup";
import { Section } from "../parts/Section";
import { Switch } from "../parts/Switch";
import { ModelField } from "./ModelField";
import { Page } from "./Shell";
import { problemWords } from "./StartScreen";

interface SettingsScreenProps {
  settings: Settings;
  jobs: Jobs;
  titleRef: Ref<HTMLHeadingElement>;
}

const levels: {
  value: Settings["classifier_strictness"];
  label: string;
  hint: string;
}[] = [
  {
    value: "lenient",
    label: "Lenient",
    hint: "Allows any call that could plausibly help with what you asked.",
  },
  {
    value: "balanced",
    label: "Balanced",
    hint: "Allows calls your request plainly needs, and calls that reasonably serve it.",
  },
  {
    value: "strict",
    label: "Strict",
    hint: "Allows only calls your request plainly needs.",
  },
];

export function SettingsScreen({
  settings,
  jobs,
  titleRef,
}: SettingsScreenProps) {
  const [problem, setProblem] = useState<string>();
  const [saved, setSaved] = useState("");
  const hasClassifier = settings.classifier_model !== "";

  const save = async (change: Parameters<Jobs["saveSettings"]>[0]) => {
    setSaved("");
    const outcome = await jobs.saveSettings(change);
    setProblem(outcome.ok ? undefined : problemWords(outcome.problem));
    setSaved(outcome.ok ? "Saved." : "");
  };

  return (
    <Page>
      <div className="flex flex-col gap-2">
        <h1 ref={titleRef} tabIndex={-1} className="font-display text-title-lg">
          Settings
        </h1>
        <p className="max-w-prose text-body text-ink-muted">
          Changes are saved as you make them and take effect at once.
        </p>
      </div>
      {problem ? (
        <Banner headline="JamJar could not save that.">{problem}</Banner>
      ) : null}
      <output className="sr-only">{saved}</output>
      <Section title="Jobs">
        <ModelField
          current={settings.default_model}
          hint="Written as provider/model. Every new job uses it. A job already started keeps the model it began with."
          onSave={async (model) => {
            const outcome = await jobs.saveSettings({ default_model: model });
            setSaved(outcome.ok ? "Saved." : "");
            return outcome.ok ? undefined : problemWords(outcome.problem);
          }}
        />
      </Section>
      <Section title="Outside access">
        <RadioGroup
          label="How strict the safety check is"
          hint={
            hasClassifier
              ? `${settings.classifier_model} checks each call. A call refused twice is put to you to allow or deny.`
              : "A call refused twice is put to you to allow or deny."
          }
          options={levels}
          value={settings.classifier_strictness}
          onChange={(level) => void save({ classifier_strictness: level })}
        />
        <div className="flex max-w-prose flex-col">
          <h3 className="text-ui font-semibold">Outside servers</h3>
          <Switch
            label="Web search"
            hint="Searches the web and reads pages."
            on={hasClassifier && settings.web_access}
            unavailable={!hasClassifier}
            onChange={(on) => void save({ web_access: on })}
          />
          <p className="text-small text-ink-muted">
            {hasClassifier ? (
              "A server you switch off cannot be called, even by a job that is already working."
            ) : (
              <>
                This is off because the safety check has no model. Name one in{" "}
                <code className="font-mono wrap-anywhere">
                  JAMJAR_CLASSIFIER_MODEL
                </code>{" "}
                in the settings file, then restart JamJar.
              </>
            )}
          </p>
        </div>
      </Section>
    </Page>
  );
}
