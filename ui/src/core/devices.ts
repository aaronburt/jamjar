import { ApiError, type Api } from "./api";
import { createPasskey, type PasskeyBrowser } from "./passkeys";
import { outcomeOf, type Outcome } from "./session";
import type { Store } from "./store";

export interface Device {
  id: string;
  user_agent: string;
  created_at: string;
  last_used_at: string;
  expires_at: string;
  current: boolean;
}

export interface Passkey {
  id: string;
  name: string;
  created_at: string;
  last_used_at: string | null;
}

export interface DevicesState {
  reading: "reading" | "ready" | "failed";
  devices: Device[];
  passkeys: Passkey[];
  passkeysAvailable: boolean;
}

export const noDevices: DevicesState = {
  reading: "reading",
  devices: [],
  passkeys: [],
  passkeysAvailable: false,
};

export interface Devices {
  load(): Promise<void>;
  clear(): void;
  end(id: string): Promise<Outcome>;
  canAddPasskey(): boolean;
  addPasskey(name: string, password: string): Promise<Outcome>;
  removePasskey(id: string): Promise<Outcome>;
}

export function createDevices(
  api: Api,
  store: Store<DevicesState>,
  browser: PasskeyBrowser,
  onSignedOut: () => void,
): Devices {
  const notice = (error: unknown) => {
    if (error instanceof ApiError && error.code === "not_signed_in") {
      onSignedOut();
    }
  };
  const load = async () => {
    try {
      const [{ sessions }, { available, passkeys }] = await Promise.all([
        api.call<{ sessions: Device[] }>("GET", "/api/sessions"),
        api.call<{ available: boolean; passkeys: Passkey[] }>(
          "GET",
          "/api/passkeys",
        ),
      ]);
      store.set({
        reading: "ready",
        devices: sessions.toSorted(
          (one, other) => Number(other.current) - Number(one.current),
        ),
        passkeys,
        passkeysAvailable: available,
      });
    } catch (error) {
      notice(error);
      store.set({ ...store.get(), reading: "failed" });
    }
  };
  const change = async (call: Promise<unknown>): Promise<Outcome> => {
    try {
      await call;
    } catch (error) {
      notice(error);
      return outcomeOf(error);
    }
    await load();
    return { ok: true };
  };
  return {
    load,
    clear: () => store.set(noDevices),
    end: (id) => change(api.call("DELETE", `/api/sessions/${id}`)),
    canAddPasskey: () => browser.supported(),
    addPasskey: (name, password) =>
      change(createPasskey(api, browser, name, password)),
    removePasskey: (id) => change(api.call("DELETE", `/api/passkeys/${id}`)),
  };
}
