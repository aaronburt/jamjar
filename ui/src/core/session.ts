import { ApiError, type Api } from "./api";
import {
  passkeyProblem,
  signInByPasskey,
  type PasskeyBrowser,
  type PasskeyProblem,
} from "./passkeys";
import type { Store } from "./store";

export const startingPasswordLength = 15;
export const maxPasswordLength = 256;

export type SessionState =
  | { known: false; unreachable?: true }
  | {
      known: true;
      passwordSet: boolean;
      signedIn: boolean;
      passkeySet: boolean;
    };

export type Outcome =
  | { ok: true }
  | { ok: false; problem: "wrong_password" | "failed" | "unreachable" }
  | { ok: false; problem: PasskeyProblem }
  | { ok: false; problem: "too_many_attempts"; waitSeconds: number }
  | {
      ok: false;
      problem: "password_too_short" | "password_too_long";
    };

export type Refusal = Exclude<Outcome, { ok: true }>;

interface SessionAnswer {
  password_set: boolean;
  signed_in: boolean;
  passkey_set: boolean;
}

export interface Session {
  load(): Promise<void>;
  check(): Promise<void>;
  setPassword(password: string): Promise<Outcome>;
  changePassword(current: string, chosen: string): Promise<Outcome>;
  signIn(password: string): Promise<Outcome>;
  canUsePasskeys(): boolean;
  signInWithPasskey(): Promise<Outcome>;
  signOut(): Promise<Outcome>;
}

export function outcomeOf(error: unknown): Outcome {
  const passkey = passkeyProblem(error);
  if (passkey) {
    return { ok: false, problem: passkey };
  }
  if (!(error instanceof ApiError)) {
    return { ok: false, problem: "unreachable" };
  }
  switch (error.code) {
    case "wrong_password":
    case "password_too_short":
    case "password_too_long":
      return { ok: false, problem: error.code };
    case "too_many_attempts":
      if (error.retryAfterSeconds !== undefined) {
        return {
          ok: false,
          problem: "too_many_attempts",
          waitSeconds: error.retryAfterSeconds,
        };
      }
  }
  return { ok: false, problem: "failed" };
}

export function createSession(
  api: Api,
  store: Store<SessionState>,
  browser: PasskeyBrowser,
): Session {
  const keep = (answer: SessionAnswer) =>
    store.set({
      known: true,
      passwordSet: answer.password_set,
      signedIn: answer.signed_in,
      passkeySet: answer.passkey_set,
    });
  const attempt = async (call: Promise<SessionAnswer>): Promise<Outcome> => {
    try {
      keep(await call);
    } catch (error) {
      return outcomeOf(error);
    }
    return { ok: true };
  };
  return {
    async load() {
      try {
        keep(await api.call<SessionAnswer>("GET", "/api/session"));
      } catch {
        store.set({ known: false, unreachable: true });
      }
    },
    async check() {
      try {
        keep(await api.call<SessionAnswer>("GET", "/api/session"));
      } catch (error) {
        if (error instanceof ApiError) {
          throw error;
        }
      }
    },
    setPassword: (password) =>
      attempt(api.call("PUT", "/api/password", { new_password: password })),
    changePassword: (current, chosen) =>
      attempt(
        api.call("PUT", "/api/password", {
          current_password: current,
          new_password: chosen,
        }),
      ),
    signIn: (password) =>
      attempt(api.call("POST", "/api/session", { password })),
    canUsePasskeys: () => browser.supported(),
    signInWithPasskey: () => attempt(signInByPasskey(api, browser)),
    async signOut() {
      try {
        await api.call("DELETE", "/api/session");
        keep(await api.call<SessionAnswer>("GET", "/api/session"));
      } catch (error) {
        return outcomeOf(error);
      }
      return { ok: true };
    },
  };
}

export function passwordLengthProblem(
  password: string,
  shortest: number,
):
  | { problem: "password_too_short" | "password_too_long"; length: number }
  | undefined {
  const length = [...password].length;
  if (length < shortest) {
    return { problem: "password_too_short", length };
  }
  if (length > maxPasswordLength) {
    return { problem: "password_too_long", length };
  }
  return undefined;
}

function counted(count: number, unit: string): string {
  return `${count} ${unit}${count === 1 ? "" : "s"}`;
}

export function waitInWords(seconds: number): string {
  const minutes = Math.floor(seconds / 60);
  const rest = seconds % 60;
  return [
    minutes > 0 ? counted(minutes, "minute") : "",
    rest > 0 || minutes === 0 ? counted(rest, "second") : "",
  ]
    .filter(Boolean)
    .join(" ");
}
