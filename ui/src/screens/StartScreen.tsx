import { useRef, useState, type Ref } from "react";
import type { JobProblem, Jobs, JobsState } from "../core/jobs";
import { Banner } from "../parts/Banner";
import { Button } from "../parts/Button";
import { TextField } from "../parts/Field";
import { MessageBox } from "../parts/MessageBox";
import { Page } from "./Shell";

export function problemWords(problem: JobProblem): string {
  switch (problem) {
    case "no_default_model":
      return "No default model is set. Choose one first.";
    case "provider_not_configured":
      return "That model's provider is not turned on. Add its line to the settings file and restart JamJar, or choose another model.";
    case "invalid_request":
      return "JamJar could not accept that. Check it and try again.";
    case "job_already_ended":
      return "This job has already ended.";
    case "unreachable":
      return "JamJar could not be reached. Check that it is running, then try again.";
    case "failed":
      return "Something went wrong on the server. Try again, and look at the server's log if it keeps happening.";
  }
}

interface StartScreenProps {
  state: JobsState;
  jobs: Jobs;
  titleRef: Ref<HTMLHeadingElement>;
  onStarted: (id: number) => void;
}

function ModelForm({
  current,
  onSave,
}: {
  current: string;
  onSave: (model: string) => Promise<JobProblem | undefined>;
}) {
  const [model, setModel] = useState(current);
  const [error, setError] = useState<string>();
  const [busy, setBusy] = useState(false);
  const input = useRef<HTMLInputElement>(null);

  const save = async () => {
    if (!/^[^/\s]+\/\S+$/.test(model)) {
      setError(
        "Write it as provider/model, such as anthropic/claude-sonnet-5-6.",
      );
      input.current?.focus();
      return;
    }
    setBusy(true);
    const problem = await onSave(model);
    setBusy(false);
    if (problem) {
      setError(problemWords(problem));
      input.current?.focus();
    }
  };

  return (
    <form
      noValidate
      className="flex flex-col items-start gap-4"
      onSubmit={(event) => {
        event.preventDefault();
        void save();
      }}
    >
      <TextField
        label="Default model"
        hint="Written as provider/model. Every new job runs on it."
        value={model}
        error={error}
        inputRef={input}
        onChange={setModel}
      />
      <Button type="submit" busy={busy}>
        Save this model
      </Button>
    </form>
  );
}

export function StartScreen({
  state,
  jobs,
  titleRef,
  onStarted,
}: StartScreenProps) {
  const [changing, setChanging] = useState(false);
  const model = state.defaultModel;
  return (
    <Page>
      <h1 ref={titleRef} tabIndex={-1} className="font-display text-title-lg">
        Start a job
      </h1>
      {state.reading === "failed" ? (
        <>
          <Banner headline="JamJar could not read your jobs and settings.">
            Check that it is running, then try again.
          </Banner>
          <Button type="button" onPress={() => void jobs.load()}>
            Try again
          </Button>
        </>
      ) : null}
      {model === "" || changing ? (
        <>
          <p className="max-w-prose text-body text-ink-muted">
            {model === ""
              ? "First choose the model your jobs run on. Its provider has to be turned on in the settings file."
              : "New jobs use this model. Jobs that exist keep theirs."}
          </p>
          <ModelForm
            current={model ?? ""}
            onSave={async (chosen) => {
              const outcome = await jobs.setDefaultModel(chosen);
              if (!outcome.ok) {
                return outcome.problem;
              }
              setChanging(false);
              return undefined;
            }}
          />
        </>
      ) : null}
      {model && !changing ? (
        <>
          <p className="max-w-prose text-body text-ink-muted">
            Say what you want done. JamJar works in its own sandbox, which has
            no internet.
          </p>
          <MessageBox
            tall
            label="What should JamJar do?"
            action="Start this job"
            hint={`Runs on ${model}, the default model.`}
            onSend={async (message) => {
              const outcome = await jobs.start(message);
              if (!outcome.ok) {
                return problemWords(outcome.problem);
              }
              onStarted(outcome.id);
              return undefined;
            }}
          />
          <div>
            <Button
              type="button"
              kind="quiet"
              onPress={() => setChanging(true)}
            >
              Change the model
            </Button>
          </div>
        </>
      ) : null}
    </Page>
  );
}
