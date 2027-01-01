import { CheckIcon, MinusIcon, XIcon } from "@phosphor-icons/react";
import type { ReactNode } from "react";
import type { ShownStep, Turn } from "../core/jobs";
import { verdictLine } from "../core/words";
import { Spinner } from "./Spinner";

const marks: Record<ShownStep["state"], { word: string; icon: ReactNode }> = {
  done: {
    word: "Done:",
    icon: (
      <CheckIcon
        weight="bold"
        className="size-5 text-ink-muted"
        aria-hidden="true"
      />
    ),
  },
  failed: {
    word: "Failed:",
    icon: (
      <XIcon weight="bold" className="size-5 text-danger" aria-hidden="true" />
    ),
  },
  skipped: {
    word: "Not run:",
    icon: (
      <MinusIcon
        weight="bold"
        className="size-5 text-ink-muted"
        aria-hidden="true"
      />
    ),
  },
  working: { word: "Working:", icon: <Spinner /> },
  waiting: {
    word: "Waiting for you:",
    icon: (
      <MinusIcon
        weight="bold"
        className="size-5 text-ink-muted"
        aria-hidden="true"
      />
    ),
  },
  next: {
    word: "Next:",
    icon: (
      <MinusIcon
        weight="bold"
        className="size-5 text-ink-muted"
        aria-hidden="true"
      />
    ),
  },
  unfinished: {
    word: "Did not finish:",
    icon: (
      <MinusIcon
        weight="bold"
        className="size-5 text-ink-muted"
        aria-hidden="true"
      />
    ),
  },
};

function outputSummary(output: string | undefined, web: boolean): string {
  if (output === undefined) {
    return web ? "The call" : "Command";
  }
  const lines = output.replace(/\n$/, "").split("\n").length;
  return `Output, ${lines} ${lines === 1 ? "line" : "lines"}`;
}

function StepLine({ step }: { step: ShownStep }) {
  const { word, icon } = marks[step.state];
  const spoken = step.state === "done" || step.state === "working";
  const name = step.description.trim() || step.command;
  const verdict = step.check && verdictLine(step.check);
  return (
    <li className="flex gap-3">
      <span className="mt-1 flex-none">{icon}</span>
      <div className="flex min-w-0 flex-1 flex-col gap-2">
        <span
          className={`wrap-anywhere ${step.state === "skipped" ? "text-ink-muted" : ""}`}
        >
          <strong className={spoken ? "sr-only" : "font-bold"}>{word}</strong>{" "}
          {name}
        </span>
        {verdict ? (
          <span className="text-small text-ink-muted">{verdict}</span>
        ) : null}
        <details>
          <summary className="inline-flex min-h-control cursor-pointer items-center rounded-sm text-small text-ink-muted underline underline-offset-4">
            {outputSummary(step.output, step.check !== undefined)}
          </summary>
          <section
            tabIndex={0}
            aria-label={`Command and output: ${name}`}
            className="mt-2 overflow-x-auto rounded-md bg-surface px-5 py-4"
          >
            <pre className="font-mono text-output text-ink">
              <span className="text-ink-muted">
                {step.check ? `${step.command}\n` : `$ ${step.command}\n`}
              </span>
              {step.output}
            </pre>
          </section>
        </details>
      </div>
    </li>
  );
}

export function Conversation({ turns }: { turns: Turn[] }) {
  return turns.map((turn) =>
    turn.who === "owner" ? (
      <article
        key={turn.key}
        className="max-w-bubble self-end rounded-lg bg-jam-tint px-5 py-4 text-body wrap-anywhere whitespace-pre-wrap text-ink"
      >
        <h2 className="sr-only">You said</h2>
        {turn.text}
      </article>
    ) : (
      <article
        key={turn.key}
        className="flex w-full flex-col gap-4 text-body text-ink"
      >
        <h2 className="sr-only">
          {turn.writing === undefined ? "JamJar said" : "JamJar is writing"}
        </h2>
        {turn.parts.map((part) => (
          <div key={part.key} className="flex flex-col gap-4">
            {part.text ? (
              <p className="max-w-prose wrap-anywhere whitespace-pre-wrap">
                {part.text}
              </p>
            ) : null}
            {part.steps.length > 0 ? (
              <ul aria-label="Steps" className="flex flex-col gap-4 text-ui">
                {part.steps.map((step, place) => (
                  <StepLine key={`${place}-${step.id}`} step={step} />
                ))}
              </ul>
            ) : null}
          </div>
        ))}
        {turn.writing === undefined ? null : (
          <p className="max-w-prose wrap-anywhere whitespace-pre-wrap">
            {turn.writing}
            <span
              aria-hidden="true"
              className="ml-1 inline-block h-5 w-2 rounded-sm bg-ink-muted align-middle"
            />
          </p>
        )}
      </article>
    ),
  );
}
