import { useEffect, useRef, useSyncExternalStore } from "react";
import type { Router, Screen } from "./core/router";
import type { Session, SessionState } from "./core/session";
import type { Store } from "./core/store";
import { Banner } from "./parts/Banner";
import { Button } from "./parts/Button";
import { EntryCard } from "./parts/EntryCard";
import { PasswordScreen } from "./screens/PasswordScreen";
import { Shell } from "./screens/Shell";

interface AppProps {
  router: Router;
  session: Session;
  sessionStore: Store<SessionState>;
}

function titleOf(state: SessionState, screen: Screen): string | undefined {
  if (!state.known) {
    return state.unreachable ? "JamJar could not be reached" : undefined;
  }
  if (!state.signedIn) {
    return state.passwordSet ? "Sign in" : "Set your password";
  }
  return screen.name === "start" ? "Start a job" : "Nothing at this address";
}

export function App({ router, session, sessionStore }: AppProps) {
  const state = useSyncExternalStore(sessionStore.subscribe, sessionStore.get);
  const screen = useSyncExternalStore(router.subscribe, router.screen);
  const heading = useRef<HTMLHeadingElement>(null);
  const title = titleOf(state, screen);
  const shownBefore = useRef<string>(undefined);

  useEffect(() => {
    if (title === undefined) {
      return;
    }
    document.title = `${title} · JamJar`;
    if (shownBefore.current !== undefined && shownBefore.current !== title) {
      heading.current?.focus();
    }
    shownBefore.current = title;
  }, [title]);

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
        titleRef={heading}
      />
    );
  }
  if (screen.name === "start") {
    return (
      <Shell title="Start a job" titleRef={heading}>
        <p className="max-w-prose text-body text-ink-muted">
          Say what you want done. JamJar works in its own sandbox and asks
          before it reaches anything outside that it was not asked for.
        </p>
      </Shell>
    );
  }
  return (
    <Shell title="Nothing at this address" titleRef={heading}>
      <p className="max-w-prose text-body">
        This address does not lead anywhere in JamJar.{" "}
        <a
          href="/"
          className="rounded-sm underline decoration-2 underline-offset-4 hover:decoration-4"
          onClick={(event) => {
            event.preventDefault();
            router.go("/");
          }}
        >
          Go to Start a job
        </a>
      </p>
    </Shell>
  );
}
