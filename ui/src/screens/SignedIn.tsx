import { useEffect, type ReactNode, type Ref } from "react";
import type { Jobs, JobsState } from "../core/jobs";
import type { Router, Screen } from "../core/router";
import type { Devices, DevicesState } from "../core/devices";
import type { Session } from "../core/session";
import { Banner } from "../parts/Banner";
import { Button } from "../parts/Button";
import { JobList } from "../parts/JobList";
import { Link, textLink } from "../parts/Link";
import { DevicesScreen } from "./DevicesScreen";
import { JobScreen } from "./JobScreen";
import { Page, Shell, startLink } from "./Shell";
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
      return job?.title ?? `Chat ${screen.id}`;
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

  const body = () => {
    switch (screen.name) {
      case "start":
        return (
          <StartScreen
            state={state}
            jobs={jobs}
            titleRef={titleRef}
            onStarted={(id) => router.go(`/chats/${id}`)}
          />
        );
      case "jobs":
        return (
          <Plain title={title} titleRef={titleRef}>
            <Link to="/" className={startLink}>
              Start a chat
            </Link>
            <JobList jobs={state.jobs} onOlder={onOlder} />
          </Plain>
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
                Nothing has the number {screen.id}.{" "}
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
      onOlder={onOlder}
    >
      {body()}
    </Shell>
  );
}
