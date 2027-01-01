import { CaretDownIcon } from "@phosphor-icons/react";
import { useState, type Ref } from "react";
import {
  Button,
  ComboBox,
  Input,
  Label,
  Text,
  useFilter,
} from "react-aria-components";
import { Choices } from "./Choices";
import { FieldError, inputLook } from "./Field";

interface SearchSelectProps {
  label: string;
  hint: string;
  empty: string;
  error?: string;
  names: string[];
  value: string;
  unavailable?: boolean;
  listedOnly?: boolean;
  inputRef?: Ref<HTMLInputElement>;
  onChoose: (name: string) => void;
}

export function SearchSelect({
  label,
  hint,
  empty,
  error,
  names,
  value,
  unavailable = false,
  listedOnly = false,
  inputRef,
  onChoose,
}: SearchSelectProps) {
  const [text, setText] = useState(value);
  const { contains } = useFilter({ sensitivity: "base" });
  const known =
    value === "" || names.includes(value) ? names : [value, ...names];
  const typed = text.trim();
  const isNew = !listedOnly && /^\S+$/.test(typed) && !known.includes(typed);
  const choices = known.map((name) => ({ id: name, label: name }));

  return (
    <ComboBox
      defaultItems={
        isNew
          ? [...choices, { id: typed, label: typed, shown: `Use “${typed}”` }]
          : choices
      }
      defaultInputValue={value}
      value={value === "" ? null : value}
      isDisabled={unavailable}
      isInvalid={error !== undefined}
      allowsEmptyCollection
      className="flex w-full max-w-field flex-col gap-2"
      onInputChange={setText}
      onChange={(chosen) => {
        if (chosen !== null && chosen !== value) {
          onChoose(String(chosen));
        }
      }}
    >
      <Label className="block text-ui font-semibold text-ink">{label}</Label>
      {hint === "" ? null : (
        <Text slot="description" className="text-small text-ink-muted">
          {hint}
        </Text>
      )}
      <div className="relative">
        <Input
          onKeyDownCapture={(event) => {
            if (
              event.key !== "Enter" ||
              event.currentTarget.hasAttribute("aria-activedescendant") ||
              typed === "" ||
              typed === value
            ) {
              return;
            }
            event.preventDefault();
            event.stopPropagation();
            const matches = known.filter((name) => contains(name, typed));
            if (known.includes(typed)) {
              onChoose(typed);
            } else if (matches.length === 1 && matches[0] !== undefined) {
              onChoose(matches[0]);
            } else if (matches.length === 0 && isNew) {
              onChoose(typed);
            }
          }}
          ref={inputRef}
          autoCapitalize="none"
          spellCheck={false}
          className={`${inputLook} pr-control pl-5`}
        />
        <Button className="absolute inset-y-0 right-0 flex w-control cursor-pointer items-center justify-end rounded-pill pr-5 text-ink disabled:cursor-not-allowed disabled:opacity-50">
          <CaretDownIcon
            weight="bold"
            className="size-5 flex-none"
            aria-hidden="true"
          />
        </Button>
      </div>
      {error === undefined ? null : (
        <Text slot="errorMessage">
          <FieldError>{error}</FieldError>
        </Text>
      )}
      <Choices empty={empty} />
    </ComboBox>
  );
}
