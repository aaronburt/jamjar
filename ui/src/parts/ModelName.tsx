import { bubble } from "./Panel";

interface ModelNameProps {
  model: string;
  onBar?: boolean;
}

export function ModelName({ model, onBar = false }: ModelNameProps) {
  return (
    <span
      title={`Model: ${model}`}
      className={`${bubble} min-w-0 shrink px-4 ${onBar ? "bg-page" : "max-w-field bg-surface"}`}
    >
      <span className="sr-only">Model: </span>
      <span className="truncate">{model.slice(model.indexOf("/") + 1)}</span>
    </span>
  );
}
