import { ApiError, type Api } from "./api";

export interface PasskeyBrowser {
  supported(): boolean;
  create(options: unknown): Promise<unknown>;
  use(options: unknown): Promise<unknown>;
}

const browserProblems = {
  NotAllowedError: "passkey_cancelled",
  AbortError: "passkey_cancelled",
  InvalidStateError: "passkey_already_added",
  SecurityError: "passkey_wrong_address",
} as const;

const coreProblems = [
  "passkey_refused",
  "passkey_expired",
  "passkeys_unavailable",
] as const;

export type PasskeyProblem =
  | (typeof browserProblems)[keyof typeof browserProblems]
  | (typeof coreProblems)[number]
  | "passkey_failed";

export class PasskeyError extends Error {
  constructor(readonly problem: PasskeyProblem) {
    super(`The browser gave no passkey: ${problem}.`);
  }
}

export function passkeyProblem(error: unknown): PasskeyProblem | undefined {
  if (error instanceof PasskeyError) {
    return error.problem;
  }
  return error instanceof ApiError
    ? coreProblems.find((each) => each === error.code)
    : undefined;
}

async function asked(answer: Promise<unknown>): Promise<unknown> {
  try {
    return await answer;
  } catch (error) {
    const name = error instanceof Error ? error.name : "";
    throw new PasskeyError(
      name in browserProblems
        ? browserProblems[name as keyof typeof browserProblems]
        : "passkey_failed",
    );
  }
}

interface Options {
  publicKey: unknown;
}

export async function signInByPasskey<Answer>(
  api: Api,
  browser: PasskeyBrowser,
): Promise<Answer> {
  const { publicKey } = await api.call<Options>(
    "POST",
    "/api/session/passkey/options",
  );
  const credential = await asked(browser.use(publicKey));
  return api.call("POST", "/api/session/passkey", { credential });
}

export async function createPasskey<Answer>(
  api: Api,
  browser: PasskeyBrowser,
  name: string,
  password: string,
): Promise<Answer> {
  const { publicKey } = await api.call<Options>(
    "POST",
    "/api/passkeys/options",
    { current_password: password },
  );
  const credential = await asked(browser.create(publicKey));
  return api.call("POST", "/api/passkeys", { name, credential });
}

export function passkeyWords(problem: PasskeyProblem): string {
  switch (problem) {
    case "passkey_cancelled":
      return "Your browser stopped before it was finished. Try again when you are ready.";
    case "passkey_already_added":
      return "This device already has a passkey for JamJar.";
    case "passkey_wrong_address":
      return "Passkeys only work at JamJar's public address. Open it there and try again.";
    case "passkey_refused":
      return "That passkey was not accepted. It may have been removed from JamJar. Use your password, or another passkey.";
    case "passkey_expired":
      return "That took longer than 5 minutes. Try again.";
    case "passkeys_unavailable":
      return "Passkeys need an https address with a domain name, or localhost.";
    case "passkey_failed":
      return "Your browser could not use a passkey. Try again, or use another browser.";
  }
}
