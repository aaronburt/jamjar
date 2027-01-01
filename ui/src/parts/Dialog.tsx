import type { ReactNode } from "react";
import {
  Dialog as AriaDialog,
  Heading,
  Modal,
  ModalOverlay,
} from "react-aria-components";
import { Button } from "./Button";

interface DialogProps {
  title: string;
  children: ReactNode;
  keep: string;
  remove: string;
  busy: boolean;
  onKeep: () => void;
  onRemove: () => void;
}

export function Dialog({
  title,
  children,
  keep,
  remove,
  busy,
  onKeep,
  onRemove,
}: DialogProps) {
  return (
    <ModalOverlay
      isOpen
      onOpenChange={onKeep}
      className="fixed inset-0 flex items-center justify-center overflow-y-auto bg-scrim p-5"
    >
      <Modal className="w-full max-w-field rounded-lg bg-page p-6 font-sans text-ink shadow-float">
        <AriaDialog
          role="alertdialog"
          className="flex flex-col gap-4 outline-none"
        >
          <Heading slot="title" className="font-display text-title-sm">
            {title}
          </Heading>
          <p className="text-body">{children}</p>
          <div className="flex flex-wrap gap-3">
            <Button type="button" kind="secondary" onPress={onKeep}>
              {keep}
            </Button>
            <Button type="button" kind="danger" busy={busy} onPress={onRemove}>
              {remove}
            </Button>
          </div>
        </AriaDialog>
      </Modal>
    </ModalOverlay>
  );
}
