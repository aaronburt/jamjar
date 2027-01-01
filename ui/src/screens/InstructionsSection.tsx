import { ChartBarIcon, TextAlignLeftIcon } from "@phosphor-icons/react";
import type { Settings, SettingsChange } from "../core/jobs";
import { Fold } from "../parts/Fold";
import { InstructionsBox } from "../parts/InstructionsBox";
import { ListRow } from "../parts/ListRow";
import { Rows } from "../parts/Rows";
import { Segmented } from "../parts/Segmented";

interface InstructionsSectionProps {
  settings: Settings;
  onSave: (change: SettingsChange) => void;
  onSaveInPlace: (change: SettingsChange) => Promise<string | undefined>;
}

export function InstructionsSection({
  settings,
  onSave,
  onSaveInPlace,
}: InstructionsSectionProps) {
  return (
    <>
      <Rows label="Replies">
        <ListRow title="Replies" under>
          <Segmented
            label="Replies"
            options={[
              { value: "visual", label: "Visual", icon: ChartBarIcon },
              { value: "text", label: "Text", icon: TextAlignLeftIcon },
            ]}
            value={settings.reply_style}
            onChange={(reply_style) => onSave({ reply_style })}
          />
        </ListRow>
      </Rows>
      <InstructionsBox
        label="For every chat"
        saved={settings.instructions}
        start={settings.default_instructions}
        most={4000}
        action="Save instructions"
        onSave={(instructions) => onSaveInPlace({ instructions })}
      />
      <Fold name="More">
        <InstructionsBox
          label="For chat titles"
          saved={settings.title_instructions}
          start={settings.default_title_instructions}
          most={1000}
          action="Save title instructions"
          secondary
          onSave={(title_instructions) => onSaveInPlace({ title_instructions })}
        />
      </Fold>
    </>
  );
}
