import { expect, test } from "vitest";
import { ApiError, type Api } from "./api";
import { noPasskeys } from "./passkeys-stand-in";
import type { PasskeyBrowser } from "./passkeys";
import {
  createSession,
  passwordLengthProblem,
  waitInWords,
  type SessionState,
} from "./session";
import { createStore } from "./store";

function sessionAnswering(
  answers: (() => unknown)[],
  browser: PasskeyBrowser = noPasskeys,
) {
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
  return { calls, store, session: createSession(api, store, browser) };
}

function refusing(status: number, code: string, retryAfterSeconds?: number) {
  return () => {
    throw new ApiError(status, code, retryAfterSeconds);
  };
}

test("loading asks the core whether a password is set and who is signed in", async () => {
  const { session, store, calls } = sessionAnswering([
    () => ({ password_set: true, signed_in: false, passkey_set: false }),
  ]);

  await session.load();

  expect(calls).toEqual([["GET", "/api/session"]]);
  expect(store.get()).toEqual({
    known: true,
    passwordSet: true,
    signedIn: false,
    passkeySet: false,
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
    () => ({ password_set: true, signed_in: false, passkey_set: false }),
  ]);
  store.set({
    known: true,
    passwordSet: true,
    signedIn: true,
    passkeySet: false,
  });

  await session.check();
  expect(store.get()).toMatchObject({ known: true, signedIn: true });

  await session.check();
  expect(store.get()).toMatchObject({ known: true, signedIn: false });
});

test("setting the first password signs this browser in", async () => {
  const { session, store, calls } = sessionAnswering([
    () => ({ password_set: true, signed_in: true, passkey_set: false }),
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
    passkeySet: false,
  });
});

test("signing in with the right password signs this browser in", async () => {
  const { session, store, calls } = sessionAnswering([
    () => ({ password_set: true, signed_in: true, passkey_set: false }),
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
  store.set({
    known: true,
    passwordSet: true,
    signedIn: false,
    passkeySet: false,
  });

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
  expect(passwordLengthProblem("é".repeat(15), 15)).toBeUndefined();
  expect(passwordLengthProblem("😀".repeat(15), 15)).toBeUndefined();
  expect(passwordLengthProblem("a".repeat(256), 15)).toBeUndefined();
  expect(passwordLengthProblem("nine char", 15)).toEqual({
    problem: "password_too_short",
    length: 9,
  });
  expect(passwordLengthProblem("a".repeat(257), 15)).toEqual({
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

const signedInAnswer = () => ({
  password_set: true,
  signed_in: true,
  passkey_set: true,
});

test("a passkey signs in with what the browser made of the core's request", async () => {
  const { session, store, calls } = sessionAnswering(
    [() => ({ publicKey: "request" }), signedInAnswer],
    { ...noPasskeys, use: async (options) => ({ answerTo: options }) },
  );

  expect(await session.signInWithPasskey()).toEqual({ ok: true });

  expect(calls).toEqual([
    ["POST", "/api/session/passkey/options"],
    ["POST", "/api/session/passkey", { credential: { answerTo: "request" } }],
  ]);
  expect(store.get()).toMatchObject({ signedIn: true, passkeySet: true });
});

test.each([
  ["NotAllowedError", "passkey_cancelled"],
  ["SecurityError", "passkey_wrong_address"],
  ["SomethingElse", "passkey_failed"],
])("a browser that stops with %s is %s", async (name, problem) => {
  const { session } = sessionAnswering([() => ({ publicKey: "request" })], {
    ...noPasskeys,
    use: () => Promise.reject(new DOMException("stopped", name)),
  });

  expect(await session.signInWithPasskey()).toEqual({ ok: false, problem });
});

test("a passkey the core refuses is said so", async () => {
  const { session } = sessionAnswering(
    [() => ({ publicKey: "request" }), refusing(401, "passkey_refused")],
    { ...noPasskeys, use: async () => "answer" },
  );

  expect(await session.signInWithPasskey()).toEqual({
    ok: false,
    problem: "passkey_refused",
  });
});

test("signing out asks the core and then shows who is signed in", async () => {
  const { session, store, calls } = sessionAnswering([
    () => undefined,
    () => ({ password_set: true, signed_in: false, passkey_set: true }),
  ]);

  expect(await session.signOut()).toEqual({ ok: true });

  expect(calls[0]).toEqual(["DELETE", "/api/session"]);
  expect(store.get()).toMatchObject({ signedIn: false, passkeySet: true });
});

test("changing the password sends both and keeps this device signed in", async () => {
  const { session, store, calls } = sessionAnswering([
    () => ({ password_set: true, signed_in: true, passkey_set: false }),
  ]);

  expect(await session.changePassword("old one", "a few new words")).toEqual({
    ok: true,
  });

  expect(calls).toEqual([
    [
      "PUT",
      "/api/password",
      { current_password: "old one", new_password: "a few new words" },
    ],
  ]);
  expect(store.get()).toEqual({
    known: true,
    passwordSet: true,
    signedIn: true,
    passkeySet: false,
  });
});
