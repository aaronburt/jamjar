import {
  ArrowLeftIcon,
  BrainIcon,
  CaretLeftIcon,
  CaretRightIcon,
  ChatCircleIcon,
  CpuIcon,
  DesktopIcon,
  DeviceMobileIcon,
  KeyIcon,
  MoonIcon,
  NotePencilIcon,
  PaletteIcon,
  ShieldCheckIcon,
  SunIcon,
  type Icon,
} from "@phosphor-icons/react";
import { useState, useSyncExternalStore, type Ref } from "react";
import type { Devices, DevicesState } from "../core/devices";
import type { Jobs, JobsState, Settings } from "../core/jobs";
import { settingsSections, type SettingsSection } from "../core/router";
import type { Session } from "../core/session";
import type { Theme, ThemeChoice } from "../core/theme";
import { Banner } from "../parts/Banner";
import { Button } from "../parts/Button";
import { NameField, NumberField, TimeField } from "../parts/Field";
import { IconLink } from "../parts/JobList";
import { Link, textLink } from "../parts/Link";
import { ListRow } from "../parts/ListRow";
import { Rows } from "../parts/Rows";
import { SearchSelect } from "../parts/SearchSelect";
import { Section } from "../parts/Section";
import { Segmented } from "../parts/Segmented";
import { defaultServiceName } from "../parts/ServiceName";
import { Switch } from "../parts/Switch";
import { useWide } from "../parts/useWide";
import { InstructionsSection } from "./InstructionsSection";
import { MemorySection } from "./MemorySection";
import { ModelRow } from "./ModelRow";
import { Owner } from "./Owner";
import { Providers } from "./Providers";
import { levelName, SafetySection } from "./SafetySection";
import { SignInSection } from "./SignInSection";
import { problemWords } from "./StartScreen";

const sections: Record<SettingsSection, { title: string; icon: Icon }> = {
  models: { title: "Models", icon: CpuIcon },
  chats: { title: "Chats", icon: ChatCircleIcon },
  "safety-check": { title: "Safety check", icon: ShieldCheckIcon },
  instructions: { title: "Instructions", icon: NotePencilIcon },
  memory: { title: "Memory", icon: BrainIcon },
  appearance: { title: "Appearance", icon: PaletteIcon },
  "sign-in": { title: "Sign-in", icon: KeyIcon },
};

export function settingsTitle(section?: SettingsSection): string {
  return section ? `${sections[section].title} settings` : "Settings";
}

interface SettingsScreenProps {
  section?: SettingsSection;
  chatsAt: string;
  state: JobsState;
  jobs: Jobs;
  session: Session;
  devices: Devices;
  devicesState: DevicesState;
  theme: Theme;
  titleRef: Ref<HTMLHeadingElement>;
}

