import { expect, test } from "vitest";
import { createAddedFiles, type Uploads } from "./added-files";
import type { UploadOutcome } from "./jobs";

interface Upload {
  file: File;
  progress: (sent: number) => void;
  signal: AbortSignal;
  end: (outcome: UploadOutcome) => void;
}

function adding() {
  const started: Upload[] = [];
  const removed: string[] = [];
  const uploads: Uploads = {
    upload: (file, progress, signal) =>
      new Promise((end) => started.push({ file, progress, signal, end })),
    removeUpload(id) {
      removed.push(id);
      return Promise.resolve({ ok: true });
    },
  };
  return { started, removed, files: createAddedFiles(uploads, () => 5) };
}

const limits = { megabytes: 100, files: 20, hours: 24 };

const held = (id: string, file: File): UploadOutcome => ({
  ok: true,
  file: { id, name: file.name, size: file.size, added: false },
});
const named = (name: string) => new File(["words"], name);

function sized(name: string, size: number) {
  const file = named(name);
  Object.defineProperty(file, "size", { value: size });
  return file;
}

test("a file shows how much of it has been sent, then that it is held", async () => {
  const { started, files } = adding();
  files.add([named("notes.txt")], limits);
  const [upload] = started;
  expect(files.get()).toMatchObject([
    { name: "notes.txt", size: 5, state: "adding", sent: 0 },
  ]);

  upload?.progress(0.62);
  expect(files.get()).toMatchObject([{ state: "adding", sent: 0.62 }]);

  const settled = files.settled();
  upload?.end(held("a", upload.file));
  await settled;
  expect(files.get()).toMatchObject([{ state: "held", id: "a" }]);
  expect(files.held()).toEqual(["a"]);
});

test("files are sent one at a time, in the order they were added", async () => {
  const { started, files } = adding();
  files.add([named("one"), named("two")], limits);
  expect(started.map(({ file }) => file.name)).toEqual(["one"]);

  started[0]?.end(held("a", started[0].file));
  await expect.poll(() => started.length).toBe(2);
  started[1]?.end(held("b", started[1].file));
  await files.settled();
  expect(files.held()).toEqual(["a", "b"]);
});

test("a file over 100 MB is refused without being sent", () => {
  const { started, files } = adding();
  files.add([sized("film.mov", 100_000_001)], limits);
  expect(started).toEqual([]);
  expect(files.get()).toMatchObject([
    { name: "film.mov", state: "refused", why: "Over 100 MB" },
  ]);
  expect(files.refused()).toBe(true);
});

test("a file of exactly 100 MB is sent", () => {
  const { started, files } = adding();
  files.add([sized("film.mov", 100_000_000)], limits);
  expect(started).toHaveLength(1);
});

test("the twenty-first file is refused, and refused files do not count", () => {
  const { files } = adding();
  files.add(
    [
      sized("film.mov", 100_000_001),
      ...Array.from({ length: 21 }, (_, place) => named(`file ${place}`)),
    ],
    limits,
  );
  expect(
    files
      .get()
      .filter((each) => each.state === "refused")
      .map(({ name, why }) => [name, why]),
  ).toEqual([
    ["film.mov", "Over 100 MB"],
    ["file 20", "More than 20 files"],
  ]);
});

test.each([
  ["file_too_large", "Over 100 MB"],
  ["unreachable", "Could not be added"],
] as const)("an upload that ends with %s is refused", async (problem, why) => {
  const { started, files } = adding();
  files.add([named("notes.txt")], limits);
  started[0]?.end({ ok: false, problem });
  await files.settled();
  expect(files.get()).toMatchObject([{ state: "refused", why }]);
});

test("taking out a held file also takes it out of JamJar", async () => {
  const { started, removed, files } = adding();
  files.add([named("notes.txt")], limits);
  started[0]?.end(held("a", started[0].file));
  await files.settled();
  files.remove(files.get()[0]?.key ?? -1);
  expect(files.get()).toEqual([]);
  expect(removed).toEqual(["a"]);
});

test("taking out a file while it is sent stops the sending", async () => {
  const { started, files } = adding();
  files.add([named("one"), named("two")], limits);
  files.remove(files.get()[0]?.key ?? -1);
  expect(started[0]?.signal.aborted).toBe(true);

  started[0]?.end({ ok: false, problem: "unreachable" });
  await expect.poll(() => started.length).toBe(2);
  expect(files.get()).toMatchObject([{ name: "two", state: "adding" }]);
});

test("a file taken out just as its upload ends is taken out of JamJar", async () => {
  const { started, removed, files } = adding();
  files.add([named("one")], limits);
  files.remove(files.get()[0]?.key ?? -1);
  started[0]?.end(held("a", started[0].file));
  await files.settled();
  expect(files.get()).toEqual([]);
  expect(removed).toEqual(["a"]);
});

test("once sent, the files are forgotten but stay in JamJar", async () => {
  const { started, removed, files } = adding();
  files.add([named("one")], limits);
  started[0]?.end(held("a", started[0].file));
  await files.settled();
  files.forget();
  expect(files.get()).toEqual([]);
  expect(removed).toEqual([]);
});

test("forgetting the files stops every upload", () => {
  const { started, files } = adding();
  files.add([named("one"), named("two")], limits);
  files.forget();
  expect(started.map(({ signal }) => signal.aborted)).toEqual([true]);
  expect(files.get()).toEqual([]);
});

test("a file is measured against the limits that stand when it is added", () => {
  const { started, files } = adding();
  files.add([sized("film.mov", 1_000_000_000)], {
    ...limits,
    megabytes: 1000,
    files: 1,
  });
  expect(started).toHaveLength(1);
  files.add([named("notes.txt")], { ...limits, megabytes: 1000, files: 1 });
  files.add([sized("song.mp3", 1_000_001)], { ...limits, megabytes: 1 });
  expect(files.get().slice(1)).toMatchObject([
    { state: "refused", why: "More than 1 file" },
    { state: "refused", why: "Over 1 MB" },
  ]);
});
