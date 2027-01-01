import { expect, test } from "vitest";
import { ApiError, type Api } from "./api";
import { createDevices, noDevices, type Device } from "./devices";
import { noPasskeys } from "./passkeys-stand-in";
import { createStore } from "./store";

const device = (id: string, current: boolean): Device => ({
  id,
  user_agent: "",
  created_at: "2027-01-01T09:00:00Z",
  last_used_at: "2027-01-01T09:00:00Z",
  expires_at: "2027-01-02T09:00:00Z",
  current,
});

function devicesWith(refuse: Record<string, ApiError> = {}) {
  const calls: unknown[][] = [];
  const answers: Record<string, unknown> = {
    "GET /api/sessions": {
      sessions: [device("phone", false), device("pc", true)],
    },
    "GET /api/passkeys": { available: true, passkeys: [] },
    "POST /api/passkeys/options": { publicKey: "request" },
  };
  const api: Api = {
    call: async (method, address, body) => {
      const call = `${method} ${address}`;
      calls.push(body === undefined ? [call] : [call, body]);
      if (refuse[call]) {
        throw refuse[call];
      }
      return answers[call] as never;
    },
  };
  let signedOut = 0;
  const store = createStore(noDevices);
  const devices = createDevices(
    api,
    store,
    { ...noPasskeys, create: async (options) => ({ madeFrom: options }) },
    () => signedOut++,
  );
  return { devices, store, calls, signedOut: () => signedOut };
}

test("this device comes first in the list", async () => {
  const { devices, store } = devicesWith();

  await devices.load();

  expect(store.get()).toMatchObject({
    reading: "ready",
    passkeysAvailable: true,
    devices: [{ id: "pc" }, { id: "phone" }],
  });
});

test("ending a session asks the core, then reads the list again", async () => {
  const { devices, calls } = devicesWith();

  expect(await devices.end("phone")).toEqual({ ok: true });

  expect(calls).toEqual([
    ["DELETE /api/sessions/phone"],
    ["GET /api/sessions"],
    ["GET /api/passkeys"],
  ]);
});

test("a passkey is added with its name and the password", async () => {
  const { devices, calls } = devicesWith();

  expect(await devices.addPasskey("Laptop", "a password")).toEqual({
    ok: true,
  });

  expect(calls.slice(0, 2)).toEqual([
    ["POST /api/passkeys/options", { current_password: "a password" }],
    [
      "POST /api/passkeys",
      { name: "Laptop", credential: { madeFrom: "request" } },
    ],
  ]);
});

test("a wrong password adds nothing", async () => {
  const { devices, calls } = devicesWith({
    "POST /api/passkeys/options": new ApiError(401, "wrong_password"),
  });

  expect(await devices.addPasskey("Laptop", "wrong")).toEqual({
    ok: false,
    problem: "wrong_password",
  });
  expect(calls).toHaveLength(1);
});

test("a session that has ended is noticed, and a failed reading is said", async () => {
  const { devices, store, signedOut } = devicesWith({
    "GET /api/sessions": new ApiError(401, "not_signed_in"),
  });

  await devices.load();

  expect(signedOut()).toBe(1);
  expect(store.get().reading).toBe("failed");
});
