import type { Icon } from "@phosphor-icons/react";
import type { ReactNode } from "react";
import { Button, Dialog, DialogTrigger, Popover } from "react-aria-components";

const bubble =
  "inline-flex h-control min-w-control max-w-full cursor-pointer items-center justify-center gap-2 rounded-pill border-2 border-transparent text-small font-semibold text-ink hover:bg-surface-hover aria-expanded:border-ink wide:h-control-sm wide:min-w-control-sm";

const widths = {
  menu: "p-2 max-wide:w-panel",
  form: "w-panel p-4",
};

interface PanelBodyProps {
  name: string;
  width: keyof typeof widths;
  children: (close: () => void) => ReactNode;
}

export function PanelBody({ name, width, children }: PanelBodyProps) {
  return (
    <Popover
      placement="bottom end"
      className={`overflow-y-auto rounded-md border-2 border-outline bg-page font-sans text-ink shadow-float ${widths[width]}`}
    >
      <Dialog
        aria-label={name}
        className="flex flex-col gap-1 rounded-sm outline-none"
      >
        {({ close }) => children(close)}
      </Dialog>
    </Popover>
  );
}

interface PanelProps extends PanelBodyProps {
  hover?: string;
  face: ReactNode;
  onBar?: boolean;
  stretched?: boolean;
}

export function Panel({
  name,
  hover = name,
  face,
  onBar = false,
  stretched = false,
  width,
  children,
}: PanelProps) {
  return (
    <DialogTrigger>
      <Button
        aria-label={hover}
        className={`${bubble} ${onBar ? "bg-page" : "bg-surface"} ${stretched ? "max-wide:w-full" : ""}`}
        render={(props) => <button {...props} title={hover} />}
      >
        {face}
      </Button>
      <PanelBody name={name} width={width}>
        {children}
      </PanelBody>
    </DialogTrigger>
  );
}

interface PanelRowProps {
  icon: Icon;
  danger?: boolean;
  children: ReactNode;
  onPress: () => void;
}

export function PanelRow({
  icon: Drawing,
  danger = false,
  children,
  onPress,
}: PanelRowProps) {
  return (
    <button
      type="button"
      className={`flex min-h-control w-full cursor-pointer items-center gap-3 rounded-sm px-3 text-left text-ui font-semibold hover:bg-surface-hover ${danger ? "text-danger" : ""}`}
      onClick={onPress}
    >
      <Drawing weight="bold" className="size-5 flex-none" aria-hidden="true" />
      {children}
    </button>
  );
}
