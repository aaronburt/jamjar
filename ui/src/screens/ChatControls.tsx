import {
  BrainIcon,
  CaretDownIcon,
  ChatCircleDotsIcon,
  GlobeIcon,
  ShieldCheckIcon,
  ShieldSlashIcon,
  TerminalWindowIcon,
  WifiHighIcon,
} from "@phosphor-icons/react";
import type {
  ChatChoices,
  InternetLevel,
  Jobs,
  JobsState,
  Settings,
} from "../core/jobs";
import { BrainSlashIcon } from "../parts/BrainSlashIcon";
import { Panel } from "../parts/Panel";
import { Select } from "../parts/Select";
import { Switch } from "../parts/Switch";
import { ModelPicker, modelWords } from "./ModelPicker";

export type Change = (choices: ChatChoices) => Promise<string | undefined>;

interface ChatModelProps {
  jobs: Jobs;
  state: JobsState;
  model: string;
  level: string;
  onBar?: boolean;
  onChange: Change;
}

export function ChatModel({
  jobs,
  state,
  model,
  level,
  onBar,
  onChange,
}: ChatModelProps) {
  return (
    <Panel
      name="Model for this chat"
      hover={`Model for this chat: ${modelWords(model, level)}`}
      onBar={onBar}
      width="form"
      face={
        <>
          <span className="truncate pl-3">
            {model.slice(model.indexOf("/") + 1)}
          </span>
          <CaretDownIcon
            weight="bold"
            className="mr-3 size-4 flex-none"
            aria-hidden="true"
          />
        </>
      }
    >
      {(close) => (
        <ModelPicker
          jobs={jobs}
          providers={state.providers}
          providersSaved={state.providersSaved}
          user="this chat uses"
          current={model}
          level={level}
          onSave={(chosen, thinking) => onChange({ model: chosen, thinking })}
          onDone={close}
        />
      )}
    </Panel>
  );
}

export interface Permissions {
  web: boolean;
  commands: boolean;
  memory: boolean;
  safety_check: boolean;
  internet: InternetLevel;
  opened_sites: string[];
}

export const internetLevels: { value: InternetLevel; label: string }[] = [
  { value: "offline", label: "Offline" },
  { value: "limited", label: "Limited" },
  { value: "full", label: "Full" },
];

interface PermissionsProps {
  chat: Permissions;
  settings: Settings;
  onChange: Change;
}

const hasFullInternet = ({ commands, internet }: Permissions) =>
  commands && internet === "full";

export function showsShield(chat: Permissions) {
  return (
    !chat.web || !chat.commands || !chat.safety_check || hasFullInternet(chat)
  );
}

export function PermissionSwitches({
  chat,
  settings,
  onChange,
}: PermissionsProps) {
  const web = chat.web && settings.web_access;
  const checks =
    web ||
    (chat.commands && (settings.check_commands || chat.internet === "full"));
  const roams = web && chat.safety_check && !chat.commands;
  const asks = web && !chat.safety_check;
  return (
    <div>
      <Switch
        icon={GlobeIcon}
        label="Web"
        hint={settings.web_access ? undefined : "Switched off in Settings."}
        on={web}
        unavailable={!settings.web_access}
        onChange={(chosen) => void onChange({ web: chosen })}
      />
      {checks ? (
        <Switch
          icon={chat.safety_check ? ShieldCheckIcon : ShieldSlashIcon}
          label="Safety check"
          hint={
            roams
              ? "Any topic while Commands is off. Still checks for leaks."
              : asks
                ? "You allow or deny each web call."
                : undefined
          }
          on={chat.safety_check}
          onChange={(chosen) => void onChange({ safety_check: chosen })}
        />
      ) : null}
      <Switch
        icon={TerminalWindowIcon}
        label="Commands"
        on={chat.commands}
        onChange={(chosen) => void onChange({ commands: chosen })}
      />
      {chat.commands ? (
        <div className="flex flex-col gap-2 pb-2">
          <Select
            label="Internet for commands"
            prompt="Choose a level"
            choices={internetLevels.map(({ value, label }) => ({
              id: value,
              label,
            }))}
            value={chat.internet}
            onChange={(chosen) =>
              void onChange({ internet: chosen as InternetLevel })
            }
          />
          {web && chat.opened_sites.length > 0 ? (
            <p className="text-small wrap-anywhere text-ink-muted">
              Opened: {chat.opened_sites.join(", ")}
            </p>
          ) : null}
        </div>
      ) : null}
    </div>
  );
}

interface MemoryProps {
  on: boolean;
  onChange: Change;
}

export function MemorySwitch({ on, onChange }: MemoryProps) {
  return (
    <Switch
      icon={on ? BrainIcon : BrainSlashIcon}
      label="Memory"
      on={on}
      onChange={(chosen) => void onChange({ memory: chosen })}
    />
  );
}

export function ChatMemory({ on, onChange }: MemoryProps) {
  const Brain = on ? BrainIcon : BrainSlashIcon;
  return (
    <Panel
      name="Memory for this chat"
      hover={`Memory is switched ${on ? "on" : "off"}`}
      width="form"
      face={<Brain weight="bold" className="size-5" aria-hidden="true" />}
    >
      {() => <MemorySwitch on={on} onChange={onChange} />}
    </Panel>
  );
}

export function ChatPermissions({
  chat,
  settings,
  onChange,
}: PermissionsProps) {
  const Shield = chat.safety_check ? ShieldCheckIcon : ShieldSlashIcon;
  const { web, commands } = chat;
  const marks = [
    { on: web && !commands, name: "web", icon: GlobeIcon },
    { on: commands && !web, name: "commands", icon: TerminalWindowIcon },
    { on: !web && !commands, name: "only answer", icon: ChatCircleDotsIcon },
    {
      on: hasFullInternet(chat),
      name: "with full internet",
      icon: WifiHighIcon,
    },
  ].filter(({ on }) => on);
  const names = [
    ...(web && commands ? ["everything"] : []),
    ...marks.map(({ name }) => name),
  ].join(", ");
  return (
    <Panel
      name="What this chat can do"
      hover={`What this chat can do: ${names}. Safety check, ${chat.safety_check ? "on" : "off"}`}
      width="form"
      face={
        <span
          className={`flex items-center gap-2 ${marks.length > 0 ? "px-3" : ""}`}
        >
          <Shield weight="bold" className="size-5" aria-hidden="true" />
          {marks.map(({ name, icon: Drawing }) => (
            <Drawing
              key={name}
              weight="bold"
              className="size-5"
              aria-hidden="true"
            />
          ))}
        </span>
      }
    >
      {() => (
        <PermissionSwitches
          chat={chat}
          settings={settings}
          onChange={onChange}
        />
      )}
    </Panel>
  );
}
