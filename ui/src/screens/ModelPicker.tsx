import { useEffect, useId, useRef, useState } from "react";
import type { Jobs, Provider } from "../core/jobs";
import { Button } from "../parts/Button";
import { FieldError, TextField } from "../parts/Field";
import { SearchSelect } from "../parts/SearchSelect";
import { Select } from "../parts/Select";

interface ModelPickerProps {
  jobs: Jobs;
  providers: Provider[];
  providersSaved: number;
  label?: string;
  user: string;
  current: string;
  hint?: string;
  action?: string;
  onSave: (model: string) => Promise<string | undefined>;
}

type Listed<Row> = "reading" | "failed" | Row[];

function useModels(
  jobs: Jobs,
  provider: string | null,
  saved: number,
): Listed<string> {
  const [read, setRead] = useState<{
    provider: string;
    saved: number;
    models: Listed<string>;
  }>();
  useEffect(() => {
    if (provider === null) {
      return undefined;
    }
    let left = false;
    void jobs.models(provider).then((models) => {
      if (!left) {
        setRead({ provider, saved, models: models ?? "failed" });
      }
    });
    return () => {
      left = true;
    };
  }, [jobs, provider, saved]);
  return read?.provider === provider && read.saved === saved
    ? read.models
    : "reading";
}

export function ModelPicker({
  label,
  hint,
  providers,
  ...picking
}: ModelPickerProps) {
  const id = useId();
  const on = providers.filter((each) => each.state === "on");

  const picker = (
    <Picker
      key={on.map((each) => each.id).join(" ")}
      {...picking}
      plain={label === undefined}
      providers={on}
    />
  );

  return label === undefined ? (
    picker
  ) : (
    <fieldset
      aria-describedby={`${id}-hint`}
      className="flex max-w-field min-w-0 flex-col gap-4"
    >
      <legend className="mb-2 text-ui font-semibold text-ink">{label}</legend>
      <p id={`${id}-hint`} className="text-small text-ink-muted">
        {hint}
      </p>
      {picker}
    </fieldset>
  );
}

type PickerProps = Omit<ModelPickerProps, "label" | "hint"> & {
  plain: boolean;
};

function Picker({
  plain,
  jobs,
  providers,
  providersSaved,
  user,
  current,
  action,
  onSave,
}: PickerProps) {
  const [savedProvider] = current.split("/", 1);
  const savedModel = current.slice(current.indexOf("/") + 1);
  const [provider, setProvider] = useState(
    () =>
      (
        providers.find((each) => each.id === savedProvider) ??
        (providers.length === 1 ? providers[0] : undefined)
      )?.id ?? null,
  );
  const [model, setModel] = useState(
    provider === savedProvider ? savedModel : "",
  );
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const models = useModels(jobs, provider, providersSaved);
  const name = providers.find((each) => each.id === provider)?.name ?? "";

  const save = async (chosen: string) => {
    if (!/^\S+$/.test(chosen)) {
      setError("Choose a model first.");
      return false;
    }
    setBusy(true);
    const refused = await onSave(`${provider}/${chosen}`);
    setBusy(false);
    setError(refused);
    return refused === undefined;
  };

  const choose = (chosen: string) => {
    setModel(chosen);
    setError(undefined);
    if (action === undefined) {
      void save(chosen);
    }
  };

  const lost =
    current !== "" && !providers.some((each) => each.id === savedProvider);
  const warning = lost ? (
    <FieldError>
      {current} can’t be used, because its provider is not turned on.
    </FieldError>
  ) : null;

  if (providers.length === 0) {
    return (
      <>
        {warning}
        <p className="text-ui">
          No provider is turned on. Add one{" "}
          {plain ? "in Settings" : "under Model providers"}.
        </p>
      </>
    );
  }

  const field = { label: "Model", value: model, error, inputRef: input };
  const unsaved = provider !== savedProvider && current !== "" && !lost;
  const still = unsaved ? ` Until you choose one, ${user} ${current}.` : "";

  return (
    <form
      noValidate
      className="flex flex-col items-start gap-4"
      onSubmit={(event) => {
        event.preventDefault();
        void save(model).then((saved) => {
          if (!saved) {
            input.current?.focus();
          }
        });
      }}
    >
      {warning}
      <Select
        label="Provider"
        prompt="Choose a provider"
        choices={providers.map((each) => ({ id: each.id, label: each.name }))}
        value={provider}
        onChange={(chosen) => {
          setProvider(chosen);
          setModel(chosen === savedProvider ? savedModel : "");
          setError(undefined);
        }}
      />
      {provider === null ? null : models === "failed" || models.length === 0 ? (
        <TextField
          {...field}
          hint={
            (models === "failed"
              ? `${name} did not give its list of models. Type the model's name.`
              : `${name} has no list of models to read. Type the model's name.`) +
            still
          }
          onChange={setModel}
          onLeave={
            action === undefined
              ? () => {
                  if (model !== "" && `${provider}/${model}` !== current) {
                    void save(model);
                  }
                }
              : undefined
          }
        />
      ) : (
        <SearchSelect
          key={`${provider} ${typeof models}`}
          {...field}
          names={models === "reading" ? [] : models}
          unavailable={models === "reading"}
          hint={
            (models === "reading"
              ? `Reading the models from ${name}…`
              : plain
                ? ""
                : "Type to search, or open the list.") + still
          }
          empty="No model matches."
          onChoose={choose}
        />
      )}
      {action === undefined ? null : (
        <Button type="submit" busy={busy}>
          {action}
        </Button>
      )}
    </form>
  );
}
