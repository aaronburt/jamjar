import type { Jobs } from "./jobs";
import { createStore } from "./store";

export type Uploads = Pick<Jobs, "upload" | "removeUpload">;

interface Chosen {
  key: number;
  name: string;
  size: number;
}

export type ChosenFile = Chosen &
  (
    | { state: "adding"; sent: number }
    | { state: "held"; id: string }
    | { state: "refused"; why: string }
  );

export interface AddedFiles {
  get(): ChosenFile[];
  subscribe(listener: () => void): () => void;
  add(files: File[]): void;
  remove(key: number): void;
  settled(): Promise<void>;
  held(): string[];
  refused(): boolean;
  forget(): void;
  leave(): void;
}

const largest = 100_000_000;
const mostFiles = 20;
const tooLarge = "Over 100 MB";

export function createAddedFiles(uploads: Uploads): AddedFiles {
  const store = createStore<ChosenFile[]>([]);
  const stops = new Map<number, AbortController>();
  let nextKey = 0;
  let sending = Promise.resolve();

  const change = (chosen: Chosen, state: object) =>
    store.set(
      store
        .get()
        .map((each) =>
          each.key === chosen.key
            ? ({ ...chosen, ...state } as ChosenFile)
            : each,
        ),
    );

  const send = async (chosen: Chosen, file: File, stop: AbortController) => {
    if (stop.signal.aborted) {
      return;
    }
    const outcome = await uploads.upload(
      file,
      (sent) => change(chosen, { state: "adding", sent }),
      stop.signal,
    );
    stops.delete(chosen.key);
    if (stop.signal.aborted) {
      if (outcome.ok) {
        await uploads.removeUpload(outcome.file.id);
      }
      return;
    }
    change(
      chosen,
      outcome.ok
        ? { state: "held", id: outcome.file.id }
        : {
            state: "refused",
            why:
              outcome.problem === "file_too_large"
                ? tooLarge
                : "Could not be added",
          },
    );
  };

  const add = (file: File) => {
    const chosen = { key: nextKey++, name: file.name, size: file.size };
    const taken = store.get();
    const refuse = (why: string) =>
      store.set([...taken, { ...chosen, state: "refused", why }]);
    if (file.size > largest) {
      refuse(tooLarge);
      return;
    }
    if (taken.filter((each) => each.state !== "refused").length >= mostFiles) {
      refuse(`More than ${mostFiles} files`);
      return;
    }
    const stop = new AbortController();
    stops.set(chosen.key, stop);
    store.set([...taken, { ...chosen, state: "adding", sent: 0 }]);
    sending =
      stops.size === 1
        ? send(chosen, file, stop)
        : sending.then(() => send(chosen, file, stop));
  };

  const stopAll = () => {
    for (const stop of stops.values()) {
      stop.abort();
    }
    stops.clear();
    store.set([]);
  };

  return {
    get: store.get,
    subscribe: store.subscribe,
    add: (files) => files.forEach(add),
    remove(key) {
      const taken = store.get().find((each) => each.key === key);
      stops.get(key)?.abort();
      stops.delete(key);
      store.set(store.get().filter((each) => each.key !== key));
      if (taken?.state === "held") {
        void uploads.removeUpload(taken.id);
      }
    },
    settled: () => sending,
    held: () =>
      store.get().flatMap((each) => (each.state === "held" ? [each.id] : [])),
    refused: () => store.get().some((each) => each.state === "refused"),
    forget: () => store.set([]),
    leave: stopAll,
  };
}
