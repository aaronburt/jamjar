export const chartLanguage = "language-chart";
export const mostSeries = 5;
const mostBars = 60;
const mostPoints = 400;

export type ChartType = "bar" | "line" | "pie";

export interface ChartSeries {
  name: string;
  values: (number | null)[];
}

export interface Chart {
  type: ChartType;
  title: string;
  unit: string;
  labels: string[];
  series: ChartSeries[];
}

const isObject = (value: unknown): value is Record<string, unknown> =>
  typeof value === "object" && value !== null && !Array.isArray(value);

const words = (value: unknown) =>
  typeof value === "string" ? value.trim() : "";

const fits = (each: unknown): each is number | null =>
  each === null || (typeof each === "number" && Number.isFinite(each));

function readSeries(value: unknown, points: number): ChartSeries | undefined {
  if (!isObject(value) || !Array.isArray(value.values)) {
    return undefined;
  }
  const values: unknown[] = value.values;
  return values.length === points && values.every(fits)
    ? { name: words(value.name), values }
    : undefined;
}

function parsed(text: string): unknown {
  try {
    return JSON.parse(text);
  } catch {
    return undefined;
  }
}

export function readChart(text: string): Chart | undefined {
  const written = parsed(text);
  if (
    !isObject(written) ||
    !Array.isArray(written.labels) ||
    !Array.isArray(written.series) ||
    !(["bar", "line", "pie"] as unknown[]).includes(written.type)
  ) {
    return undefined;
  }
  const labels = written.labels.map(String);
  const series = written.series.flatMap(
    (each) => readSeries(each, labels.length) ?? [],
  );
  const values = series.flatMap((each) => each.values);
  if (
    series.length !== written.series.length ||
    series.length > mostSeries ||
    values.every((value) => value === null)
  ) {
    return undefined;
  }
  let type = written.type as ChartType;
  if (type === "pie") {
    const total = values.reduce<number>((sum, value) => sum + (value ?? 0), 0);
    if (
      series.length > 1 ||
      total <= 0 ||
      values.some((value) => value === null || value < 0)
    ) {
      return undefined;
    }
  }
  if (
    (type === "pie" && labels.length > mostSeries) ||
    (type === "line" && labels.length === 1)
  ) {
    type = "bar";
  }
  if (labels.length > (type === "line" ? mostPoints : mostBars)) {
    return undefined;
  }
  return {
    type,
    title: words(written.title) || "Chart",
    unit: words(written.unit),
    labels,
    series,
  };
}

const currencies = "£$€¥₹";

export const isSymbol = (unit: string) =>
  unit === "%" || (unit.length === 1 && currencies.includes(unit));

function digits(size: number, money: boolean): Intl.NumberFormatOptions {
  if (money && size >= 0.01) {
    const pence = Number.isInteger(Number(size.toFixed(2))) ? 0 : 2;
    return { minimumFractionDigits: pence, maximumFractionDigits: pence };
  }
  return size > 0 && size < 1
    ? { maximumSignificantDigits: 3 }
    : { maximumFractionDigits: 2 };
}

export function chartValue(value: number | null, unit: string): string {
  if (value === null) {
    return "None given";
  }
  const size = Math.abs(value);
  const money = unit !== "%" && isSymbol(unit);
  const number = size.toLocaleString("en-GB", digits(size, money));
  const sign = value < 0 ? "−" : "";
  if (money) {
    return `${sign}${unit}${number}`;
  }
  return `${sign}${number}${unit && unit !== "%" ? " " : ""}${unit}`;
}

export interface ValueAxis {
  from: number;
  to: number;
  marks: number[];
}

const tidy = (value: number) => Number(value.toPrecision(12));

function roundStep(least: number): number {
  const power = 10 ** Math.floor(Math.log10(least));
  const step = [1, 2, 5, 10].find((each) => each * power >= least * 0.999);
  return (step ?? 10) * power;
}

export function valueAxis(values: number[]): ValueAxis {
  let low = Math.min(...values);
  let high = Math.max(...values);
  if (low === high) {
    const room = Math.abs(low) >= 10 ? Math.abs(low) / 10 : 1;
    low -= room;
    high += room;
  } else if (low > 0 && low <= high / 2) {
    low = 0;
  }
  const step = roundStep((high - low) / 4);
  const first = Math.floor(tidy(low / step));
  const last = Math.ceil(tidy(high / step));
  const marks = Array.from({ length: last - first + 1 }, (_, place) =>
    tidy((first + place) * step),
  );
  return { from: marks[0] ?? low, to: marks.at(-1) ?? high, marks };
}

const letterWidth = 9;
const markGap = 24;

export function marksFor(labels: string[], room: number): number[] {
  const longest = Math.max(...labels.map((label) => label.length));
  const fitting = Math.floor(room / (longest * letterWidth + markGap));
  const gaps = Math.min(6, Math.max(2, fitting) - 1);
  const step = Math.ceil((labels.length - 1) / gaps);
  return labels.flatMap((_, place) => (place % step === 0 ? [place] : []));
}
