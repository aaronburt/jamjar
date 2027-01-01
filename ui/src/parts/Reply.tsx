import { CheckSquareIcon, SquareIcon } from "@phosphor-icons/react";
import {
  createContext,
  createElement,
  isValidElement,
  memo,
  useContext,
  type ReactNode,
} from "react";
import {
  defaultRemarkPlugins,
  Streamdown,
  type Components,
  type StreamdownProps,
} from "streamdown/core";
import { chartLanguage, chartValue, readChart } from "../core/chart";
import { keepLineBreaks, outsideAddress } from "../core/replyText";
import { Chart } from "./Chart";
import { textLink } from "./Link";

type Plugins = NonNullable<StreamdownProps["remarkPlugins"]>;

const { gfm, ...otherPlugins } = defaultRemarkPlugins;
const [tables] = gfm as Extract<Plugins[number], unknown[]>;
const plugins: Plugins = [
  [tables, { singleTilde: false }],
  ...Object.values(otherPlugins),
  keepLineBreaks,
];

function OutsideLink({
  address,
  children,
}: {
  address: string | undefined;
  children: ReactNode;
}) {
  const href = outsideAddress(address);
  return href ? (
    <a
      href={href}
      target="_blank"
      rel="noopener noreferrer"
      className={textLink}
    >
      {children}
    </a>
  ) : (
    children
  );
}

const Writing = createContext(false);

function chartText(block: ReactNode): string | undefined {
  if (!isValidElement<{ className?: string; children?: ReactNode }>(block)) {
    return undefined;
  }
  const { className, children } = block.props;
  return className?.split(" ").includes(chartLanguage)
    ? String(children ?? "")
    : undefined;
}

function CodeBlock({ children }: { children?: ReactNode }) {
  return (
    <section
      tabIndex={0}
      aria-label="Code"
      className="relative overflow-x-auto rounded-md bg-surface px-5 py-4"
    >
      <pre className="whitespace-pre">{children}</pre>
    </section>
  );
}

function Block({ children }: { children?: ReactNode }) {
  const writing = useContext(Writing);
  const written = chartText(children);
  if (written === undefined) {
    return <CodeBlock>{children}</CodeBlock>;
  }
  const chart = readChart(written);
  if (chart) {
    return <Chart chart={chart} />;
  }
  if (writing) {
    return <p className="text-small text-ink-muted">Drawing a chart.</p>;
  }
  return (
    <>
      <p className="text-small text-ink-muted">
        JamJar could not draw this chart. Ask for it again, or read what was
        written for it here.
      </p>
      <CodeBlock>{children}</CodeBlock>
    </>
  );
}

const sides: Record<string, string> = {
  right: "text-right",
  center: "text-center",
};

const cell = "border-b-2 border-hairline py-2 pr-4 align-top";

const shown: Components = {
  p: ({ children }) => <p>{children}</p>,
  h1: ({ children }) => (
    <h3 className="mt-2 font-display text-title-sm">{children}</h3>
  ),
  h2: ({ children }) => (
    <h4 className="mt-2 font-display text-title-xs">{children}</h4>
  ),
  h3: ({ children }) => <h5 className="mt-1 font-bold">{children}</h5>,
  h4: ({ children }) => <h6 className="mt-1 font-semibold">{children}</h6>,
  h5: ({ children }) => <h6 className="mt-1 font-semibold">{children}</h6>,
  h6: ({ children }) => <h6 className="mt-1 font-semibold">{children}</h6>,
  strong: ({ children }) => <strong className="font-bold">{children}</strong>,
  em: ({ children }) => (
    <em className="font-semibold not-italic">{children}</em>
  ),
  a: ({ href, children }) => (
    <OutsideLink address={href}>{children}</OutsideLink>
  ),
  img: ({ src, alt }) => {
    const address = typeof src === "string" ? src : undefined;
    return (
      <OutsideLink address={address}>{alt || address || "Picture"}</OutsideLink>
    );
  },
  ul: ({ children, className }) => (
    <ul
      className={`flex flex-col gap-1 ${className?.includes("contains-task-list") ? "" : "list-disc pl-6"}`}
    >
      {children}
    </ul>
  ),
  ol: ({ children, start }) => (
    <ol start={start} className="flex list-decimal flex-col gap-1 pl-8">
      {children}
    </ol>
  ),
  li: ({ children }) => <li className="space-y-2">{children}</li>,
  input: ({ checked }) => {
    const Box = checked ? CheckSquareIcon : SquareIcon;
    return (
      <>
        <Box
          weight="bold"
          className="mr-1 mb-0 inline size-5 align-text-bottom"
          aria-hidden="true"
        />
        <span className="sr-only">{checked ? "Done:" : "To do:"}</span>
      </>
    );
  },
  blockquote: ({ children }) => (
    <blockquote className="flex flex-col gap-3 border-l-2 border-outline pl-4 text-ink-muted">
      {children}
    </blockquote>
  ),
  hr: () => <hr className="my-2 border-t-2 border-hairline" />,
  code: ({ children }) => (
    <code className="rounded-sm bg-surface px-1 font-mono text-output">
      {children}
    </code>
  ),
  pre: ({ children }) => <Block>{children}</Block>,
  table: ({ children }) => (
    <section
      tabIndex={0}
      aria-label="Table"
      className="relative overflow-x-auto"
    >
      <table className="w-full border-collapse text-ui wrap-normal tabular-nums">
        {children}
      </table>
    </section>
  ),
  th: ({ children, style }) => (
    <th
      scope="col"
      className={`${cell} font-semibold ${sides[style?.textAlign ?? ""] ?? "text-left"}`}
    >
      {children}
    </th>
  ),
  td: ({ children, style }) => (
    <td className={`${cell} ${sides[style?.textAlign ?? ""] ?? "text-left"}`}>
      {children}
    </td>
  ),
};

