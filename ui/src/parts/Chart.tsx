import { useState, type PointerEvent } from "react";
import {
  chartValue,
  isSymbol,
  marksFor,
  valueAxis,
  type Chart as ChartData,
} from "../core/chart";
import { Fold } from "./Fold";

const colours = [
  "text-chart-1",
  "text-chart-2",
  "text-chart-3",
  "text-chart-4",
  "text-chart-5",
];

const shapes = [
  "M-5 0a5 5 0 1 0 10 0a5 5 0 1 0 -10 0Z",
  "M-4.5 -4.5h9v9h-9Z",
  "M0 -5.5L5.5 4.5H-5.5Z",
  "M0 -6.5L6.5 0L0 6.5L-6.5 0Z",
  "M-2 -6h4v4h4v4h-4v4h-4v-4h-4v-4h4Z",
];

function Key({ place, square }: { place: number; square?: boolean }) {
  return (
    <svg
      viewBox="-8 -8 16 16"
      className={`inline size-4 flex-none ${colours[place]}`}
      aria-hidden="true"
    >
      <path d={shapes[square ? 1 : place]} fill="currentColor" />
    </svg>
  );
}

function Keys({ names }: { names: string[] }) {
  return (
    <ul className="flex flex-wrap gap-x-5 gap-y-1 text-small">
      {names.map((name, place) => (
        <li key={place} className="flex items-center gap-1">
          <Key place={place} square />
          {name}
        </li>
      ))}
    </ul>
  );
}

const percent = (share: number) => `${(share * 100).toFixed(3)}%`;

function Bar({
  value,
  from,
  to,
  place,
  thin,
}: {
  value: number;
  from: number;
  to: number;
  place: number;
  thin: boolean;
}) {
  const at = (each: number) => (each - from) / (to - from);
  const left = Math.min(at(0), at(value));
  return (
    <svg
      className={`block w-full ${thin ? "h-3" : "h-4"} ${colours[place]}`}
      aria-hidden="true"
    >
      <svg x={percent(left)} width={percent(Math.abs(at(value) - at(0)))}>
        <rect
          x={value < 0 ? "0%" : "-100%"}
          width="200%"
          height="100%"
          rx="4"
          fill="currentColor"
        />
      </svg>
    </svg>
  );
}

function labelWidth(labels: string[]): string {
  const longest = Math.max(...labels.map((label) => label.length));
  if (longest <= 12) {
    return "whitespace-nowrap";
  }
  return `min-w-number wrap-anywhere ${longest <= 28 ? "wide:whitespace-nowrap" : "wide:min-w-name"}`;
}

function Bars({ chart }: { chart: ChartData }) {
  const given = chart.series
    .flatMap(({ values }) => values)
    .filter((value) => value !== null);
  const from = Math.min(0, ...given);
  const to = Math.max(0, ...given) || (from < 0 ? 0 : 1);
  const several = chart.series.length > 1;
  const width = labelWidth(chart.labels);
  return (
    <>
      {several ? <Keys names={chart.series.map(({ name }) => name)} /> : null}
      <table className="w-full text-small wrap-normal tabular-nums">
        {chart.labels.map((label, row) => (
          <tbody key={row}>
            {chart.series.map(({ name, values }, place) => (
              <tr key={place}>
                {place === 0 ? (
                  <th
                    scope="rowgroup"
                    rowSpan={chart.series.length}
                    className={`pr-3 text-left font-regular ${several ? "pt-3 align-top" : "py-1"}`}
                  >
                    <div className={width}>{label}</div>
                  </th>
                ) : null}
                <td
                  className={`w-full ${several ? (place === 0 ? "pt-3" : "") : "py-1"}`}
                >
                  {values[row] === null ? null : (
                    <Bar
                      value={values[row] ?? 0}
                      from={from}
                      to={to}
                      place={place}
                      thin={several}
                    />
                  )}
                </td>
                <td
                  className={`pl-3 text-right whitespace-nowrap ${several ? (place === 0 ? "pt-3" : "") : "py-1"}`}
                >
                  {several ? <span className="sr-only">{name}: </span> : null}
                  {chartValue(values[row] ?? null, chart.unit)}
                </td>
              </tr>
            ))}
          </tbody>
        ))}
      </table>
    </>
  );
}

