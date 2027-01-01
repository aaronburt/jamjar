import {
  BrainIcon,
  CaretDownIcon,
  GlobeIcon,
  ShieldCheckIcon,
  ShieldSlashIcon,
  TerminalWindowIcon,
} from "@phosphor-icons/react";
import type { ChatChoices, Jobs, JobsState, Settings } from "../core/jobs";
import { BrainSlashIcon } from "../parts/BrainSlashIcon";
import { Panel } from "../parts/Panel";
import { Switch } from "../parts/Switch";
import { ModelPicker } from "./ModelPicker";

export type Change = (choices: ChatChoices) => Promise<string | undefined>;

interface ChatModelProps {
  jobs: Jobs;
  state: JobsState;
  model: string;
  onBar?: boolean;
  onChange: Change;
}

export function ChatModel({
  jobs,
  state,
  model,
  onBar,
  onChange,
}: ChatModelProps) {
  return (
    <Panel
      name="Model for this chat"
      hover={`Model for this chat: ${model}`}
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
          onSave={async (chosen) => {
            const refused = await onChange({ model: chosen });
            if (refused === undefined) {
              close();
            }
            return refused;
          }}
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
  const checks = web || (chat.commands && settings.check_commands);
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
