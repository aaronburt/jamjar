import type { Ref } from "react";
import type { JobProblem, Jobs, JobsState, Settings } from "../core/jobs";
import { Banner } from "../parts/Banner";
import { Button } from "../parts/Button";
import { Link, textLink } from "../parts/Link";
import { MessageBox } from "../parts/MessageBox";
import { ModelName } from "../parts/ModelName";
import { ModelPicker } from "./ModelPicker";
import { ProviderForm } from "./Providers";
import { Page } from "./Shell";

export function problemWords(problem: JobProblem): string {
  switch (problem) {
    case "no_default_model":
      return "No default model is set. Choose one first.";
    case "provider_not_configured":
      return "That model's provider is not turned on. Turn it on in Settings, or choose another model.";
    case "invalid_request":
      return "JamJar could not accept that. Check it and try again.";
    case "job_already_ended":
      return "This chat has already ended.";
    case "check_not_waiting":
      return "This call is no longer waiting for an answer.";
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
  onStarted: (id: string) => void;
}

function webMissing(settings: Settings): string | undefined {
  if (settings.classifier_model === "") {
    return "JamJar cannot use the web, because the safety check has no model.";
  }
  return settings.web_access
    ? undefined
    : "JamJar cannot use the web, because you switched that off.";
}

export function StartScreen({
  state,
  jobs,
  titleRef,
  onStarted,
}: StartScreenProps) {
  const { settings } = state;
  const model = settings?.default_model;
  const hasProvider = state.providers.some((each) => each.state === "on");
  if (settings && model) {
    const missing = webMissing(settings);
    return (
      <main className="relative flex min-h-0 min-w-0 flex-1 flex-col items-center overflow-y-auto px-3 py-6 wide:px-10 wide:pt-3">
        <div className="hidden w-full flex-none justify-end wide:flex">
          <ModelName model={model} />
        </div>
        <div className="flex-1 max-wide:hidden" />
        <div className="flex w-full max-w-start flex-col gap-4">
          <h1
            ref={titleRef}
            tabIndex={-1}
            className="font-display text-title-md wide:text-title-lg"
          >
            What should JamJar do?
          </h1>
          <MessageBox
            tall
            label="Say what you want done"
            prompt="Say what you want done"
            action="Start this chat"
            onSend={async (message) => {
              const outcome = await jobs.start(message);
              if (!outcome.ok) {
                return problemWords(outcome.problem);
              }
              onStarted(outcome.id);
              return undefined;
            }}
          />
          {missing ? (
            <p className="max-w-prose text-small text-ink-muted">
              {missing}{" "}
              <Link to="/settings" className={textLink}>
                Change this in Settings
              </Link>
            </p>
          ) : null}
        </div>
        <div className="flex-2" />
      </main>
    );
  }
  return (
    <Page>
      <h1 ref={titleRef} tabIndex={-1} className="font-display text-title-lg">
        Start a chat
      </h1>
      {state.reading === "failed" ? (
        <>
          <Banner headline="JamJar could not read your chats and settings.">
            Check that it is running, then try again.
          </Banner>
          <Button type="button" onPress={() => void jobs.load()}>
            Try again
          </Button>
        </>
      ) : null}
      {model === "" && !hasProvider ? (
        <>
          <p className="max-w-prose text-body text-ink-muted">
            First turn on the provider whose models your chats run on. You can
            add more in Settings.
          </p>
          <ProviderForm
            jobs={jobs}
            providers={state.providers}
            kind="primary"
          />
        </>
      ) : null}
      {model === "" && hasProvider ? (
        <>
          <p className="max-w-prose text-body text-ink-muted">
            Now choose the model your chats run on.
          </p>
          <ModelPicker
            jobs={jobs}
            providers={state.providers}
            providersSaved={state.providersSaved}
            label="Default model"
            user="chats use"
            current=""
            hint="Every new chat runs on it."
            action="Save this model"
            onSave={async (chosen) => {
              const outcome = await jobs.saveSettings({
                default_model: chosen,
              });
              return outcome.ok ? undefined : problemWords(outcome.problem);
            }}
          />
        </>
      ) : null}
    </Page>
  );
}
