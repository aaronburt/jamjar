import { useEffect, useRef, useState, type Ref } from "react";
import {
  maxPasswordLength,
  minPasswordLength,
  passwordLengthProblem,
  waitInWords,
  type Outcome,
  type Session,
} from "../core/session";
import { Banner } from "../parts/Banner";
import { Button } from "../parts/Button";
import { EntryCard } from "../parts/EntryCard";
import { PasswordField } from "../parts/Field";

interface PasswordScreenProps {
  session: Session;
  passwordSet: boolean;
  titleRef: Ref<HTMLHeadingElement>;
}

type Problem = Exclude<Outcome, { ok: true }> | { problem: "empty" };

function tooShort(length: number): string {
  return `That password has ${length} ${length === 1 ? "character" : "characters"}. It needs at least ${minPasswordLength}.`;
}

function tooLong(length: number): string {
  return `That password has ${length} characters. It can have at most ${maxPasswordLength}.`;
}

function fieldError(problem: Problem | undefined, password: string) {
  switch (problem?.problem) {
    case "empty":
      return "Type your password, then sign in.";
    case "wrong_password":
      return "That is not the password. Check it and try again.";
    case "password_too_short":
      return tooShort([...password].length);
    case "password_too_long":
      return tooLong([...password].length);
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
  titleRef,
}: PasswordScreenProps) {
  const [password, setPassword] = useState("");
  const [problem, setProblem] = useState<Problem>();
  const [rejected, setRejected] = useState("");
  const [busy, setBusy] = useState(false);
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

  const submit = async () => {
    if (passwordSet && password === "") {
      refuse({ problem: "empty" });
      return;
    }
    const length = passwordSet ? undefined : passwordLengthProblem(password);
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

  const action = passwordSet ? "Sign in" : "Set password and sign in";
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
          There were 10 wrong passwords in 5 minutes, so JamJar is refusing
          every password until the time is up.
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
              : `At least ${minPasswordLength} characters. Any characters count, so a few words in a row works well.`
          }
          error={paused ? undefined : fieldError(problem, rejected)}
          unavailable={paused}
          inputRef={input}
          onChange={setPassword}
        />
        <Button type="submit" wide busy={busy} unavailable={paused}>
          {action}
        </Button>
      </form>
    </EntryCard>
  );
}
