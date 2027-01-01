import type { NumberName, Settings, SettingsChange } from "../core/jobs";
import { NumberField } from "./Field";

export interface NumberRowProps {
  settings: Settings;
  setting: NumberName;
  label: string;
  unit?: string;
  size?: number;
  onSave: (change: SettingsChange) => Promise<string | undefined>;
}

export function NumberRow({
  settings,
  setting,
  label,
  unit,
  size = 1,
  onSave,
}: NumberRowProps) {
  const { value, start, least, most } = settings.numbers[setting];
  return (
    <li>
      <NumberField
        label={label}
        value={value / size}
        start={start / size}
        least={least / size}
        most={most / size}
        unit={unit}
        onSave={(number) => onSave({ numbers: { [setting]: number * size } })}
      />
    </li>
  );
}
