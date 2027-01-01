import type { Icon } from "@phosphor-icons/react";
import type { ReactNode } from "react";
import { Button, Dialog, DialogTrigger, Popover } from "react-aria-components";

export const bubble =
  "inline-flex h-control min-w-control flex-none items-center justify-center gap-2 rounded-pill border-2 border-transparent text-small font-semibold text-ink wide:h-control-sm wide:min-w-control-sm";

interface PanelProps {
  name: string;
  icon: Icon;
  children: (close: () => void) => ReactNode;
}

export function Panel({ name, icon: Drawing, children }: PanelProps) {
  return (
    <DialogTrigger>
      <Button
        aria-label={name}
        className={`${bubble} cursor-pointer bg-surface hover:bg-surface-hover aria-expanded:border-ink`}
        render={(props) => <button {...props} title={name} />}
      >
        <Drawing weight="bold" className="size-5" aria-hidden="true" />
      </Button>
      <Popover
        placement="bottom end"
        className="max-w-field rounded-md border-2 border-outline bg-page p-2 font-sans text-ink shadow-float"
      >
        <Dialog
          aria-label={name}
          className="flex flex-col gap-1 rounded-sm outline-none"
        >
          {({ close }) => children(close)}
        </Dialog>
      </Popover>
    </DialogTrigger>
  );
}

interface PanelRowProps {
  icon: Icon;
  children: ReactNode;
  onPress: () => void;
}

export function PanelRow({ icon: Drawing, children, onPress }: PanelRowProps) {
  return (
    <button
      type="button"
      className="flex min-h-control w-full cursor-pointer items-center gap-3 rounded-sm px-3 text-left text-ui font-semibold hover:bg-surface-hover"
      onClick={onPress}
    >
      <Drawing weight="bold" className="size-5 flex-none" aria-hidden="true" />
      {children}
    </button>
  );
}