function Labels({
  labels,
  room,
  shown,
}: {
  labels: string[];
  room: number;
  shown: string;
}) {
  const last = labels.length - 1;
  return (
    <svg className={`h-6 w-full overflow-visible ${shown}`}>
      {marksFor(labels, room).map((mark) => (
        <text
          key={mark}
          x={percent(mark / last)}
          y="1em"
          textAnchor={
            mark === 0 ? "start" : mark / last > 0.9 ? "end" : "middle"
          }
          className="fill-ink-muted text-small"
        >
          {labels[mark]}
        </text>
      ))}
    </svg>
  );
}

function Lines({ chart }: { chart: ChartData }) {
  const last = chart.labels.length - 1;
  const [pointed, setPointed] = useState<number>();
  const at = Math.min(pointed ?? last, last);
  const axis = valueAxis(
    chart.series
      .flatMap(({ values }) => values)
      .filter((value) => value !== null),
  );
  const across = (place: number) => percent(place / last);
  const up = (value: number) =>
    percent(1 - (value - axis.from) / (axis.to - axis.from));
  const unitOnAxis = isSymbol(chart.unit) ? chart.unit : "";

  const point = (event: PointerEvent<HTMLDivElement>) => {
    const { left, width } = event.currentTarget.getBoundingClientRect();
    const place = Math.round(((event.clientX - left) / width) * last);
    setPointed(Math.max(0, Math.min(last, place)));
  };

  return (
    <>
      <div
        className="flex flex-wrap items-center gap-x-5 gap-y-1 text-small tabular-nums"
        aria-hidden="true"
      >
        <span data-pointed className="text-ink-muted">
          {chart.labels[at]}
        </span>
        {chart.series.map(({ name, values }, place) => (
          <span key={place} className="flex items-center gap-1">
            <Key place={place} />
            {name}
            <span className="font-semibold">
              {chartValue(values[at] ?? null, chart.unit)}
            </span>
          </span>
        ))}
      </div>
      <div className="flex gap-3 py-3 pr-2" aria-hidden="true">
        <div className="flex h-chart flex-none flex-col-reverse justify-between text-right text-small text-ink-muted tabular-nums">
          {axis.marks.map((mark) => (
            <span key={mark} className="flex h-0 items-center justify-end">
              {chartValue(mark, unitOnAxis)}
            </span>
          ))}
        </div>
        <div className="flex min-w-0 flex-1 flex-col gap-2">
          <div
            data-plot
            className="touch-pan-y"
            onPointerDown={point}
            onPointerMove={point}
            onPointerLeave={() => setPointed(undefined)}
          >
            <svg className="block h-chart w-full overflow-visible">
              {axis.marks.map((mark) => (
                <line
                  key={mark}
                  x2="100%"
                  y1={up(mark)}
                  y2={up(mark)}
                  className={
                    mark === axis.from ? "stroke-outline" : "stroke-hairline"
                  }
                />
              ))}
              {pointed === undefined ? null : (
                <line
                  x1={across(at)}
                  x2={across(at)}
                  y2="100%"
                  className="stroke-outline"
                />
              )}
              {chart.series.map(({ values }, place) => (
                <g
                  key={place}
                  className={colours[place]}
                  stroke="currentColor"
                  strokeLinecap="round"
                >
                  {values.map((value, step) => {
                    const next = values[step + 1] ?? null;
                    const before = values[step - 1] ?? null;
                    if (value === null || (next === null && before !== null)) {
                      return null;
                    }
                    return (
                      <line
                        key={step}
                        x1={across(step)}
                        y1={up(value)}
                        x2={across(next === null ? step : step + 1)}
                        y2={up(next ?? value)}
                        strokeWidth={next === null ? "8" : "2"}
                      />
                    );
                  })}
                </g>
              ))}
              {chart.series.map(({ values }, place) => {
                const value = values[at] ?? null;
                return value === null ? null : (
                  <svg
                    key={place}
                    x={across(at)}
                    y={up(value)}
                    className={`overflow-visible ${colours[place]}`}
                  >
                    <path
                      d={shapes[place]}
                      fill="currentColor"
                      strokeWidth="4"
                      paintOrder="stroke"
                      className="stroke-page"
                    />
                  </svg>
                );
              })}
            </svg>
          </div>
          <Labels labels={chart.labels} room={210} shown="wide:hidden" />
          <Labels labels={chart.labels} room={560} shown="hidden wide:block" />
        </div>
      </div>
      <Fold name="Numbers">
        <Numbers chart={chart} />
      </Fold>
    </>
  );
}

