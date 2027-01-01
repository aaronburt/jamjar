import { useEffect, useRef, useState, type Ref } from "react";
import { passkeyWords, type PasskeyProblem } from "../core/passkeys";
import {
  maxPasswordLength,
  passwordLengthProblem,
  startingPasswordLength,
  waitInWords,
  type Refusal,
  type Session,
} from "../core/session";
import { Banner } from "../parts/Banner";
import { Button } from "../parts/Button";
import { EntryCard } from "../parts/EntryCard";
import { PasswordField } from "../parts/Field";

interface PasswordScreenProps {
  session: Session;
  passwordSet: boolean;
  passkeySet: boolean;
  titleRef: Ref<HTMLHeadingElement>;
}

type Problem = Refusal | { problem: "empty" };

export function tooShort(password: string, shortest: number): string {
  const length = [...password].length;
  return `That password has ${length} ${length === 1 ? "character" : "characters"}. It needs at least ${shortest}.`;
}

export function tooLong(password: string): string {
  const length = [...password].length;
  return `That password has ${length} characters. It can have at most ${maxPasswordLength}.`;
}

function fieldError(problem: Problem | undefined, password: string) {
  switch (problem?.problem) {
    case "empty":
      return "Type your password, then sign in.";
    case "wrong_password":
      return "That is not the password. Check it and try again.";
    case "password_too_short":
      return tooShort(password, startingPasswordLength);
    case "password_too_long":
      return tooLong(password);
  }
  return undefined;
}

interface Pause {
  until: number;
  toldSeconds: number;
  secondsLeft: number;
}

function secondsUntil(moment: number): number {
  return Math.max(0, Math.ceil((moment - Date.now()) / 1000));
}

function usePause() {
  const [pause, setPause] = useState<Pause>();
  const until = pause?.until;
  useEffect(() => {
    if (until === undefined) {
      return;
    }
    const ticking = setInterval(() => {
      const secondsLeft = secondsUntil(until);
      setPause((earlier) =>
        earlier && secondsLeft > 0 ? { ...earlier, secondsLeft } : undefined,
      );
    }, 1000);
    return () => clearInterval(ticking);
  }, [until]);
  const start = (seconds: number) =>
    setPause({
      until: Date.now() + seconds * 1000,
      toldSeconds: seconds,
      secondsLeft: seconds,
    });
  return { pause, start };
}

export function PasswordScreen({
  session,
  passwordSet,
  passkeySet,
  titleRef,
}: PasswordScreenProps) {
  const [password, setPassword] = useState("");
  const [problem, setProblem] = useState<Problem>();
  const [rejected, setRejected] = useState("");
  const [busy, setBusy] = useState(false);
  const [passkeyBusy, setPasskeyBusy] = useState(false);
  const [passkeyProblem, setPasskeyProblem] = useState<PasskeyProblem>();
  const offersPasskey = passkeySet && session.canUsePasskeys();
  const input = useRef<HTMLInputElement>(null);
  const { pause, start: startPause } = usePause();
  const paused = pause !== undefined;

  const refuse = (found: Problem) => {
    setProblem(found);
    setRejected(password);
    if (found.problem === "too_many_attempts") {
      startPause(found.waitSeconds);
      return;
    }
    input.current?.focus();
  };

  const signInWithPasskey = async () => {
    setProblem(undefined);
    setPasskeyProblem(undefined);
    setPasskeyBusy(true);
    const outcome = await session.signInWithPasskey();
    setPasskeyBusy(false);
    if (outcome.ok) {
      return;
    }
    if (outcome.problem === "failed" || outcome.problem === "unreachable") {
      setProblem(outcome);
    } else if (outcome.problem.startsWith("passkey")) {
      setPasskeyProblem(outcome.problem as PasskeyProblem);
    }
  };

  const submit = async () => {
    setPasskeyProblem(undefined);
    if (passwordSet && password === "") {
      refuse({ problem: "empty" });
      return;
    }
    const length = passwordSet
      ? undefined
      : passwordLengthProblem(password, startingPasswordLength);
    if (length) {
      refuse({ ok: false, problem: length.problem });
      return;
    }
    setBusy(true);
    const outcome = await (passwordSet
      ? session.signIn(password)
      : session.setPassword(password));
    setBusy(false);
    if (!outcome.ok) {
      refuse(outcome);
    }
  };

  const action = !passwordSet
    ? "Set password and sign in"
    : offersPasskey
      ? "Sign in with password"
      : "Sign in";
  return (
    <EntryCard
      title={passwordSet ? "Sign in" : "Set your password"}
      titleRef={titleRef}
    >
      {pause ? (
        <Banner
          headline={
            <>
              Password sign-in is paused for{" "}
              <span aria-hidden="true">{waitInWords(pause.secondsLeft)}</span>
              <span className="sr-only">{waitInWords(pause.toldSeconds)}</span>.
            </>
          }
        >
          There were too many wrong passwords, so JamJar is refusing every
          password until the time is up.
        </Banner>
      ) : null}
      {problem?.problem === "failed" ? (
        <Banner headline="JamJar could not do that.">
          Something went wrong on the server. Try again, and look at the
          server&apos;s log if it keeps happening.
        </Banner>
      ) : null}
      {problem?.problem === "unreachable" ? (
        <Banner headline="JamJar could not be reached.">
          Check that it is running and that this device is connected, then try
          again.
        </Banner>
      ) : null}
      {passkeyProblem ? (
        <Banner headline="The passkey did not sign you in.">
          {passkeyWords(passkeyProblem)}
        </Banner>
      ) : null}
      {offersPasskey ? (
        <>
          <Button
            type="button"
            wide
            busy={passkeyBusy}
            unavailable={busy}
            onPress={() => void signInWithPasskey()}
          >
            Sign in with a passkey
          </Button>
          <p className="flex items-center gap-4 text-small text-ink-muted">
            <span
              aria-hidden="true"
              className="flex-1 border-t-2 border-hairline"
            />
            or
            <span
              aria-hidden="true"
              className="flex-1 border-t-2 border-hairline"
            />
          </p>
        </>
      ) : null}
      <form
        noValidate
        className="flex flex-col gap-6"
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
      >
        <PasswordField
          label="Password"
          purpose={passwordSet ? "current-password" : "new-password"}
          value={password}
          hint={
            passwordSet
              ? undefined
              : `At least ${startingPasswordLength} characters. Any characters count, so a few words in a row works well.`
          }
          error={paused ? undefined : fieldError(problem, rejected)}
          unavailable={paused}
          inputRef={input}
          onChange={setPassword}
        />
        <Button
          type="submit"
          wide
          kind={offersPasskey ? "secondary" : "primary"}
          busy={busy}
          unavailable={paused || passkeyBusy}
        >
          {action}
        </Button>
      </form>
    </EntryCard>
  );
}
