import { readFileSync } from "node:fs";
import { join } from "node:path";
import { expect, test } from "vitest";

type Colours = Record<string, string>;

const jams = [
  "raspberry",
  "apricot",
  "greengage",
  "blackcurrant",
  "blueberry",
];

function coloursAfter(selector: string): Colours {
  const styles = readFileSync(join(import.meta.dirname, "colors.css"), "utf8");
  const start = styles.indexOf(`${selector} {`);
  if (start < 0) {
    throw new Error(`colors.css has no rule for ${selector}.`);
  }
  const rule = styles.slice(start, styles.indexOf("}", start));
  return Object.fromEntries(
    [...rule.matchAll(/--([\w-]+):\s*([^;]+);/g)].map((found) => [
      found[1],
      found[2],
    ]),
  );
}

function channels(colours: Colours, name: string): number[] {
  const value = colours[name];
  if (!value || !/^#[0-9a-f]{6}$/.test(value)) {
    throw new Error(`The colour ${name} is missing or not a plain colour.`);
  }
  return [1, 3, 5].map((at) => parseInt(value.slice(at, at + 2), 16) / 255);
}

function shaded(colours: Colours, name: string): number[] {
  const shade = /^rgba\(0, 0, 0, ([\d.]+)\)$/.exec(colours["jam-shade"] ?? "");
  if (!shade) {
    throw new Error("The colour jam-shade is not a see-through black.");
  }
  return channels(colours, name).map(
    (channel) => channel * (1 - Number(shade[1])),
  );
}

function luminance(colour: number[]): number {
  const [red = 0, green = 0, blue = 0] = colour.map((channel) =>
    channel <= 0.04045 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4,
  );
  return 0.2126 * red + 0.7152 * green + 0.0722 * blue;
}

function contrast(one: number[], other: number[]): number {
  const [dark = 0, light = 0] = [luminance(one), luminance(other)].toSorted(
    (a, b) => a - b,
  );
  return (light + 0.05) / (dark + 0.05);
}

const pairs: [front: string, back: string, needed: number][] = [
  ["ink", "page", 4.5],
  ["ink", "surface", 4.5],
  ["ink", "surface-hover", 4.5],
  ["ink", "danger-tint", 4.5],
  ["ink-muted", "page", 4.5],
  ["ink-muted", "surface", 4.5],
  ["ink-muted", "surface-hover", 4.5],
  ["on-ink", "ink", 4.5],
  ["on-ink", "ink-hover", 4.5],
  ["outline", "page", 3],
  ["outline", "surface", 3],
  ...[1, 2, 3, 4, 5].map((series): [string, string, number] => [
    `chart-${series}`,
    "page",
    3,
  ]),
  ["danger", "page", 4.5],
  ["danger", "surface", 4.5],
  ["danger", "surface-hover", 4.5],
  ["danger", "danger-tint", 4.5],
  ...jams.flatMap((jam): [string, string, number][] => [
    [`jam-${jam}`, "page", 3],
    [`jam-${jam}`, "surface", 3],
    [`jam-${jam}`, "surface-hover", 3],
    ["on-jam", `jam-${jam}`, 3],
    ["on-jam", `jam-${jam}-solid`, 4.5],
    [`jam-${jam}-solid`, "page", 3],
    ["ink", `jam-${jam}-tint`, 4.5],
    ["ink-muted", `jam-${jam}-tint`, 4.5],
  ]),
];

const themes = {
  light: coloursAfter(":root"),
  dark: coloursAfter('[data-theme="dark"]'),
};

for (const [theme, colours] of Object.entries(themes)) {
  test.each(pairs)(
    `in the ${theme} theme %s stands out on %s by at least %d to 1`,
    (front, back, needed) => {
      expect(
        contrast(channels(colours, front), channels(colours, back)),
      ).toBeGreaterThanOrEqual(needed);
    },
  );

  test.each(jams)(
    `in the ${theme} theme text stands out on the shaded %s block`,
    (jam) => {
      expect(
        contrast(
          channels(colours, "on-jam"),
          shaded(colours, `jam-${jam}-solid`),
        ),
      ).toBeGreaterThanOrEqual(4.5);
    },
  );
}

test("the dark theme is the same whether the device or the owner chose it", () => {
  expect(coloursAfter(':root:not([data-theme="light"])')).toEqual(themes.dark);
});