function Numbers({ chart }: { chart: ChartData }) {
  const cell = "border-b-2 border-hairline py-2 pr-4";
  return (
    <section
      tabIndex={0}
      aria-label={`${chart.title} in numbers`}
      className="relative overflow-x-auto"
    >
      <table className="w-full border-collapse text-ui wrap-normal tabular-nums">
        <thead>
          <tr>
            <th scope="col" className={cell}>
              <span className="sr-only">Label</span>
            </th>
            {chart.series.map(({ name }, place) => (
              <th
                key={place}
                scope="col"
                className={`${cell} text-right font-semibold`}
              >
                {name || chart.title}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {chart.labels.map((label, row) => (
            <tr key={row}>
              <th
                scope="row"
                className={`${cell} text-left font-regular whitespace-nowrap`}
              >
                {label}
              </th>
              {chart.series.map(({ values }, place) => (
                <td key={place} className={`${cell} text-right`}>
                  {chartValue(values[row] ?? null, chart.unit)}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}

function onEdge(share: number): string {
  const turn = 2 * Math.PI * share;
  return `${(50 * Math.sin(turn)).toFixed(3)} ${(-50 * Math.cos(turn)).toFixed(3)}`;
}

function slice(from: number, to: number): string {
  return to - from > 0.9999
    ? "M0 -50A50 50 0 1 1 0 50A50 50 0 1 1 0 -50Z"
    : `M0 0L${onEdge(from)}A50 50 0 ${to - from > 0.5 ? 1 : 0} 1 ${onEdge(to)}Z`;
}

function Pie({ chart }: { chart: ChartData }) {
  const values = (chart.series[0]?.values ?? []).map((value) => value ?? 0);
  const total = values.reduce((sum, value) => sum + value, 0);
  const starts = values.map(
    (_, place) =>
      values.slice(0, place).reduce((sum, value) => sum + value, 0) / total,
  );
  const inPercent = chart.unit === "%";
  return (
    <div className="flex flex-col items-center gap-5 py-2 wide:flex-row wide:gap-8">
      <svg
        viewBox="-52 -52 104 104"
        className="size-pie flex-none"
        aria-hidden="true"
      >
        {values.map((value, place) =>
          value === 0 ? null : (
            <g key={place} className={colours[place]}>
              <path
                d={slice(
                  starts[place] ?? 0,
                  (starts[place] ?? 0) + value / total,
                )}
                fill="currentColor"
                strokeWidth="2"
                strokeLinejoin="round"
                vectorEffect="non-scaling-stroke"
                className="stroke-page"
              />
            </g>
          ),
        )}
      </svg>
      <table className="text-small wrap-normal tabular-nums">
        <tbody>
          {chart.labels.map((label, place) => (
            <tr key={place}>
              <th scope="row" className="py-1 text-left font-regular">
                <span className="flex items-center gap-2">
                  <Key place={place} square />
                  {label}
                </span>
              </th>
              <td className="py-1 pl-5 text-right font-semibold whitespace-nowrap">
                {chartValue(
                  Math.round(((values[place] ?? 0) / total) * 100),
                  "%",
                )}
              </td>
              {inPercent ? null : (
                <td className="py-1 pl-5 text-right whitespace-nowrap text-ink-muted">
                  {chartValue(values[place] ?? 0, chart.unit)}
                </td>
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

const drawings = { bar: Bars, line: Lines, pie: Pie };

export function Chart({ chart }: { chart: ChartData }) {
  const Drawing = drawings[chart.type];
  return (
    <figure className="flex min-w-0 flex-col gap-2 py-2">
      <figcaption className="text-ui font-semibold">{chart.title}</figcaption>
      <Drawing chart={chart} />
    </figure>
  );
}
