import { UploadSimpleIcon } from "@phosphor-icons/react";
import { useId, useRef, useState } from "react";
import { pictureKinds, smallPicture } from "../core/picture";
import { BackButton, FieldRow } from "./Field";
import { IconButton } from "./IconButton";
import { Logo } from "./Logo";

interface LogoFieldProps {
  own: string;
  onSave: (picture: string) => Promise<string | undefined>;
  onRemove: () => Promise<string | undefined>;
}

export function LogoField({ own, onSave, onRemove }: LogoFieldProps) {
  const id = useId();
  const picker = useRef<HTMLInputElement>(null);
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);

  const keep = async (file: File) => {
    setBusy(true);
    const picture = await smallPicture(file);
    setError(
      picture
        ? await onSave(picture)
        : "That file could not be read as a picture. Choose a PNG, JPEG or WebP.",
    );
    setBusy(false);
  };

  return (
    <FieldRow id={id} label="Logo" error={error}>
      {own ? (
        <BackButton
          to="the jar"
          onPress={() => {
            void onRemove().then(setError);
            document.getElementById(id)?.focus();
          }}
        />
      ) : null}
      <Logo size="bar" own={own} />
      <input
        ref={picker}
        type="file"
        accept={pictureKinds.join(",")}
        hidden
        onChange={(event) => {
          const file = event.target.files?.[0];
          if (file) {
            void keep(file);
          }
          event.target.value = "";
        }}
      />
      <IconButton
        id={id}
        type="button"
        quiet
        name="Choose a logo"
        icon={UploadSimpleIcon}
        busy={busy}
        describedBy={error ? `${id}-error` : undefined}
        onPress={() => picker.current?.click()}
      />
    </FieldRow>
  );
}
