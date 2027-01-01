import { expect, test } from "vitest";
import { createTheme, type ThemeChoice } from "./theme";

function themeWith(saved: string | null) {
  const shown: ThemeChoice[] = [];
  const written: ThemeChoice[] = [];
  const theme = createTheme({
    read: () => saved,
    write: (choice) => written.push(choice),
    show: (choice) => shown.push(choice),
  });
  return { theme, shown, written };
}

test.each([
  [null, "device"],
  ["purple", "device"],
  ["dark", "dark"],
])("a saved theme of %s opens the page as %s", (saved, opened) => {
  const { theme, shown, written } = themeWith(saved);

  expect(theme.get()).toBe(opened);
  expect(shown).toEqual([opened]);
  expect(written).toEqual([]);
});

test("a chosen theme is shown and remembered at once", () => {
  const { theme, shown, written } = themeWith(null);
  let told = 0;
  const leave = theme.subscribe(() => told++);

  theme.choose("light");
  leave();
  theme.choose("device");

  expect(shown).toEqual(["device", "light", "device"]);
  expect(written).toEqual(["light", "device"]);
  expect(told).toBe(1);
});
