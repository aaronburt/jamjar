export type Screen =
  | { name: "start" }
  | { name: "jobs" }
  | { name: "settings" }
  | { name: "devices" }
  | { name: "job"; id: number }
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
  if (path === "/settings/devices") {
    return { name: "devices" };
  }
  const job = /^\/chats\/([1-9]\d*)$/.exec(path);
  if (job) {
    return { name: "job", id: Number(job[1]) };
  }
  return { name: "not-found" };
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
