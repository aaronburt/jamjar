import {
  createAddedFiles,
  type AddedFiles,
  type FileLimits,
  type HeldFile,
  type Uploads,
} from "./added-files";
import { createStore } from "./store";

export interface DraftPlace {
  read(chat: string): string | null;
  write(chat: string, draft: string): void;
  remove(chat: string): void;
}

interface Written {
  text: string;
  sending: boolean;
}

export interface Draft {
  get(): Written;
  subscribe(listener: () => void): () => void;
  write(text: string): void;
  files: AddedFiles;
  send(
    by: (message: string, files: string[]) => Promise<string | undefined>,
  ): Promise<string | undefined>;
}

export interface Drafts {
  open(chat: string, limits: FileLimits | undefined): Draft;
  drop(chats: Iterable<string>): void;
}

export const homeDraft = "home";

interface Kept {
  text: string;
  files: HeldFile[];
}

function parse(kept: string | null): Kept {
  return kept === null ? { text: "", files: [] } : (JSON.parse(kept) as Kept);
}

export function createDrafts(
  uploads: Uploads,
  place: DraftPlace,
  now: () => number,
): Drafts {
  const drafts = new Map<
    string,
    { draft: Draft; restore(limits: FileLimits | undefined): void }
  >();

  const create = (chat: string) => {
    const store = createStore<Written>({ text: "", sending: false });
    const files = createAddedFiles(uploads, now);

    const keep = () => {
      const { text } = store.get();
      const held = files.get().flatMap((each) =>
        each.state === "held"
          ? [
              {
                id: each.id,
                name: each.name,
                size: each.size,
                since: each.since,
              },
            ]
          : [],
      );
      if (text === "" && held.length === 0) {
        place.remove(chat);
      } else {
        place.write(chat, JSON.stringify({ text, files: held }));
      }
    };
    files.subscribe(keep);

    const write = (text: string) => {
      store.set({ ...store.get(), text });
      keep();
    };

    const draft: Draft = {
      get: store.get,
      subscribe: store.subscribe,
      write,
      files,
      async send(by) {
        const { text } = store.get();
        store.set({ text, sending: true });
        await files.settled();
        const refused = files.refused()
          ? "Take out the files that could not be added, then send."
          : await by(text, files.held());
        store.set({ ...store.get(), sending: false });
        if (refused === undefined) {
          write("");
          files.forget();
        }
        return refused;
      },
    };
    return {
      draft,
      restore(limits: FileLimits | undefined) {
        const busy =
          store.get().sending ||
          files.get().some(({ state }) => state !== "held");
        if (busy) {
          return;
        }
        const kept = parse(place.read(chat));
        store.set({ text: kept.text, sending: false });
        files.restore(kept.files, limits);
      },
    };
  };

  return {
    open(chat, limits) {
      const opened = drafts.get(chat) ?? create(chat);
      drafts.set(chat, opened);
      opened.restore(limits);
      return opened.draft;
    },
    drop(chats) {
      for (const chat of chats) {
        drafts.get(chat)?.draft.files.forget();
        drafts.delete(chat);
        place.remove(chat);
      }
    },
  };
}
