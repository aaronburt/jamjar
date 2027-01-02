import {
  BrainIcon,
  CaretDownIcon,
  GlobeIcon,
  ShieldCheckIcon,
  ShieldSlashIcon,
  TerminalWindowIcon,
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
import { Segmented } from "../parts/Segmented";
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

function internetHint(
  { internet, safety_check }: Permissions,
  web: boolean,
): string {
  switch (internet) {
    case "offline":
      return "Commands can’t go online.";
    case "limited":
      if (!web) {
        return "Commands can only reach pip and npm while Web is off.";
      }
      return safety_check
        ? "Commands can only reach pip and npm. The safety check can open other sites."
        : "Commands can only reach pip and npm. You allow or deny other sites.";
    case "full":
      return safety_check
        ? "Commands can reach any public site. Each one is checked first."
        : "Commands can reach any public site, and nothing checks them.";
  }
}

interface PermissionsProps {
  chat: Permissions;
  settings: Settings;
  onChange: Change;
}

export function isLimited(chat: Permissions) {
  return !chat.web || !chat.commands || !chat.safety_check;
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
          <Segmented
            label="Internet for commands"
            options={internetLevels}
            value={chat.internet}
            onChange={(chosen) => void onChange({ internet: chosen })}
          />
          <p className="text-small text-ink-muted">{internetHint(chat, web)}</p>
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
  const limited = !chat.web || !chat.commands;
  const allowed = [
    { on: chat.web, name: "web", icon: GlobeIcon },
    { on: chat.commands, name: "commands", icon: TerminalWindowIcon },
  ].filter(({ on }) => on);
  const names = limited
    ? allowed.map(({ name }) => name).join(", ") || "only answer"
    : "everything";
  return (
    <Panel
      name="What this chat can do"
      hover={`What this chat can do: ${names}. Safety check, ${chat.safety_check ? "on" : "off"}`}
      width="form"
      face={
        <span
          className={`flex items-center gap-2 ${limited && allowed.length > 0 ? "px-3" : ""}`}
        >
          <Shield weight="bold" className="size-5" aria-hidden="true" />
          {limited
            ? allowed.map(({ name, icon: Drawing }) => (
                <Drawing
                  key={name}
                  weight="bold"
                  className="size-5"
                  aria-hidden="true"
                />
              ))
            : null}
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
