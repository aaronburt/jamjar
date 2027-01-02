import type { ReactNode, Ref } from "react";
import { fileLimits } from "../core/added-files";
import { homeDraft, type Drafts } from "../core/drafts";
import type {
  ChatChoices,
  JobProblem,
  Jobs,
  JobsState,
  Settings,
} from "../core/jobs";
import { Banner } from "../parts/Banner";
import { Button } from "../parts/Button";
import { Link, textLink } from "../parts/Link";
import { MessageBox } from "../parts/MessageBox";
import { useAgentName } from "../parts/AgentName";
import {
  ChatMemory,
  ChatModel,
  ChatPermissions,
  type Change,
} from "./ChatControls";
import { ModelPicker } from "./ModelPicker";
import { NameForm } from "./Owner";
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
    case "file_too_large":
      return "One of these files is too large. Take it out, then send.";
    case "file_not_found":
      return "JamJar no longer holds one of these files. Take them out and add them again.";
    case "commands_off":
      return "This chat can’t take files while Commands is off. Take the files out, or switch Commands on.";
    case "job_busy":
      return "This chat is working or waiting for you. Try again once it has stopped.";
    case "reply_not_found":
      return "That reply is no longer there. Open the chat again.";
    case "memory_full":
      return "Memory is full. Delete or shorten a note first.";
    case "note_known":
      return "Memory already holds this note.";
    case "note_not_found":
      return "This note is no longer there.";
    case "unreachable":
      return "JamJar could not be reached. Check that it is running, then try again.";
    case "failed":
      return "Something went wrong on the server. Try again, and look at the server's log if it keeps happening.";
  }
}

export function startingQuestion(name: string): string {
  return `What should ${name} do?`;
}

const question =
  "text-center wrap-anywhere font-display text-title-md wide:text-title-lg";

function Middle({
  controls,
  foot,
  children,
}: {
  controls?: ReactNode;
  foot?: ReactNode;
  children: ReactNode;
}) {
  return (
    <main className="relative flex min-h-0 min-w-0 flex-1 flex-col items-center overflow-y-auto px-3 pt-6 pb-3 wide:px-10 wide:pt-3 wide:pb-6">
      <div className="hidden h-control-sm w-full flex-none justify-end gap-2 wide:flex">
        {controls}
      </div>
      <div className="flex-1 max-wide:hidden" />
      <div className="flex w-full max-w-start flex-col gap-5 max-wide:flex-1">
        <div className="flex flex-col items-center gap-5 max-wide:flex-1 max-wide:justify-center">
          {children}
        </div>
        {foot}
      </div>
      <div className="flex-1 max-wide:hidden" />
    </main>
  );
}

interface StartScreenProps {
  state: JobsState;
  jobs: Jobs;
  drafts: Drafts;
  titleRef: Ref<HTMLHeadingElement>;
  choices: ChatChoices;
  onChoose: Change;
  onStarted: (id: string) => void;
}

function webMissing(settings: Settings, checked: boolean): string | undefined {
  if (!settings.web_access) {
    return "JamJar cannot use the web, because you switched that off.";
  }
  return checked && settings.classifier_model === ""
    ? "JamJar cannot use the web, because the safety check has no model."
    : undefined;
}

export function StartScreen({
  state,
  jobs,
  drafts,
  titleRef,
  choices,
  onChoose,
  onStarted,
}: StartScreenProps) {
  const name = useAgentName();
  const { settings } = state;
  const model = settings?.default_model;
  const hasProvider = state.providers.some((each) => each.state === "on");
  if (settings && model && settings.owner_name === "") {
    return (
      <Middle>
        <h1 ref={titleRef} tabIndex={-1} className={question}>
          What should {name} call you?
        </h1>
        <NameForm jobs={jobs} name="" />
      </Middle>
    );
  }
  if (settings && model) {
    const chat = {
      web: choices.web ?? settings.new_chat_web,
      commands: choices.commands ?? settings.new_chat_commands,
      memory: choices.memory ?? settings.new_chat_memory,
      safety_check: choices.safety_check ?? settings.new_chat_safety_check,
      internet: choices.internet ?? settings.new_chat_internet,
      opened_sites: [],
    };
    const missing = chat.web
      ? webMissing(settings, chat.safety_check)
      : undefined;
    const notice = missing ? (
      <p className="text-center text-small text-ink-muted">
        {missing}{" "}
        <Link to="/settings" className={textLink}>
          Change this in Settings
        </Link>
      </p>
    ) : null;
    const permissions = (
      <>
        <ChatPermissions chat={chat} settings={settings} onChange={onChoose} />
        <ChatMemory on={chat.memory} onChange={onChoose} />
      </>
    );
    return (
      <Middle
        controls={
          <>
            {permissions}
            <ChatModel
              jobs={jobs}
              state={state}
              model={choices.model ?? model}
              level={choices.thinking ?? settings.default_model_thinking}
              onChange={onChoose}
            />
          </>
        }
        foot={
          <>
            {" "}
            <MessageBox
              label="Say what you want done"
              prompt="Say what you want done"
              action="Start this chat"
              drafts={drafts}
              chat={homeDraft}
              takes={chat.commands ? fileLimits(settings) : undefined}
              onSend={async (message, files) => {
                const outcome = await jobs.start(message, files, choices);
                if (!outcome.ok) {
                  return problemWords(outcome.problem);
                }
                onStarted(outcome.id);
                return undefined;
              }}
            />
            {notice ? <div className="max-wide:hidden">{notice}</div> : null}
          </>
        }
      >
        <h1 ref={titleRef} tabIndex={-1} className={question}>
          {state.heading || settings.home_question || startingQuestion(name)}
        </h1>
        <div className="flex gap-2 wide:hidden">{permissions}</div>
        {notice ? <div className="wide:hidden">{notice}</div> : null}
      </Middle>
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
          <ProviderForm jobs={jobs} providers={state.providers} />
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
            onSave={async (chosen, thinking) => {
              const outcome = await jobs.saveSettings({
                default_model: chosen,
                default_model_thinking: thinking,
              });
              return outcome.ok ? undefined : problemWords(outcome.problem);
            }}
          />
        </>
      ) : null}
    </Page>
  );
}
