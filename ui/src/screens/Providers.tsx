import { useEffect, useRef, useState } from "react";
import type { Jobs, Provider } from "../core/jobs";
import { Button } from "../parts/Button";
import { Dialog } from "../parts/Dialog";
import { FieldError, PasswordField, TextField } from "../parts/Field";
import { Select } from "../parts/Select";
import { problemWords } from "./StartScreen";

interface ProviderFormProps {
  jobs: Jobs;
  providers: Provider[];
  kind: "primary" | "secondary";
  onSaved?: () => void;
}

export function ProviderForm({
  jobs,
  providers,
  kind,
  onSaved,
}: ProviderFormProps) {
  const [id, setID] = useState<string | null>(null);
  const [value, setValue] = useState("");
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const provider = providers.find((each) => each.id === id);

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
      <Select
        label="Provider to turn on"
        prompt="Choose a provider"
        choices={providers.map((each) => ({ id: each.id, label: each.name }))}
        value={id}
        onChange={(chosen) => {
          setID(chosen);
          setValue("");
          setError(undefined);
        }}
      />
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
      {provider ? (
        <Button type="submit" kind={kind} busy={busy}>
          {provider.needs === "key" ? "Save this key" : "Save this address"}
        </Button>
      ) : null}
    </form>
  );
}

interface ProviderListProps {
  jobs: Jobs;
  providers: Provider[];
  onRemoved: () => void;
}

export function ProviderList({
  jobs,
  providers,
  onRemoved,
}: ProviderListProps) {
  const [removing, setRemoving] = useState<Provider>();
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<string>();
  const [removals, setRemovals] = useState(0);
  const list = useRef<HTMLElement>(null);
  const saved = providers.filter((each) => each.state !== "off");

  useEffect(() => {
    if (removals > 0) list.current?.focus();
  }, [removals]);

  const remove = async (provider: Provider) => {
    setBusy(true);
    const outcome = await jobs.removeProvider(provider.id);
    setBusy(false);
    setRemoving(undefined);
    setProblem(outcome.ok ? undefined : problemWords(outcome.problem));
    if (outcome.ok) {
      onRemoved();
      setRemovals((count) => count + 1);
    }
  };

  return (
    <section
      ref={list}
      tabIndex={-1}
      aria-label="Providers turned on"
      className="flex max-w-field flex-col gap-3"
    >
      {saved.length === 0 ? (
        <p className="text-ui text-ink-muted">
          No provider is turned on yet. Chats need at least one.
        </p>
      ) : (
        <ul className="flex flex-col gap-3">
          {saved.map((provider) => (
            <li
              key={provider.id}
              className="flex items-center justify-between gap-3"
            >
              <span className="flex min-w-0 flex-col">
                <span className="text-ui font-semibold">{provider.name}</span>
                {provider.state === "unreadable" ? (
                  <FieldError>
                    JamJar can’t read what was saved. Save its {provider.needs}{" "}
                    again.
                  </FieldError>
                ) : (
                  <span className="text-small wrap-anywhere text-ink-muted">
                    {provider.address ?? "Key saved"}
                  </span>
                )}
              </span>
              <Button
                type="button"
                kind="quiet"
                onPress={() => setRemoving(provider)}
              >
                Remove<span className="sr-only"> {provider.name}</span>
              </Button>
            </li>
          ))}
        </ul>
      )}
      {problem ? <FieldError>{problem}</FieldError> : null}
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
    </section>
  );
}
