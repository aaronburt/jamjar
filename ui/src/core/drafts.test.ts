import { expect, test } from "vitest";
import type { Uploads } from "./added-files";
import { createDrafts } from "./drafts";
import type { UploadOutcome } from "./jobs";

const limits = { megabytes: 100, files: 20, hours: 24 };
const hour = 3_600_000;

function device() {
  const kept = new Map<string, string>();
  const ends: ((outcome: UploadOutcome) => void)[] = [];
  const stopped: AbortSignal[] = [];
  const clock = { now: 0 };
  const uploads: Uploads = {
    upload: (_file, _progress, signal) =>
      new Promise((end) => {
        stopped.push(signal);
        ends.push(end);
      }),
    removeUpload: () => Promise.resolve({ ok: true }),
  };
  const openPage = () =>
    createDrafts(
      uploads,
      {
        read: (chat) => kept.get(chat) ?? null,
        write: (chat, draft) => kept.set(chat, draft),
        remove: (chat) => kept.delete(chat),
      },
      () => clock.now,
    );
  const finish = (id: string) =>
    ends.shift()?.({
      ok: true,
      file: { id, name: "notes.txt", size: 5, added: false },
    });
  return { kept, clock, stopped, openPage, finish };
}

const notes = () => new File(["words"], "notes.txt");

test("each chat gets its own words back, also after the page is opened again", () => {
  const { openPage } = device();
  const page = openPage();
  page.open("a", limits).write("For a");
  page.open("home", limits).write("For a new chat");

  expect(page.open("a", limits).get().text).toBe("For a");
  expect(page.open("b", limits).get().text).toBe("");
  const again = openPage();
  expect(again.open("a", limits).get().text).toBe("For a");
  expect(again.open("home", limits).get().text).toBe("For a new chat");
});

test("nothing is kept once the words are cleared or sent", async () => {
  const { kept, openPage } = device();
  const draft = openPage().open("a", limits);
  draft.write("Hello");
  draft.write("");
  expect(kept.size).toBe(0);

  draft.write("Hello");
  const sent: unknown[] = [];
  await draft.send((message, files) => {
    sent.push(message, files);
    return Promise.resolve(undefined);
  });
  expect(sent).toEqual(["Hello", []]);
  expect(draft.get()).toEqual({ text: "", sending: false });
  expect(kept.size).toBe(0);
});

test("a message that could not be sent stays", async () => {
  const { openPage } = device();
  const draft = openPage().open("a", limits);
  draft.write("Hello");
  expect(await draft.send(() => Promise.resolve("No."))).toBe("No.");
  expect(draft.get()).toEqual({ text: "Hello", sending: false });
  expect(openPage().open("a", limits).get().text).toBe("Hello");
});

test("a file goes on being added in another chat, and is kept once JamJar holds it", async () => {
  const { stopped, openPage, finish } = device();
  const page = openPage();
  const draft = page.open("a", limits);
  draft.files.add([notes()], limits);
  page.open("b", limits);
  expect(stopped[0]?.aborted).toBe(false);
  expect(page.open("a", limits).files.get()).toMatchObject([
    { state: "adding" },
  ]);

  finish("one");
  await draft.files.settled();
  expect(openPage().open("a", limits).files.get()).toMatchObject([
    { state: "held", id: "one", name: "notes.txt", size: 5 },
  ]);
});

test("a file that JamJar has cleared since says so", async () => {
  const { clock, openPage, finish } = device();
  const draft = openPage().open("a", limits);
  draft.files.add([notes()], limits);
  finish("one");
  await draft.files.settled();

  clock.now = 24 * hour - 1;
  expect(openPage().open("a", limits).files.held()).toEqual(["one"]);
  clock.now = 24 * hour;
  expect(openPage().open("a", limits).files.get()).toMatchObject([
    { state: "refused", why: "Only kept for 24 hours. Add it again." },
  ]);
});

test("what was sent from another tab is gone here too", () => {
  const { openPage } = device();
  const here = openPage();
  here.open("a", limits).write("Hello");
  openPage().open("a", limits).write("");
  expect(here.open("a", limits).get().text).toBe("");
});

test("a deleted chat's words and uploads are dropped", () => {
  const { kept, stopped, openPage } = device();
  const page = openPage();
  const draft = page.open("a", limits);
  draft.write("Hello");
  draft.files.add([notes()], limits);
  page.drop(["a", "never opened"]);
  expect(kept.size).toBe(0);
  expect(stopped[0]?.aborted).toBe(true);
  expect(page.open("a", limits).get().text).toBe("");
});
