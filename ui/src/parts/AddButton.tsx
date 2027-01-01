import { PlusIcon } from "@phosphor-icons/react";

interface AddButtonProps {
  name: string;
  onPress: () => void;
}

export function AddButton({ name, onPress }: AddButtonProps) {
  return (
    <button
      type="button"
      aria-label={name}
      title={name}
      className="inline-flex h-control flex-none cursor-pointer items-center gap-2 rounded-pill bg-surface px-4 text-small font-semibold hover:bg-surface-hover wide:h-control-sm"
      onClick={onPress}
    >
      <PlusIcon weight="bold" className="size-4" aria-hidden="true" />
      Add
    </button>
  );
}
