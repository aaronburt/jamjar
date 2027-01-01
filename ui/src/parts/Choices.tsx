import { CheckIcon } from "@phosphor-icons/react";
import type { ReactNode } from "react";
import { ListBox, ListBoxItem, Popover } from "react-aria-components";

export interface Choice {
  id: string;
  label: string;
  shown?: string;
}

interface ChoicesProps {
  choices?: Choice[];
  empty?: ReactNode;
}

export function Choices({ choices, empty }: ChoicesProps) {
  return (
    <Popover className="w-(--trigger-width) overflow-auto rounded-md border-2 border-outline bg-page p-2 text-ink shadow-float">
      <ListBox
        {...(choices ? { items: choices } : {})}
        className="flex flex-col outline-none"
        renderEmptyState={() => (
          <p className="px-4 py-3 text-ui text-ink-muted">{empty}</p>
        )}
      >
        {({ label, shown = label }: Choice) => (
          <ListBoxItem
            textValue={label}
            className="flex min-h-control cursor-pointer items-center justify-between gap-3 rounded-sm px-4 py-2 text-ui outline-none data-focused:bg-surface-hover data-selected:font-bold"
          >
            {({ isSelected }) => (
              <>
                <span className="min-w-0 wrap-anywhere">{shown}</span>
                {isSelected ? (
                  <CheckIcon
                    weight="bold"
                    className="size-5 flex-none"
                    aria-hidden="true"
                  />
                ) : null}
              </>
            )}
          </ListBoxItem>
        )}
      </ListBox>
    </Popover>
  );
}
