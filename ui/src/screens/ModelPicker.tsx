import { useEffect, useId, useRef, useState } from "react";
import type { Jobs, Provider, Thinking } from "../core/jobs";
import { Button } from "../parts/Button";
import { FieldError, TextField } from "../parts/Field";
import { SearchSelect } from "../parts/SearchSelect";
import { Select } from "../parts/Select";

export type SaveModel = (
  model: string,
  thinking: string | undefined,
) => Promise<string | undefined>;

interface ModelPickerProps {
  jobs: Jobs;
  providers: Provider[];
  providersSaved: number;
  label?: string;
  user: string;
  current: string;
  level?: string;
  hint?: string;
  action?: string;
  onSave: SaveModel;
  onDone?: () => void;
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

const levelNames: Record<string, string> = {
  none: "Off",
  minimal: "Minimal",
  low: "Low",
  medium: "Medium",
  high: "High",
  xhigh: "Extra high",
  max: "Max",
};

const levelName = (level: string) => levelNames[level] ?? level;

export function modelWords(model: string, level: string): string {
  return level === ""
    ? model
    : `${model}. Thinking: ${levelName(level).toLowerCase()}`;
}

const ownLevel = "default";

interface ThinkingSelectProps {
  thinking: Thinking;
  level: string;
  onChoose: (level: string) => void;
}

function ThinkingSelect({ thinking, level, onChoose }: ThinkingSelectProps) {
  const own =
    thinking.default === ""
      ? "Model's default"
      : `Model's default (${levelName(thinking.default).toLowerCase()})`;
  return (
    <Select
      label="Thinking"
      prompt={own}
      choices={[
        { id: ownLevel, label: own },
        ...thinking.levels.map((id) => ({ id, label: levelName(id) })),
      ]}
      value={thinking.levels.includes(level) ? level : ownLevel}
      onChange={(chosen) => onChoose(chosen === ownLevel ? "" : chosen)}
    />
  );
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
  level: savedLevel = "",
  action,
  onSave,
  onDone,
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
  const [level, setLevel] = useState(savedLevel);
  const [read, setRead] = useState<{ model: string; thinking?: Thinking }>();
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const models = useModels(jobs, provider, providersSaved);
  const name = providers.find((each) => each.id === provider)?.name ?? "";

  const id = `${provider}/${model}`;
  const thinking = read?.model === id ? read.thinking : undefined;
  const saved = current !== "" && provider === savedProvider;

  useEffect(() => {
    if (!saved) {
      return undefined;
    }
    let left = false;
    void jobs.thinking(current).then((answer) => {
      if (!left) {
        setRead({ model: current, thinking: answer });
      }
    });
    return () => {
      left = true;
    };
  }, [jobs, current, saved]);

  const save = async (chosen: string, wanted: string | undefined) => {
    if (!/^\S+$/.test(chosen)) {
      setError("Choose a model first.");
      return false;
    }
    setBusy(true);
    const refused = await onSave(`${provider}/${chosen}`, wanted);
    setBusy(false);
    setError(refused);
    return refused === undefined;
  };

  const settle = async (chosen: string) => {
    setModel(chosen);
    setError(undefined);
    const picked = `${provider}/${chosen}`;
    const answer = await jobs.thinking(picked);
    setRead({ model: picked, thinking: answer });
    const kept = answer?.levels.includes(level) ? level : "";
    setLevel(kept);
    if (
      action === undefined &&
      (await save(chosen, answer && kept)) &&
      !answer?.levels.length
    ) {
      onDone?.();
    }
  };

  const think = async (chosen: string) => {
    setLevel(chosen);
    if (action !== undefined) {
      return;
    }
    if (await save(model, chosen)) {
      onDone?.();
    } else {
      setLevel(level);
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
          No provider is turned on. Add one in Settings.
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
        void save(model, thinking && level).then((kept) => {
          if (!kept) {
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
          onLeave={() => {
            if (/^\S+$/.test(model) && id !== current && id !== read?.model) {
              void settle(model);
            }
          }}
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
          onChoose={(chosen) => void settle(chosen)}
        />
      )}
      {read?.model === id && !thinking ? (
        <p className="text-small text-ink-muted">
          JamJar could not read how this model thinks.
        </p>
      ) : null}
      {thinking && thinking.levels.length > 0 ? (
        <ThinkingSelect
          thinking={thinking}
          level={level}
          onChoose={(chosen) => void think(chosen)}
        />
      ) : null}
      {action === undefined ? null : (
        <Button type="submit" busy={busy}>
          {action}
        </Button>
      )}
    </form>
  );
}
