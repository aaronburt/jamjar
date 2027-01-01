import { expect, test } from "vitest";
import { createStore } from "./store";

test("a store holds its state and tells listeners when it changes", () => {
  const store = createStore({ count: 0 });
  const seen: number[] = [];
  store.subscribe(() => seen.push(store.get().count));

  store.set({ count: 1 });

  expect(store.get()).toEqual({ count: 1 });
  expect(seen).toEqual([1]);
});

test("a listener that has unsubscribed hears nothing more", () => {
  const store = createStore({ count: 0 });
  let heard = 0;
  const unsubscribe = store.subscribe(() => heard++);

  unsubscribe();
  store.set({ count: 1 });

  expect(heard).toBe(0);
});
