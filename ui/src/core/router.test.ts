import { expect, test } from "vitest";
import { addressOf, createRouter, screenAt, type Place } from "./router";

function fakePlace(path: string) {
  const entries = [path];
  let listener: (() => void) | undefined;
  const place: Place = {
    path: () => entries[entries.length - 1] ?? "/",
    push: (next) => entries.push(next),
    onBackOrForward: (heard) => {
      listener = heard;
    },
  };
  return {
    place,
    entries,
    back: () => {
      entries.pop();
      listener?.();
    },
  };
}

test("each address has its screen and any other address has the not-found screen", () => {
  expect(screenAt("/")).toEqual({ name: "start" });
  expect(screenAt("/nowhere")).toEqual({ name: "not-found" });
  expect(screenAt("//")).toEqual({ name: "not-found" });
  expect(screenAt("/chats")).toEqual({ name: "jobs" });
  expect(screenAt("/settings")).toEqual({ name: "settings" });
  expect(screenAt("/settings/safety-check")).toEqual({
    name: "settings",
    section: "safety-check",
  });
  expect(screenAt("/settings/devices")).toEqual({ name: "not-found" });
  expect(screenAt("/chats/01a2d04f-3441-70d0-b29f-5b432471c6ff")).toEqual({
    name: "job",
    id: "01a2d04f-3441-70d0-b29f-5b432471c6ff",
  });
  expect(screenAt("/chats/01a2/7")).toEqual({
    name: "job",
    id: "01a2",
    message: 7,
  });
  for (const path of [
    "/chats/",
    "/chats/a%2Fb",
    "/chats/1/two",
    "/chats/1/2/3",
  ]) {
    expect(screenAt(path)).toEqual({ name: "not-found" });
  }
});

test("going to an address adds it to the browser's history and tells listeners", () => {
  const { place, entries } = fakePlace("/");
  const router = createRouter(place);
  const seen: string[] = [];
  router.subscribe(() => seen.push(router.screen().name));

  router.go("/nowhere");

  expect(entries).toEqual(["/", "/nowhere"]);
  expect(seen).toEqual(["not-found"]);
});

test("going to the address already shown adds nothing to the history", () => {
  const { place, entries } = fakePlace("/");
  const router = createRouter(place);

  router.go("/");

  expect(entries).toEqual(["/"]);
});

test("the back button shows the earlier screen", () => {
  const { place, back } = fakePlace("/");
  const router = createRouter(place);
  router.go("/nowhere");

  back();

  expect(router.screen()).toEqual({ name: "start" });
});

test("a listener that has unsubscribed hears nothing more", () => {
  const { place } = fakePlace("/");
  const router = createRouter(place);
  let heard = 0;
  const unsubscribe = router.subscribe(() => heard++);

  unsubscribe();
  router.go("/nowhere");

  expect(heard).toBe(0);
});

test.each(["/", "/chats", "/chats/01a2", "/chats/01a2/7"])(
  "the screen at %s can be gone back to from Settings",
  (path) => {
    expect(addressOf(screenAt(path))).toBe(path);
  },
);

test.each(["/settings", "/settings/chats", "/nowhere"])(
  "%s is not a place to go back to",
  (path) => {
    expect(addressOf(screenAt(path))).toBeUndefined();
  },
);
