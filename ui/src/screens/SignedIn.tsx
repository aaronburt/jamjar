import { useEffect, useState, type ReactNode, type Ref } from "react";
import type { ChatChoices, Jobs, JobsState } from "../core/jobs";
import { addressOf, type Router, type Screen } from "../core/router";
import type { Devices, DevicesState } from "../core/devices";
import type { Drafts } from "../core/drafts";
import type { Session } from "../core/session";
import type { Theme } from "../core/theme";
import { Banner } from "../parts/Banner";
import { Button } from "../parts/Button";
import { ChatList } from "../parts/ChatList";
import { Link, textLink } from "../parts/Link";
import { useWide } from "../parts/useWide";
import { ChatModel } from "./ChatControls";
import { JobScreen } from "./JobScreen";
import { Owner } from "./Owner";
import { Page, Shell, Wordmark } from "./Shell";
import { SettingsScreen, settingsTitle } from "./SettingsScreen";
import { problemWords, StartScreen } from "./StartScreen";

interface SignedInProps {
  router: Router;
  screen: Screen;
  jobs: Jobs;
  drafts: Drafts;
  state: JobsState;
  session: Session;
  devices: Devices;
  devicesState: DevicesState;
  theme: Theme;
  titleRef: Ref<HTMLHeadingElement>;
  title: string;
}

function Plain({
  title,
  titleRef,
  children,
}: {
  title: string;
  titleRef: Ref<HTMLHeadingElement>;
  children: ReactNode;
}) {
  return (
    <Page>
      <h1 ref={titleRef} tabIndex={-1} className="font-display text-title-lg">
        {title}
      </h1>
      {children}
    </Page>
  );
}

export function signedInTitle(screen: Screen, state: JobsState): string {
  switch (screen.name) {
    case "start":
      return "Start a chat";
    case "jobs":
      return "Chats";
    case "settings":
      return settingsTitle(screen.section);
    case "not-found":
      return "Nothing at this address";
    case "job": {
      const job = state.jobs.find((each) => each.id === screen.id);
      const reading =
        state.open?.id === screen.id ? state.open.reading : "reading";
      if (reading === "missing") {
        return "There is no such chat";
      }
      return job?.title ?? "Chat";
    }
  }
}

export function SignedIn({
  router,
  screen,
  jobs,
  drafts,
  state,
  session,
  devices,
  devicesState,
  theme,
  titleRef,
  title,
}: SignedInProps) {
  const wide = useWide();
  const openID = screen.name === "job" ? screen.id : undefined;
  useEffect(() => {
    if (openID === undefined) {
      return;
    }
    void jobs.open(openID);
    return () => jobs.leave();
  }, [jobs, openID]);

  const onOlder =
    state.olderBefore === undefined
      ? undefined
      : async () => {
          const outcome = await jobs.loadOlder();
          return outcome.ok ? undefined : problemWords(outcome.problem);
        };

  const [chosen, setChosen] = useState<{ at: Screen; choices: ChatChoices }>();
  const choices = chosen?.at === screen ? chosen.choices : {};
  const choose = (more: ChatChoices) => {
    setChosen({ at: screen, choices: { ...choices, ...more } });
    return Promise.resolve(undefined);
  };

  const starting = screen.name === "start";
  const shownChat = state.jobs.find((each) => each.id === openID);
  const shownModel = starting
    ? (choices.model ?? state.settings?.default_model)
    : shownChat?.model;
  const shownLevel = starting
    ? (choices.thinking ?? state.settings?.default_model_thinking)
    : shownChat?.thinking;

  const address = addressOf(screen);
  const [chatsAt, setChatsAt] = useState(address ?? "/");
  if (address !== undefined && address !== chatsAt) {
    setChatsAt(address);
  }

  if (screen.name === "settings") {
    return (
      <SettingsScreen
        section={screen.section}
        chatsAt={chatsAt}
        state={state}
        jobs={jobs}
        session={session}
        devices={devices}
        devicesState={devicesState}
        theme={theme}
        titleRef={titleRef}
      />
    );
  }

  const owner = <Owner jobs={jobs} name={state.settings?.owner_name} />;
  const body = () => {
    switch (screen.name) {
      case "start":
        return (
          <StartScreen
            state={state}
            jobs={jobs}
            drafts={drafts}
            titleRef={titleRef}
            choices={choices}
            onChoose={choose}
            onStarted={(id) => router.go(`/chats/${id}`)}
          />
        );
      case "jobs":
        return (
          <main className="flex min-h-0 min-w-0 flex-1 flex-col bg-surface wide:bg-page">
            <div className="wide:hidden">
              <Wordmark />
            </div>
            <div className="mx-auto flex min-h-0 w-full max-w-measure flex-1 flex-col wide:py-8">
              <ChatList
                title={
                  <h1
                    ref={titleRef}
                    tabIndex={-1}
                    className="text-small font-bold text-ink-muted wide:font-display wide:text-title-lg wide:text-ink"
                  >
                    {title}
                  </h1>
                }
                jobs={state.jobs}
                deleted={state.deleted}
                onOlder={onOlder}
                onSearch={jobs.search}
              />
            </div>
            <div className="wide:hidden">{owner}</div>
          </main>
        );
      case "job": {
        const job = state.jobs.find((each) => each.id === screen.id);
        const open = state.open?.id === screen.id ? state.open : undefined;
        if (open?.reading === "missing") {
          return (
            <Plain title={title} titleRef={titleRef}>
              <p className="max-w-prose text-body">
                There is no chat at this address.{" "}
                <Link to="/" className={textLink}>
                  Go to Start a chat
                </Link>
              </p>
            </Plain>
          );
        }
        if (open?.reading === "failed") {
          return (
            <Plain title={title} titleRef={titleRef}>
              <Banner headline="JamJar could not read this chat.">
                Check that it is running, then try again.
              </Banner>
              <Button type="button" onPress={() => void jobs.open(screen.id)}>
                Try again
              </Button>
            </Plain>
          );
        }
        if (open?.reading !== "ready" || !job) {
          return (
            <Plain title={title} titleRef={titleRef}>
              <output className="text-body text-ink-muted">
                Reading this chat.
              </output>
            </Plain>
          );
        }
        return (
          <JobScreen
            key={job.id}
            state={state}
            open={open}
            job={job}
            jobs={jobs}
            drafts={drafts}
            found={screen.message}
            titleRef={titleRef}
            onDeleted={() => router.go(wide ? "/" : "/chats")}
          />
        );
      }
      case "not-found":
        return (
          <Plain title={title} titleRef={titleRef}>
            <p className="max-w-prose text-body">
              This address does not lead anywhere in JamJar.{" "}
              <Link to="/" className={textLink}>
                Go to Start a chat
              </Link>
            </p>
          </Plain>
        );
    }
  };

  return (
    <Shell
      jobs={state.jobs}
      deleted={state.deleted}
      currentID={openID}
      at={screen.name}
      owner={owner}
      control={
        shownModel ? (
          <ChatModel
            jobs={jobs}
            state={state}
            model={shownModel}
            level={shownLevel ?? ""}
            onBar
            onChange={
              starting
                ? choose
                : async (change) => {
                    const outcome = await jobs.changeChat(openID ?? "", change);
                    return outcome.ok
                      ? undefined
                      : problemWords(outcome.problem);
                  }
            }
          />
        ) : null
      }
      onOlder={onOlder}
      onSearch={jobs.search}
    >
      {body()}
    </Shell>
  );
}
