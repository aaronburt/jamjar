import {
  CaretDownIcon,
  ShieldCheckIcon,
  ShieldSlashIcon,
} from "@phosphor-icons/react";
import type { ChatChoices, Jobs, JobsState } from "../core/jobs";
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

interface SafetyCheckProps {
  on: boolean;
  onChange: Change;
}

export function SafetySwitch({ on, onChange }: SafetyCheckProps) {
  return (
    <Switch
      label="Safety check"
      on={on}
      onChange={(chosen) => void onChange({ safety_check: chosen })}
    />
  );
}

export function SafetyCheck({ on, onChange }: SafetyCheckProps) {
  const Drawing = on ? ShieldCheckIcon : ShieldSlashIcon;
  return (
    <Panel
      name="Safety check"
      hover={`Safety check, ${on ? "on" : "off"}`}
      width="form"
      face={<Drawing weight="bold" className="size-5" aria-hidden="true" />}
    >
      {() => (
        <>
          <SafetySwitch on={on} onChange={onChange} />
          <p className="text-ui">
            {on
              ? "A second model checks each web call first."
              : "You allow or deny each web call."}
          </p>
        </>
      )}
    </Panel>
  );
}
