import { useEffect, useState, type ReactNode, type Ref } from "react";
import type { ChatChoices, Jobs, JobsState } from "../core/jobs";
import type { Router, Screen } from "../core/router";
import type { Devices, DevicesState } from "../core/devices";
import type { Session } from "../core/session";
import { Banner } from "../parts/Banner";
import { Button } from "../parts/Button";
import { JobList, Owner, StartLink } from "../parts/JobList";
import { Link, textLink } from "../parts/Link";
import { ChatModel } from "./ChatControls";
import { DevicesScreen } from "./DevicesScreen";
import { JobScreen } from "./JobScreen";
import { Page, Shell, Wordmark } from "./Shell";
import { SettingsScreen } from "./SettingsScreen";
import { problemWords, StartScreen } from "./StartScreen";

interface SignedInProps {
  router: Router;
  screen: Screen;
  jobs: Jobs;
  state: JobsState;
  session: Session;
  devices: Devices;
  devicesState: DevicesState;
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
      return "Settings";
    case "devices":
      return "Signed-in devices";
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
  state,
  session,
  devices,
  devicesState,
  titleRef,
  title,
}: SignedInProps) {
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
  const shownModel = starting
    ? (choices.model ?? state.settings?.default_model)
    : state.jobs.find((each) => each.id === openID)?.model;

  const body = () => {
    switch (screen.name) {
      case "start":
        return (
          <StartScreen
            state={state}
            jobs={jobs}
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
            <div className="relative min-h-0 flex-1 overflow-y-auto px-2 pb-2 wide:p-12">
              <div className="mx-auto flex w-full max-w-measure flex-col">
                <div className="flex items-center justify-between py-2 pl-3">
                  <h1
                    ref={titleRef}
                    tabIndex={-1}
                    className="text-small font-bold text-ink-muted wide:font-display wide:text-title-lg wide:text-ink"
                  >
                    {title}
                  </h1>
                  <StartLink />
                </div>
                <JobList jobs={state.jobs} onOlder={onOlder} />
              </div>
            </div>
            <div className="wide:hidden">
              <Owner atSettings={false} />
            </div>
          </main>
        );
      case "devices":
        return (
          <DevicesScreen
            state={devicesState}
            devices={devices}
            session={session}
            titleRef={titleRef}
          />
        );
      case "settings":
        if (state.settings) {
          return (
            <SettingsScreen
              settings={state.settings}
              providers={state.providers}
              providersSaved={state.providersSaved}
              jobs={jobs}
              session={session}
              devices={devices}
              deviceCount={devicesState.devices.length}
              titleRef={titleRef}
            />
          );
        }
        return (
          <Plain title={title} titleRef={titleRef}>
            {state.reading === "failed" ? (
              <>
                <Banner headline="JamJar could not read your settings.">
                  Check that it is running, then try again.
                </Banner>
                <Button type="button" onPress={() => void jobs.load()}>
                  Try again
                </Button>
              </>
            ) : (
              <output className="text-body text-ink-muted">
                Reading your settings.
              </output>
            )}
          </Plain>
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
            titleRef={titleRef}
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
      currentID={openID}
      at={screen.name}
      control={
        shownModel ? (
          <ChatModel
            jobs={jobs}
            state={state}
            model={shownModel}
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
    >
      {body()}
    </Shell>
  );
}
