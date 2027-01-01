import { useCallback, useEffect, useId, useRef, useState } from "react";
import type { Jobs, Provider } from "../core/jobs";
import { Button } from "../parts/Button";
import { FieldError, TextField } from "../parts/Field";
import { SearchSelect } from "../parts/SearchSelect";
import { Select } from "../parts/Select";

interface ModelPickerProps {
  jobs: Jobs;
  current: string;
  hint: string;
  action?: string;
  onSave: (model: string) => Promise<string | undefined>;
}

type Listed<Row> = "reading" | "failed" | Row[];

function useProviders(jobs: Jobs) {
  const [providers, setProviders] = useState<Listed<Provider>>("reading");
  const read = useCallback(() => {
    void jobs.providers().then((found) => setProviders(found ?? "failed"));
  }, [jobs]);
  useEffect(read, [read]);
  return {
    providers,
    tryAgain: () => {
      setProviders("reading");
      read();
    },
  };
}

function useModels(jobs: Jobs, provider: string | null): Listed<string> {
  const [read, setRead] = useState<{
    provider: string;
    models: Listed<string>;
  }>();
  useEffect(() => {
    if (provider === null) {
      return undefined;
    }
    let left = false;
    void jobs.models(provider).then((models) => {
      if (!left) {
        setRead({ provider, models: models ?? "failed" });
      }
    });
    return () => {
      left = true;
    };
  }, [jobs, provider]);
  return read?.provider === provider ? read.models : "reading";
}

export function ModelPicker({
  jobs,
  current,
  hint,
  action,
  onSave,
}: ModelPickerProps) {
  const id = useId();
  const { providers, tryAgain } = useProviders(jobs);

  return (
    <fieldset
      aria-describedby={`${id}-hint`}
      className="flex max-w-field min-w-0 flex-col gap-4"
    >
      <legend className="mb-2 text-ui font-semibold text-ink">
        Default model
      </legend>
      <p id={`${id}-hint`} className="text-small text-ink-muted">
        {hint}
      </p>
      {providers === "reading" ? (
        <p className="text-ui text-ink-muted">Reading your providers…</p>
      ) : null}
      {providers === "failed" ? (
        <div className="flex flex-col items-start gap-2">
          <FieldError>JamJar could not read your providers.</FieldError>
          <Button type="button" kind="secondary" onPress={tryAgain}>
            Try again
          </Button>
        </div>
      ) : null}
      {typeof providers === "string" ? null : (
        <Picker
          jobs={jobs}
          providers={providers}
          current={current}
          action={action}
          onSave={onSave}
        />
      )}
    </fieldset>
  );
}

interface PickerProps extends Omit<ModelPickerProps, "hint"> {
  providers: Provider[];
}

function Picker({ jobs, providers, current, action, onSave }: PickerProps) {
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
  const models = useModels(jobs, provider);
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

  if (providers.length === 0) {
    return (
      <p className="text-ui">
        No provider is turned on. Add a key to the settings file, then restart
        JamJar.
      </p>
    );
  }

  const field = { label: "Model", value: model, error, inputRef: input };
  const unsaved = provider !== savedProvider && current !== "";
  const still = unsaved ? ` Until you do, jobs use ${current}.` : "";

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
