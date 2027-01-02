import { useEffect, useRef, useSyncExternalStore } from "react";
import type { Devices, DevicesState } from "./core/devices";
import type { Drafts } from "./core/drafts";
import type { Jobs, JobsState } from "./core/jobs";
import type { Router, Screen } from "./core/router";
import type { Session, SessionState } from "./core/session";
import type { Store } from "./core/store";
import type { Theme } from "./core/theme";
import { AgentName, defaultAgentName } from "./parts/AgentName";
import { Banner } from "./parts/Banner";
import { Button } from "./parts/Button";
import { EntryCard } from "./parts/EntryCard";
import { PasswordScreen } from "./screens/PasswordScreen";
import { LogoAddress } from "./parts/LogoAddress";
import { Go } from "./parts/Link";
import { defaultServiceName, ServiceName } from "./parts/ServiceName";
import { SignedIn, signedInTitle } from "./screens/SignedIn";
import jar from "./theme/logo.svg";

interface AppProps {
  router: Router;
  session: Session;
  sessionStore: Store<SessionState>;
  jobs: Jobs;
  jobsStore: Store<JobsState>;
  drafts: Drafts;
  devices: Devices;
  devicesStore: Store<DevicesState>;
  theme: Theme;
}

function titleOf(
  state: SessionState,
  screen: Screen,
  jobs: JobsState,
): string | undefined {
  if (!state.known) {
    return state.unreachable ? "JamJar could not be reached" : undefined;
  }
  if (!state.signedIn) {
    return state.passwordSet ? "Sign in" : "Set your password";
  }
  return signedInTitle(screen, jobs);
}

export function App({
  router,
  session,
  sessionStore,
  jobs,
  jobsStore,
  drafts,
  devices,
  devicesStore,
  theme,
}: AppProps) {
  const state = useSyncExternalStore(sessionStore.subscribe, sessionStore.get);
  const screen = useSyncExternalStore(router.subscribe, router.screen);
  const jobsState = useSyncExternalStore(jobsStore.subscribe, jobsStore.get);
  const devicesState = useSyncExternalStore(
    devicesStore.subscribe,
    devicesStore.get,
  );
  const { settings, reading } = jobsState;
  const waiting = state.known && state.signedIn && reading === "reading";
  const named = settings?.service_name || defaultServiceName;
  const logo = settings?.logo ?? "";
  const heading = useRef<HTMLHeadingElement>(null);
  const title = titleOf(state, screen, jobsState);
  const shownBefore = useRef<string>(undefined);
  const headingBefore = useRef<HTMLHeadingElement>(null);
  const moved = useRef(false);
  const place =
    title === undefined ? undefined : `${title} ${JSON.stringify(screen)}`;

  useEffect(() => {
    if (title !== undefined) {
      document.title = `${title} · ${named}`;
    }
  }, [title, named]);

  useEffect(() => {
    const icon = document.querySelector<HTMLLinkElement>('link[rel="icon"]');
    if (icon) {
      icon.href = logo || jar;
    }
  }, [logo]);

  useEffect(() => {
    if (title === undefined || place === undefined) {
      return;
    }
    if (shownBefore.current !== undefined && shownBefore.current !== place) {
      moved.current = true;
      heading.current?.focus();
    }
    shownBefore.current = place;
  }, [title, place]);

  useEffect(() => {
    const replaced = heading.current !== headingBefore.current;
    headingBefore.current = heading.current;
    if (replaced && moved.current && document.activeElement === document.body) {
      heading.current?.focus();
    }
  });

  if (!state.known) {
    if (!state.unreachable || title === undefined) {
      return null;
    }
    return (
      <EntryCard title={title} titleRef={heading}>
        <Banner headline="This page could not reach its server.">
          Check that JamJar is running and that this device is connected, then
          try again.
        </Banner>
        <Button type="button" wide onPress={() => void session.load()}>
          Try again
        </Button>
      </EntryCard>
    );
  }
  if (!state.signedIn) {
    return (
      <PasswordScreen
        session={session}
        passwordSet={state.passwordSet}
        passkeySet={state.passkeySet}
        titleRef={heading}
      />
    );
  }
  const unread = waiting && !settings;
  return (
    <ServiceName value={unread ? "" : named}>
      <AgentName value={unread ? "" : settings?.agent_name || defaultAgentName}>
        <LogoAddress value={logo}>
          <Go value={router.go}>
            <SignedIn
              router={router}
              screen={screen}
              jobs={jobs}
              drafts={drafts}
              state={jobsState}
              session={session}
              devices={devices}
              devicesState={devicesState}
              theme={theme}
              titleRef={heading}
              title={title ?? ""}
            />
          </Go>
        </LogoAddress>
      </AgentName>
    </ServiceName>
  );
}
