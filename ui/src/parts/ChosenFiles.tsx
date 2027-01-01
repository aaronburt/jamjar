import { WarningCircleIcon, XIcon } from "@phosphor-icons/react";
import type { ChosenFile } from "../core/added-files";
import { sizeWords } from "../core/words";
import { FileName } from "./FileName";

interface ChosenFilesProps {
  files: ChosenFile[];
  onRemove: (file: ChosenFile) => void;
}

function Shown({ file }: { file: ChosenFile }) {
  switch (file.state) {
    case "held":
      return <FileName name={file.name} note={sizeWords(file.size)} />;
    case "refused":
      return (
        <span
          role="alert"
          className="flex min-w-0 items-center gap-2 text-small text-ink"
        >
          <WarningCircleIcon
            weight="bold"
            className="size-5 flex-none text-danger"
            aria-hidden="true"
          />
          <span className="min-w-0 wrap-anywhere">
            <span className="font-semibold">{file.name}</span> {file.why}
          </span>
        </span>
      );
    case "adding": {
      const percent = Math.floor(file.sent * 100);
      return (
        <span className="flex min-w-0 flex-1 flex-col gap-1">
          <span className="flex min-w-0 items-center gap-2">
            <FileName name={file.name} note={`Adding, ${percent}%`} />
          </span>
          <span
            // oxlint-disable-next-line jsx-a11y/prefer-tag-over-role
            role="progressbar"
            aria-label={`Adding ${file.name}`}
            aria-valuenow={percent}
            aria-valuemin={0}
            aria-valuemax={100}
            className="relative block h-1 overflow-hidden rounded-pill bg-outline"
          >
            <svg
              viewBox="0 0 100 1"
              preserveAspectRatio="none"
              className="absolute inset-0 size-full"
              aria-hidden="true"
            >
              <rect width={percent} height="1" className="fill-ink" />
            </svg>
          </span>
        </span>
      );
    }
  }
}

export function ChosenFiles({ files, onRemove }: ChosenFilesProps) {
  return (
    <ul aria-label="Files to send" className="flex flex-wrap gap-2">
      {files.map((file) => (
        <li
          key={file.key}
          className={`flex max-w-full min-w-0 items-center gap-2 rounded-md border-2 pl-3 max-wide:w-full ${file.state === "refused" ? "border-danger bg-danger-tint" : "border-transparent bg-surface"}`}
        >
          <span className="flex min-w-0 flex-1 items-center gap-2 py-1">
            <Shown file={file} />
          </span>
          <button
            type="button"
            aria-label={`Remove ${file.name}`}
            title={`Remove ${file.name}`}
            className="flex size-control flex-none cursor-pointer items-center justify-center rounded-pill text-ink -outline-offset-4 hover:bg-surface-hover"
            onClick={() => onRemove(file)}
          >
            <XIcon weight="bold" className="size-4" aria-hidden="true" />
          </button>
        </li>
      ))}
    </ul>
  );
}