export function SettingsScreen({
  section: asked,
  chatsAt,
  titleRef,
  ...known
}: SettingsScreenProps) {
  const wide = useWide();
  const theme = useSyncExternalStore(known.theme.subscribe, known.theme.get);
  const section = asked ?? (wide ? "models" : undefined);
  const title = section ? sections[section].title : "Settings";
  const { settings, providers } = known.state;
  const on = providers.filter(({ state }) => state === "on").length;
  const waiting = known.state.memory.waiting.length;
  const values: Partial<Record<SettingsSection, string>> = {
    models: `${on} ${on === 1 ? "provider" : "providers"}`,
    "safety-check": settings ? levelName(settings.classifier_strictness) : "",
    appearance: themeNames[theme],
  };

  const list = (
    <ul className="flex flex-col gap-1 p-2">
      {settingsSections.map((each) => {
        const { title: name, icon: Drawing } = sections[each];
        const current = each === section;
        return (
          <li key={each}>
            <Link
              to={`/settings/${each}`}
              current={current}
              className={`flex h-control-lg items-center gap-3 rounded-md px-3 text-ui text-ink no-underline -outline-offset-2 wide:h-control wide:text-small ${current ? "bg-page font-bold" : "font-semibold hover:bg-surface-hover"}`}
            >
              <Drawing
                weight="bold"
                className="size-5 flex-none"
                aria-hidden="true"
              />
              <span className="min-w-0 flex-1">{name}</span>
              {each === "memory" && waiting > 0 ? (
                <span className="inline-flex h-6 min-w-6 flex-none items-center justify-center rounded-pill bg-ink px-2 text-small font-bold text-on-ink tabular-nums">
                  {waiting}
                  <span className="sr-only"> waiting for you</span>
                </span>
              ) : null}
              {wide ? null : (
                <>
                  <span className="text-small font-regular text-ink-muted">
                    {values[each]}
                  </span>
                  <CaretRightIcon
                    weight="bold"
                    className="size-4 flex-none text-ink-muted"
                    aria-hidden="true"
                  />
                </>
              )}
            </Link>
          </li>
        );
      })}
    </ul>
  );

  const body = section ? (
    <div className="mx-auto flex w-full max-w-measure flex-col gap-5">
      {wide ? (
        <h1 ref={titleRef} tabIndex={-1} className="font-display text-title-md">
          {title}
        </h1>
      ) : null}
      <SectionBody key={section} section={section} {...known} />
    </div>
  ) : null;

  if (wide) {
    return (
      <div className="flex h-dvh bg-page font-sans text-ink">
        <nav
          aria-label="Settings"
          className="flex w-full max-w-sidebar flex-none flex-col bg-surface"
        >
          <div className="flex h-16 flex-none items-center gap-1 border-b-2 border-hairline px-2">
            <IconLink to={chatsAt} name="Back to chats" icon={ArrowLeftIcon} />
            <span className="font-display text-title-sm">Settings</span>
          </div>
          <div className="min-h-0 flex-1 overflow-y-auto">{list}</div>
          <Owner jobs={known.jobs} name={settings?.owner_name} atSettings />
        </nav>
        <main className="relative min-h-0 min-w-0 flex-1 overflow-y-auto px-10 py-8">
          {body}
        </main>
      </div>
    );
  }
  return (
    <div className="flex h-dvh flex-col bg-page font-sans text-ink">
      <header className="flex flex-none items-center gap-1 bg-surface p-1">
        <IconLink
          to={section ? "/settings" : "/chats"}
          name={section ? "All settings" : "All chats"}
          icon={CaretLeftIcon}
        />
        <h1 ref={titleRef} tabIndex={-1} className="font-display text-title-sm">
          {title}
        </h1>
      </header>
      {section ? (
        <main className="relative min-h-0 flex-1 overflow-y-auto px-4 py-3">
          {body}
        </main>
      ) : (
        <main className="min-h-0 flex-1 overflow-y-auto">
          <nav aria-label="Settings">{list}</nav>
        </main>
      )}
    </div>
  );
}

const themeNames: Record<ThemeChoice, string> = {
  device: "Device",
  light: "Light",
  dark: "Dark",
};

type SectionBodyProps = Omit<
  SettingsScreenProps,
  "section" | "chatsAt" | "titleRef"
> & { section: SettingsSection };