interface ReplyProps {
  text: string;
  writing?: boolean;
}

export const Reply = memo(function Reply({
  text,
  writing = false,
}: ReplyProps) {
  return (
    <Writing value={writing}>
      <Streamdown
        mode={writing ? "streaming" : "static"}
        remarkPlugins={plugins}
        components={shown}
        controls={false}
        linkSafety={{ enabled: false }}
        className="flex min-w-0 flex-col gap-3 wrap-anywhere"
      >
        {text}
      </Streamdown>
    </Writing>
  );
});

function CopiedBlock({ children }: { children?: ReactNode }) {
  const chart = readChart(chartText(children) ?? "");
  if (!chart) {
    return <pre>{children}</pre>;
  }
  const { title, unit, labels, series } = chart;
  return (
    <>
      <p>
        <strong>{title}</strong>
      </p>
      <table>
        <thead>
          <tr>
            <th scope="col">Item</th>
            {series.map(({ name }, place) => (
              <th key={place} scope="col">
                {name || title}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {labels.map((label, row) => (
            <tr key={row}>
              <td>{label}</td>
              {series.map(({ values }, place) => (
                <td key={place}>{chartValue(values[row] ?? null, unit)}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </>
  );
}

const copiedTags =
  "p h1 h2 h3 h4 h5 h6 strong em del ul li blockquote code table thead tbody tr".split(
    " ",
  );

const copied: Components = {
  ...Object.fromEntries(
    copiedTags.map((tag) => [
      tag,
      ({ children }: { children?: ReactNode }) =>
        createElement(tag, null, children),
    ]),
  ),
  ol: ({ children, start }) => <ol start={start}>{children}</ol>,
  pre: ({ children }) => <CopiedBlock>{children}</CopiedBlock>,
  hr: () => <hr />,
  th: ({ children, style }) => <th style={style}>{children}</th>,
  td: ({ children, style }) => <td style={style}>{children}</td>,
  a: ({ href, children }) => {
    const address = outsideAddress(href);
    return address ? <a href={address}>{children}</a> : children;
  },
  img: ({ src, alt }) => {
    const address = outsideAddress(typeof src === "string" ? src : undefined);
    const name = alt || address || "Picture";
    return address ? <a href={address}>{name}</a> : name;
  },
  input: ({ checked }) => (checked ? "☑" : "☐"),
};

export function CopiedReply({ text }: { text: string }) {
  return (
    <Streamdown
      mode="static"
      remarkPlugins={plugins}
      components={copied}
      controls={false}
      linkSafety={{ enabled: false }}
    >
      {text}
    </Streamdown>
  );
}

const spokenParts = ["p", "ul", "ol", "li", "pre", "code"];

const spoken: Components = {
  pre: ({ children }) => {
    const written = chartText(children);
    return written === undefined ? (
      children
    ) : (
      <p>Chart: {readChart(written)?.title ?? "not drawn"}.</p>
    );
  },
  code: ({ children }) => children,
};

export function SpokenReply({ text }: { text: string }) {
  return (
    <Streamdown
      mode="static"
      remarkPlugins={plugins}
      components={spoken}
      allowedElements={spokenParts}
      unwrapDisallowed
    >
      {text}
    </Streamdown>
  );
}
