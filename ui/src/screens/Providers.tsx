import { PencilSimpleIcon, TrashIcon } from "@phosphor-icons/react";
import { useEffect, useRef, useState } from "react";
import type { Jobs, Provider } from "../core/jobs";
import { AddButton } from "../parts/AddButton";
import { Button } from "../parts/Button";
import { Dialog } from "../parts/Dialog";
import { FieldError, PasswordField, TextField } from "../parts/Field";
import { IconButton } from "../parts/IconButton";
import { ListRow } from "../parts/ListRow";
import { Rows } from "../parts/Rows";
import { Section } from "../parts/Section";
import { Select } from "../parts/Select";
import { useFocusAfter } from "../parts/useFocusAfter";
import { Well } from "../parts/Well";
import { problemWords } from "./StartScreen";

interface ProviderFormProps {
  jobs: Jobs;
  providers: Provider[];
  changing?: Provider;
  onSaved?: () => void;
  onCancel?: () => void;
}

export function ProviderForm({
  jobs,
  providers,
  changing,
  onSaved,
  onCancel,
}: ProviderFormProps) {
  const [id, setID] = useState<string | null>(changing?.id ?? null);
  const [value, setValue] = useState("");
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const provider = providers.find((each) => each.id === id);

  useEffect(() => {
    if (changing) {
      input.current?.focus();
    }
  }, [changing]);

  const save = async ({ id: chosen, needs }: Provider) => {
    const typed = value.trim();
    if (typed === "") {
      setError(
        needs === "key" ? "Paste the key first." : "Type the address first.",
      );
      input.current?.focus();
      return;
    }
    setBusy(true);
    const outcome = await jobs.saveProvider(chosen, typed);
    setBusy(false);
    if (outcome.ok) {
      setID(null);
      setValue("");
      onSaved?.();
      return;
    }
    const unusable =
      needs === "key"
        ? "A key has no spaces or line breaks in it. Copy it again."
        : "Type an address that starts with http:// or https://, with no user or password in it.";
    setError(
      outcome.problem === "invalid_request"
        ? unusable
        : problemWords(outcome.problem),
    );
    input.current?.focus();
  };

  const field = {
    value,
    error,
    inputRef: input,
    onChange: (typed: string) => {
      setValue(typed);
      setError(undefined);
    },
  };
  return (
    <form
      noValidate
      className="flex flex-col items-start gap-4"
      onSubmit={(event) => {
        event.preventDefault();
        if (provider && !busy) {
          void save(provider);
        }
      }}
    >
      {changing ? null : (
        <Select
          label="Provider"
          prompt="Choose a provider"
          choices={providers.map((each) => ({ id: each.id, label: each.name }))}
          value={id}
          onChange={(chosen) => {
            setID(chosen);
            setValue("");
            setError(undefined);
          }}
        />
      )}
      {provider?.needs === "key" ? (
        <PasswordField
          {...field}
          label={`${provider.name} key`}
          purpose="off"
          hint={
            provider.state === "on"
              ? "This replaces the saved key."
              : "JamJar encrypts it and never shows it again."
          }
        />
      ) : null}
      {provider?.needs === "address" ? (
        <TextField
          {...field}
          label={`${provider.name} address`}
          hint="If it runs on the same machine as JamJar, use http://host.docker.internal with its port."
        />
      ) : null}
      <div className="flex flex-wrap gap-3">
        {provider ? (
          <Button type="submit" busy={busy}>
            Save
          </Button>
        ) : null}
        {onCancel ? (
          <Button
            type="button"
            kind="quiet"
            unavailable={busy}
            onPress={onCancel}
          >
            Cancel
          </Button>
        ) : null}
      </div>
    </form>
  );
}

interface ProvidersProps {
  jobs: Jobs;
  providers: Provider[];
  onDone: (words: string) => void;
}

export function Providers({ jobs, providers, onDone }: ProvidersProps) {
  const [open, setOpen] = useState<"adding" | Provider>();
  const [removing, setRemoving] = useState<Provider>();
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();
  const { target: list, focus } = useFocusAfter<HTMLUListElement>();
  const saved = providers.filter((each) => each.state !== "off");
  const changing = open === "adding" ? undefined : open;

  const remove = async (provider: Provider) => {
    setBusy(true);
    const outcome = await jobs.removeProvider(provider.id);
    setBusy(false);
    setRemoving(undefined);
    setProblem(outcome.ok ? undefined : problemWords(outcome.problem));
    if (outcome.ok) {
      onDone("Removed.");
      setOpen(undefined);
      focus();
    }
  };

  const close = () => {
    setOpen(undefined);
    focus();
  };

  return (
    <Section
      title="Providers"
      action={
        open ? null : (
          <AddButton name="Add a provider" onPress={() => setOpen("adding")} />
        )
      }
    >
      {open ? (
        <Well>
          <ProviderForm
            key={changing?.id}
            jobs={jobs}
            providers={
              changing
                ? [changing]
                : providers.filter(({ state }) => state === "off")
            }
            changing={changing}
            onSaved={() => {
              onDone("Saved.");
              close();
            }}
            onCancel={close}
          />
        </Well>
      ) : null}
      {problem ? <FieldError>{problem}</FieldError> : null}
      {saved.length === 0 && !open ? (
        <p className="text-ui text-ink-muted">
          No provider is turned on yet. Chats need at least one.
        </p>
      ) : null}
      <Rows label="Providers" listRef={list}>
        {saved.map((provider) => (
          <ListRow
            key={provider.id}
            title={provider.name}
            sub={
              provider.state === "unreadable" ? (
                <FieldError>
                  JamJar can’t read what was saved. Save its {provider.needs}{" "}
                  again.
                </FieldError>
              ) : (
                (provider.address ?? "Key saved")
              )
            }
          >
            <IconButton
              type="button"
              quiet
              name={`Change the ${provider.name} ${provider.needs}`}
              icon={PencilSimpleIcon}
              onPress={() => setOpen(provider)}
            />
            <IconButton
              type="button"
              quiet
              name={`Remove ${provider.name}`}
              icon={TrashIcon}
              onPress={() => setRemoving(provider)}
            />
          </ListRow>
        ))}
      </Rows>
      {removing ? (
        <Dialog
          title={`Remove ${removing.name}?`}
          keep="Keep it"
          remove={`Remove ${removing.name}`}
          busy={busy}
          onKeep={() => setRemoving(undefined)}
          onRemove={() => void remove(removing)}
        >
          {removing.needs === "key"
            ? "JamJar can’t show you its key again. "
            : ""}
          Chats that use its models will fail until you turn it on again.
        </Dialog>
      ) : null}
    </Section>
  );
}
