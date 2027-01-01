import {
  FileCsvIcon,
  FileIcon,
  FileImageIcon,
  FilePdfIcon,
  type Icon,
} from "@phosphor-icons/react";

const drawings: [RegExp, Icon][] = [
  [/\.pdf$/i, FilePdfIcon],
  [/\.csv$/i, FileCsvIcon],
  [/\.(avif|gif|heic|jpe?g|png|svg|webp)$/i, FileImageIcon],
];

interface FileNameProps {
  name: string;
  note: string;
}

export function FileName({ name, note }: FileNameProps) {
  const Drawing =
    drawings.find(([ending]) => ending.test(name))?.[1] ?? FileIcon;
  return (
    <>
      <Drawing weight="bold" className="size-5 flex-none" aria-hidden="true" />
      <span className="min-w-0 text-small wrap-anywhere">
        <span className="font-semibold">{name}</span>{" "}
        <span className="text-ink-muted">{note}</span>
      </span>
    </>
  );
}
