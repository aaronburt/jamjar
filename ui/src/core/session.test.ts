import { expect, test } from "vitest";
import { ApiError, type Api } from "./api";
import {
  createSession,
  passwordLengthProblem,
  waitInWords,
  type SessionState,
} from "./session";
import { createStore } from "./store";

function sessionAnswering(answers: (() => unknown)[]) {
  const calls: unknown[][] = [];
  const api: Api = {
    call: (...call) => {
      calls.push(call);
      const answer = answers.shift();
      if (!answer) {
        throw new Error("The test gave no answer for this call.");
      }
      return new Promise((resolve) => resolve(answer())) as never;
    },
  };
  const store = createStore<SessionState>({ known: false });
  return { calls, store, session: createSession(api, store) };
}

function refusing(status: number, code: string, retryAfterSeconds?: number) {
  return () => {
    throw new ApiError(status, code, retryAfterSeconds);
  };
}

test("loading asks the core whether a password is set and who is signed in", async () => {
  const { session, store, calls } = sessionAnswering([
    () => ({ password_set: true, signed_in: false }),
  ]);

  await session.load();

  expect(calls).toEqual([["GET", "/api/session"]]);
  expect(store.get()).toEqual({
    known: true,
    passwordSet: true,
    signedIn: false,
  });
});

test("loading that cannot reach the core says so", async () => {
  const { session, store } = sessionAnswering([
    () => {
      throw new TypeError("Failed to fetch");
    },
  ]);

  await session.load();

  expect(store.get()).toEqual({ known: false, unreachable: true });
});

test("checking again shows the password screen only when the core says nobody is signed in", async () => {
  const { session, store } = sessionAnswering([
    () => {
      throw new TypeError("Failed to fetch");
    },
    () => ({ password_set: true, signed_in: false }),
  ]);
  store.set({ known: true, passwordSet: true, signedIn: true });

  await session.check();
  expect(store.get()).toMatchObject({ known: true, signedIn: true });

  await session.check();
  expect(store.get()).toMatchObject({ known: true, signedIn: false });
});

test("setting the first password signs this browser in", async () => {
  const { session, store, calls } = sessionAnswering([
    () => ({ password_set: true, signed_in: true }),
  ]);

  const outcome = await session.setPassword("fifteen characters");

  expect(calls).toEqual([
    ["PUT", "/api/password", { new_password: "fifteen characters" }],
  ]);
  expect(outcome).toEqual({ ok: true });
  expect(store.get()).toEqual({
    known: true,
    passwordSet: true,
    signedIn: true,
  });
});

test("signing in with the right password signs this browser in", async () => {
  const { session, store, calls } = sessionAnswering([
    () => ({ password_set: true, signed_in: true }),
  ]);

  const outcome = await session.signIn("the right password");

  expect(calls).toEqual([
    ["POST", "/api/session", { password: "the right password" }],
  ]);
  expect(outcome).toEqual({ ok: true });
  expect(store.get()).toMatchObject({ signedIn: true });
});

test("a wrong password is reported as wrong and signs nobody in", async () => {
  const { session, store } = sessionAnswering([
    refusing(401, "wrong_password"),
  ]);
  store.set({ known: true, passwordSet: true, signedIn: false });

  const outcome = await session.signIn("a wrong password");

  expect(outcome).toEqual({ ok: false, problem: "wrong_password" });
  expect(store.get()).toMatchObject({ signedIn: false });
});

test("too many wrong passwords is reported with the wait", async () => {
  const { session } = sessionAnswering([
    refusing(429, "too_many_attempts", 252),
  ]);

  const outcome = await session.signIn("a wrong password");

  expect(outcome).toEqual({
    ok: false,
    problem: "too_many_attempts",
    waitSeconds: 252,
  });
});

test("a refusal the page has no words for is reported as a failure", async () => {
  const { session } = sessionAnswering([refusing(500, "internal_error")]);

  expect(await session.signIn("any password")).toEqual({
    ok: false,
    problem: "failed",
  });
});

test("a core that cannot be reached is reported as unreachable", async () => {
  const { session } = sessionAnswering([
    () => {
      throw new TypeError("Failed to fetch");
    },
  ]);

  expect(await session.setPassword("fifteen characters")).toEqual({
    ok: false,
    problem: "unreachable",
  });
});

test("a password is checked for length by characters, as the core counts them", () => {
  expect(passwordLengthProblem("é".repeat(15))).toBeUndefined();
  expect(passwordLengthProblem("😀".repeat(15))).toBeUndefined();
  expect(passwordLengthProblem("a".repeat(256))).toBeUndefined();
  expect(passwordLengthProblem("nine char")).toEqual({
    problem: "password_too_short",
    length: 9,
  });
  expect(passwordLengthProblem("a".repeat(257))).toEqual({
    problem: "password_too_long",
    length: 257,
  });
});

test("a wait is said in minutes and seconds", () => {
  expect(waitInWords(252)).toBe("4 minutes 12 seconds");
  expect(waitInWords(61)).toBe("1 minute 1 second");
  expect(waitInWords(120)).toBe("2 minutes");
  expect(waitInWords(45)).toBe("45 seconds");
  expect(waitInWords(1)).toBe("1 second");
});
