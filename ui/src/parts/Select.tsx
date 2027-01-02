import { CaretDownIcon } from "@phosphor-icons/react";
import {
  Button,
  Label,
  Select as AriaSelect,
  SelectValue,
} from "react-aria-components";
import { Choices, type Choice } from "./Choices";

interface SelectProps {
  label: string;
  prompt: string;
  choices: Choice[];
  value: string | null;
  onChange: (value: string) => void;
}

export function Select({
  label,
  prompt,
  choices,
  value,
  onChange,
}: SelectProps) {
  return (
    <AriaSelect
      placeholder={prompt}
      value={value}
      className="flex w-full max-w-field flex-col gap-2"
      onChange={(chosen) => {
        if (chosen !== null) {
          onChange(String(chosen));
        }
      }}
    >
      <Label className="block text-ui font-semibold text-ink">{label}</Label>
      <Button className="flex h-control w-full cursor-pointer items-center justify-between gap-3 rounded-pill border-2 border-ink bg-page px-4 text-body text-ink -outline-offset-2 hover:bg-surface-hover wide:px-5">
        <SelectValue className="min-w-0 truncate data-placeholder:text-ink-muted" />
        <CaretDownIcon
          weight="bold"
          className="size-5 flex-none"
          aria-hidden="true"
        />
      </Button>
      <Choices choices={choices} />
    </AriaSelect>
  );
}