function SectionBody({
  section,
  state,
  jobs,
  session,
  devices,
  devicesState,
  theme,
}: SectionBodyProps) {
  const [problem, setProblem] = useState<string>();
  const [said, setSaid] = useState("");
  const { settings } = state;

  if (!settings) {
    return state.reading === "failed" ? (
      <>
        <Banner headline="JamJar could not read your settings.">
          Check that it is running, then try again.
        </Banner>
        <Button type="button" onPress={() => void jobs.load()}>
          Try again
        </Button>
      </>
    ) : (
      <output className="text-body text-ink-muted">
        Reading your settings.
      </output>
    );
  }

  const saveInPlace = async (change: Partial<Settings>) => {
    setSaid("");
    const outcome = await jobs.saveSettings(change);
    setSaid(outcome.ok ? "Saved." : "");
    return outcome.ok ? undefined : problemWords(outcome.problem);
  };
  const save = (change: Partial<Settings>) => {
    void saveInPlace(change).then(setProblem);
  };

  const content = () => {
    switch (section) {
      case "models":
        return (
          <Models
            state={state}
            settings={settings}
            jobs={jobs}
            onSave={saveInPlace}
            onDone={setSaid}
          />
        );
      case "chats":
        return (
          <Chats
            settings={settings}
            onSave={save}
            onSaveInPlace={saveInPlace}
          />
        );
      case "safety-check":
        return (
          <SafetySection
            settings={settings}
            jobs={jobs}
            onSave={save}
            onSaveInPlace={saveInPlace}
          />
        );
      case "instructions":
        return <InstructionsSection settings={settings} onSave={saveInPlace} />;
      case "memory":
        return (
          <MemorySection jobs={jobs} memory={state.memory} onDone={setSaid} />
        );
      case "appearance":
        return (
          <Appearance
            settings={settings}
            theme={theme}
            onSave={save}
            onSaveInPlace={saveInPlace}
          />
        );
      case "sign-in":
        return (
          <SignInSection
            state={devicesState}
            devices={devices}
            session={session}
            onDone={setSaid}
          />
        );
    }
  };

  return (
    <>
      {problem ? (
        <Banner headline="JamJar could not save that.">{problem}</Banner>
      ) : null}
      <output className="sr-only">{said}</output>
      {content()}
    </>
  );
}

interface ModelsProps {
  state: JobsState;
  settings: Settings;
  jobs: Jobs;
  onSave: (change: Partial<Settings>) => Promise<string | undefined>;
  onDone: (words: string) => void;
}

function Models({ state, settings, jobs, onSave, onDone }: ModelsProps) {
  const { providers, providersSaved } = state;
  const picking = { jobs, providers, providersSaved };
  return (
    <>
      <Providers jobs={jobs} providers={providers} onDone={onDone} />
      <Section title="Which model does what">
        <Rows label="Which model does what">
          <ModelRow
            {...picking}
            title="New chats"
            user="new chats use"
            current={settings.default_model}
            onSave={(default_model) => onSave({ default_model })}
          />
          <ModelRow
            {...picking}
            title="Safety check"
            user="it uses"
            current={settings.classifier_model}
            onSave={(classifier_model) => onSave({ classifier_model })}
          />
          <ModelRow
            {...picking}
            title="Chat titles"
            user="they use"
            current={settings.title_model}
            onSave={(title_model) => onSave({ title_model })}
          />
          <ModelRow
            {...picking}
            title="Home page heading"
            user="it uses"
            current={settings.heading_model}
            onSave={(heading_model) => onSave({ heading_model })}
          />
        </Rows>
      </Section>
    </>
  );
}

interface ChatsProps {
  settings: Settings;
  onSave: (change: Partial<Settings>) => void;
  onSaveInPlace: (change: Partial<Settings>) => Promise<string | undefined>;
}

function Chats({ settings, onSave, onSaveInPlace }: ChatsProps) {
  return (
    <>
      <Rows label="Chats">
        <li>
          <Switch
            label="Web access"
            on={settings.web_access}
            onChange={(web_access) => onSave({ web_access })}
          />
        </li>
        <li>
          <Switch
            label="Automatic summaries"
            hint={
              settings.automatic_summaries && settings.title_model === ""
                ? "Waits until Chat titles has a model in Models."
                : undefined
            }
            on={settings.automatic_summaries}
            onChange={(automatic_summaries) => onSave({ automatic_summaries })}
          />
        </li>
        <li>
          <NumberField
            label="Chats working at once"
            value={settings.jobs_at_once}
            least={1}
            most={10}
            onSave={(jobs_at_once) => onSaveInPlace({ jobs_at_once })}
          />
        </li>
        <li>
          <NumberField
            label="Pause a chat after"
            value={settings.pause_after}
            least={10}
            most={500}
            unit="model calls"
            onSave={(pause_after) => onSaveInPlace({ pause_after })}
          />
        </li>
      </Rows>
      {settings.web_access && settings.classifier_model === "" ? (
        <p className="text-small text-ink-muted">
          The safety check has no model, so only chats with the check off can
          use the web.{" "}
          <Link to="/settings/models" className={textLink}>
            Choose one in Models
          </Link>
        </p>
      ) : null}
    </>
  );
}

