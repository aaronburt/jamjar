export const settingsSections = [
  "models",
  "chats",
  "safety-check",
  "instructions",
  "memory",
  "appearance",
  "sign-in",
] as const;

export type SettingsSection = (typeof settingsSections)[number];

export type Screen =
  | { name: "start" }
  | { name: "jobs" }
  | { name: "settings"; section?: SettingsSection }
  | { name: "job"; id: string; message?: number }
  | { name: "not-found" };

export interface Place {
  path(): string;
  push(path: string): void;
  onBackOrForward(listener: () => void): void;
}

export interface Router {
  screen(): Screen;
  go(path: string): void;
  subscribe(listener: () => void): () => void;
}

export function screenAt(path: string): Screen {
  if (path === "/") {
    return { name: "start" };
  }
  if (path === "/chats") {
    return { name: "jobs" };
  }
  if (path === "/settings") {
    return { name: "settings" };
  }
  const section = settingsSections.find((each) => path === `/settings/${each}`);
  if (section) {
    return { name: "settings", section };
  }
  const job = /^\/chats\/([\w-]+)(?:\/(\d+))?$/.exec(path);
  if (job?.[1]) {
    return job[2] === undefined
      ? { name: "job", id: job[1] }
      : { name: "job", id: job[1], message: Number(job[2]) };
  }
  return { name: "not-found" };
}

export function messageAddress(id: string, message?: number): string {
  return message === undefined ? `/chats/${id}` : `/chats/${id}/${message}`;
}

export function addressOf(screen: Screen): string | undefined {
  switch (screen.name) {
    case "start":
      return "/";
    case "jobs":
      return "/chats";
    case "job":
      return messageAddress(screen.id, screen.message);
    default:
      return undefined;
  }
}

export function createRouter(place: Place): Router {
  let screen = screenAt(place.path());
  const listeners = new Set<() => void>();
  const show = () => {
    screen = screenAt(place.path());
    for (const listener of listeners) {
      listener();
    }
  };
  place.onBackOrForward(show);
  return {
    screen: () => screen,
    go(path) {
      if (path === place.path()) {
        return;
      }
      place.push(path);
      show();
    },
    subscribe(listener) {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
  };
}
