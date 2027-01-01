import type { Settings, SettingsChange } from "../core/jobs";
import { Fold } from "../parts/Fold";
import { InstructionsBox } from "../parts/InstructionsBox";

interface InstructionsSectionProps {
  settings: Settings;
  onSave: (change: SettingsChange) => Promise<string | undefined>;
}

export function InstructionsSection({
  settings,
  onSave,
}: InstructionsSectionProps) {
  return (
    <>
      <InstructionsBox
        label="For every chat"
        saved={settings.instructions}
        start={settings.default_instructions}
        most={4000}
        action="Save instructions"
        onSave={(instructions) => onSave({ instructions })}
      />
      <Fold name="More">
        <InstructionsBox
          label="For chat titles"
          saved={settings.title_instructions}
          start={settings.default_title_instructions}
          most={1000}
          action="Save title instructions"
          secondary
          onSave={(title_instructions) => onSave({ title_instructions })}
        />
      </Fold>
    </>
  );
}