interface AppearanceProps {
  settings: Settings;
  theme: Theme;
  onSave: (change: Partial<Settings>) => void;
  onSaveInPlace: (change: Partial<Settings>) => Promise<string | undefined>;
}

function Appearance({
  settings,
  theme,
  onSave,
  onSaveInPlace,
}: AppearanceProps) {
  const wide = useWide();
  const chosen = useSyncExternalStore(theme.subscribe, theme.get);
  return (
    <>
      <Rows label="Appearance">
        <li>
          <NameField
            label="JamJar’s name"
            value={settings.service_name}
            example={defaultServiceName}
            most={30}
            onSave={(service_name) => onSaveInPlace({ service_name })}
          />
        </li>
        <ListRow title="Theme" under>
          <Segmented
            label="Theme"
            options={[
              {
                value: "device",
                label: themeNames.device,
                icon: wide ? DesktopIcon : DeviceMobileIcon,
              },
              { value: "light", label: themeNames.light, icon: SunIcon },
              { value: "dark", label: themeNames.dark, icon: MoonIcon },
            ]}
            value={chosen}
            onChange={theme.choose}
          />
        </ListRow>
        <li>
          <Switch
            label="Fold steps when a chat finishes"
            on={settings.fold_steps}
            onChange={(fold_steps) => onSave({ fold_steps })}
          />
        </li>
      </Rows>
      <HomeHeading
        settings={settings}
        onSave={onSave}
        onSaveInPlace={onSaveInPlace}
      />
    </>
  );
}

const partsOfDay = [
  { label: "Morning starts at", setting: "heading_morning" },
  { label: "Afternoon starts at", setting: "heading_afternoon" },
  { label: "Evening starts at", setting: "heading_evening" },
  { label: "Night starts at", setting: "heading_night" },
] as const;

function HomeHeading({ settings, onSave, onSaveInPlace }: ChatsProps) {
  return (
    <Section title="Home page heading">
      <Rows label="Home page heading">
        <li>
          <Switch
            label="Suggested heading"
            hint={
              settings.suggested_heading && settings.heading_model === ""
                ? "Waits until Home page heading has a model in Models."
                : undefined
            }
            on={settings.suggested_heading}
            onChange={(suggested_heading) => onSave({ suggested_heading })}
          />
        </li>
        {settings.suggested_heading ? (
          <>
            {partsOfDay.map(({ label, setting }) => (
              <li key={setting}>
                <TimeField
                  label={label}
                  value={settings[setting]}
                  onSave={(time) => onSaveInPlace({ [setting]: time })}
                />
              </li>
            ))}
            <li>
              <NumberField
                label="Recent chats it sees"
                value={settings.heading_chats}
                least={1}
                most={50}
                onSave={(heading_chats) => onSaveInPlace({ heading_chats })}
              />
            </li>
            <li className="py-3">
              <SearchSelect
                label="Time zone"
                hint=""
                empty="No time zone has that name."
                names={Intl.supportedValuesOf("timeZone")}
                value={settings.time_zone}
                listedOnly
                onChoose={(time_zone) => onSave({ time_zone })}
              />
            </li>
          </>
        ) : null}
      </Rows>
    </Section>
  );
}
