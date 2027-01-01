import { useEffect, useState, type Ref } from "react";
import type { Devices } from "../core/devices";
import type { Jobs, Provider, Settings } from "../core/jobs";
import type { Session } from "../core/session";
import { Banner } from "../parts/Banner";
import { Button } from "../parts/Button";
import { NumberField } from "../parts/Field";
import { Link, textLink } from "../parts/Link";
import { RadioGroup } from "../parts/RadioGroup";
import { Section } from "../parts/Section";
import { Switch } from "../parts/Switch";
import { ModelPicker } from "./ModelPicker";
import { ProviderForm, ProviderList } from "./Providers";
import { refusalWords } from "./DevicesScreen";
import { Page } from "./Shell";
import { problemWords } from "./StartScreen";

interface SettingsScreenProps {
  settings: Settings;
  providers: Provider[];
  providersSaved: number;
  jobs: Jobs;
  session: Session;
  devices: Devices;
  deviceCount: number;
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
  providers,
  providersSaved,
  jobs,
  session,
  devices,
  deviceCount,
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

  const saveInPlace = async (change: Partial<Settings>) => {
    setSaved("");
    const outcome = await jobs.saveSettings(change);
    setSaved(outcome.ok ? "Saved." : "");
    return outcome.ok ? undefined : problemWords(outcome.problem);
  };
  const picking = { jobs, providers, providersSaved };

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
      <Section title="Model providers">
        <ProviderList
          jobs={jobs}
          providers={providers}
          onRemoved={() => setSaved("Removed.")}
        />
        <ProviderForm
          jobs={jobs}
          providers={providers}
          kind="secondary"
          onSaved={() => setSaved("Saved.")}
        />
      </Section>
      <Section title="Chats">
        <ModelPicker
          {...picking}
          label="Default model"
          user="chats use"
          current={settings.default_model}
          hint="Every new chat uses it. A chat already started keeps the model it began with."
          onSave={(default_model) => saveInPlace({ default_model })}
        />
        <NumberField
          label="Chats working at once"
          value={settings.jobs_at_once}
          least={1}
          most={10}
          hint="More than this wait in the queue."
          onSave={(jobs_at_once) => saveInPlace({ jobs_at_once })}
        />
        <NumberField
          label="Pause a chat after"
          value={settings.pause_after}
          least={10}
          most={500}
          unit="model calls"
          hint="The chat waits for your reply, then carries on with a fresh count."
          onSave={(pause_after) => saveInPlace({ pause_after })}
        />
        <Switch
          label="Fold steps away when a chat finishes"
          on={settings.fold_steps}
          onChange={(on) => void save({ fold_steps: on })}
        />
      </Section>
      <Section title="Outside access">
        <ModelPicker
          {...picking}
          label="Model for the safety check"
          user="it uses"
          current={settings.classifier_model}
          hint="It looks at every web call before it goes out. A small, fast model does well."
          onSave={(classifier_model) => saveInPlace({ classifier_model })}
        />
        <RadioGroup
          label="How strict the safety check is"
          hint="A call refused twice is put to you to allow or deny."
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
            {hasClassifier
              ? "A server you switch off cannot be called, even by a chat that is already working."
              : "This is off because the safety check has no model. Choose one above."}
          </p>
        </div>
      </Section>
      <SignInSection
        session={session}
        devices={devices}
        deviceCount={deviceCount}
      />
    </Page>
  );
}

interface SignInSectionProps {
  session: Session;
  devices: Devices;
  deviceCount: number;
}

function SignInSection({ session, devices, deviceCount }: SignInSectionProps) {
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();

  useEffect(() => {
    void devices.load();
  }, [devices]);

  const signOut = async () => {
    setBusy(true);
    const outcome = await session.signOut();
    setBusy(false);
    setProblem(outcome.ok ? undefined : refusalWords(outcome));
  };

  return (
    <Section title="Sign-in">
      {problem ? (
        <Banner headline="JamJar could not sign you out.">{problem}</Banner>
      ) : null}
      <div className="flex flex-wrap items-center gap-x-6 gap-y-2">
        <Link
          to="/settings/devices"
          className={`${textLink} inline-flex min-h-control items-center text-ui font-semibold`}
        >
          Signed-in devices
          {deviceCount > 0 ? ` (${deviceCount})` : ""}
        </Link>
        <Button
          type="button"
          kind="secondary"
          busy={busy}
          onPress={() => void signOut()}
        >
          Sign out
        </Button>
      </div>
    </Section>
  );
}
