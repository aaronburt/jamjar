import type { Ref } from "react";
import type { JobProblem, Jobs, JobsState, Settings } from "../core/jobs";
import { Banner } from "../parts/Banner";
import { Button } from "../parts/Button";
import { Link, textLink } from "../parts/Link";
import { MessageBox } from "../parts/MessageBox";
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
  onStarted: (id: number) => void;
}

function webAccess(settings: Settings): string {
  if (settings.classifier_model === "") {
    return "It cannot use the web, because the safety check has no model.";
  }
  return settings.web_access
    ? "It can search the web and read pages, and each time the safety check looks first."
    : "It cannot use the web, because you switched that off.";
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
      {settings && model ? (
        <>
          <p className="max-w-prose text-body text-ink-muted">
            Say what you want done. JamJar works in its own sandbox.{" "}
            {webAccess(settings)}{" "}
            <Link to="/settings" className={textLink}>
              Change this in Settings
            </Link>
          </p>
          <MessageBox
            tall
            label="What should JamJar do?"
            action="Start this chat"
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
        </>
      ) : null}
    </Page>
  );
}
