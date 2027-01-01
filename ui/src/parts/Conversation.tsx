import {
  CaretDownIcon,
  CaretRightIcon,
  CheckIcon,
  GlobeIcon,
  MinusIcon,
  ShieldCheckIcon,
  ShieldSlashIcon,
  TerminalWindowIcon,
  UserIcon,
  XIcon,
} from "@phosphor-icons/react";
import { useState } from "react";
import {
  commandTool,
  type AgentPart,
  type Check,
  type ShownStep,
  type Turn,
} from "../core/jobs";
import { FileName } from "./FileName";
import { countWords, foldedWords, sizeWords, verdictLine } from "../core/words";
import { Spinner } from "./Spinner";

type AgentTurn = Extract<Turn, { who: "agent" }>;

const words: Record<ShownStep["state"], string> = {
  done: "Done:",
  failed: "Failed:",
  skipped: "Not run:",
  working: "Working:",
  waiting: "Waiting for you:",
  next: "Next:",
  unfinished: "Did not finish:",
};

function StateMark({ state }: { state: ShownStep["state"] }) {
  switch (state) {
    case "working":
      return <Spinner />;
    case "done":
      return (
        <CheckIcon
          weight="bold"
          className="size-5 flex-none"
          aria-hidden="true"
        />
      );
    case "failed":
      return (
        <XIcon
          weight="bold"
          className="size-5 flex-none text-danger"
          aria-hidden="true"
        />
      );
  }
  return (
    <MinusIcon weight="bold" className="size-5 flex-none" aria-hidden="true" />
  );
}

function CheckMark({ check }: { check: Check }) {
  const verdict = verdictLine(check);
  const Decider =
    check.answer !== ""
      ? UserIcon
      : check.verdict === "allowed"
        ? ShieldCheckIcon
        : ShieldSlashIcon;
  const isCommand = check.tool === commandTool;
  const Called = isCommand ? TerminalWindowIcon : GlobeIcon;
  const name = `${isCommand ? "Command" : "Web call"}.${verdict ? ` ${verdict}` : ""}`;
  return (
    <span title={name} className="flex flex-none items-center gap-1">
      <Called weight="bold" className="size-5" aria-hidden="true" />
      {verdict ? (
        <Decider weight="bold" className="size-5" aria-hidden="true" />
      ) : null}
      <span className="sr-only">{name}</span>
    </span>
  );
}

function Caret({ open }: { open: boolean }) {
  const Drawing = open ? CaretDownIcon : CaretRightIcon;
  return (
    <Drawing weight="bold" className="size-4 flex-none" aria-hidden="true" />
  );
}

const line =
  "flex min-h-control cursor-pointer items-center gap-2 rounded-sm px-2 py-1 text-left text-small text-ink-muted hover:bg-surface-hover wide:min-h-8";

function StepLine({ step, early }: { step: ShownStep; early: boolean }) {
  const [chosen, setChosen] = useState<boolean>();
  const open = chosen ?? step.state === "working";
  const plain = step.state === "done" || step.state === "working";
  const name = step.description.trim() || step.command;
  return (
    <li className={early ? "max-wide:hidden" : ""}>
      <button
        type="button"
        aria-expanded={open}
        className={`${line} w-full ${step.state === "working" ? "font-semibold text-ink" : ""}`}
        onClick={() => setChosen(!open)}
      >
        <StateMark state={step.state} />
        <span className="min-w-0 flex-1 wrap-anywhere">
          <span className={plain ? "sr-only" : "font-bold"}>
            {words[step.state]}
          </span>{" "}
          {name}{" "}
        </span>
        {step.check ? <CheckMark check={step.check} /> : null}
        <Caret open={open} />
      </button>
      {open ? (
        <section
          tabIndex={0}
          aria-label={`Command and output: ${name}`}
          className="mx-2 mt-1 mb-2 overflow-x-auto rounded-sm bg-surface px-4 py-3 wide:ml-8"
        >
          <pre className="font-mono text-output text-ink">
            <span className="text-ink-muted">
              {step.check && step.check.tool !== commandTool
                ? `${step.command}\n`
                : `$ ${step.command}\n`}
            </span>
            {step.output}
          </pre>
        </section>
      ) : null}
    </li>
  );
}

function Parts({
  parts,
  early = [],
}: {
  parts: AgentPart[];
  early?: ShownStep[];
}) {
  return parts.map((part) => (
    <div key={part.key} className="flex flex-col gap-2">
      {part.text ? (
        <p className="max-w-prose wrap-anywhere whitespace-pre-wrap">
          {part.text}
        </p>
      ) : null}
      {part.steps.length > 0 ? (
        <ul aria-label="Steps" className="-mx-2 flex flex-col">
          {part.steps.map((step, place) => (
            <StepLine
              key={`${place}-${step.id}`}
              step={step}
              early={early.includes(step)}
            />
          ))}
        </ul>
      ) : null}
    </div>
  ));
}

function Folded({ took, parts }: { took: number; parts: AgentPart[] }) {
  const [open, setOpen] = useState(false);
  const steps = parts.flatMap((part) => part.steps);
  return (
    <div className="flex flex-col gap-1">
      <button
        type="button"
        aria-expanded={open}
        className={`${line} -ml-2 self-start font-semibold`}
        onClick={() => setOpen(!open)}
      >
        <Caret open={open} />
        {foldedWords(took, steps)}
      </button>
      {open ? (
        <div className="ml-1 flex flex-col gap-2 border-l-2 border-hairline pl-5">
          <Parts parts={parts} />
        </div>
      ) : null}
    </div>
  );
}

const shownOnPhone = 4;

function AtWork({ parts }: { parts: AgentPart[] }) {
  const [all, setAll] = useState(false);
  const steps = parts.flatMap((part) => part.steps);
  const early = steps.slice(0, -shownOnPhone);
  return (
    <>
      {early.length > 0 ? (
        <button
          type="button"
          aria-expanded={all}
          className={`${line} -ml-2 self-start font-semibold wide:hidden`}
          onClick={() => setAll(!all)}
        >
          <Caret open={all} />
          {countWords(early.length)}
        </button>
      ) : null}
      <Parts parts={parts} early={all ? [] : early} />
    </>
  );
}

function AgentSaid({ turn, folds }: { turn: AgentTurn; folds: boolean }) {
  const { parts, took } = turn;
  const lastAtWork = parts.findLastIndex((part) => part.steps.length > 0);
  if (!folds || took === undefined || lastAtWork < 0) {
    return took === undefined ? (
      <AtWork parts={parts} />
    ) : (
      <Parts parts={parts} />
    );
  }
  const answer = parts.slice(lastAtWork + 1);
  const lastWords = parts[lastAtWork]?.text;
  return (
    <>
      <Folded took={took} parts={parts.slice(0, lastAtWork + 1)} />
      {answer.length === 0 && lastWords ? (
        <p className="max-w-prose wrap-anywhere whitespace-pre-wrap">
          {lastWords}
        </p>
      ) : null}
      <Parts parts={answer} />
    </>
  );
}

interface ConversationProps {
  turns: Turn[];
  folds: boolean;
}

export function Conversation({ turns, folds }: ConversationProps) {
  return turns.map((turn) =>
    turn.who === "owner" ? (
      <article
        key={turn.key}
        className="flex max-w-bubble flex-col items-end gap-2 self-end text-ink"
      >
        <h2 className="sr-only">You said</h2>
        {turn.text === "" ? null : (
          <p className="max-w-full rounded-lg bg-jam-tint px-5 py-3 text-body wrap-anywhere whitespace-pre-wrap">
            {turn.text}
          </p>
        )}
        {turn.files.length > 0 ? (
          <ul
            aria-label="Files you added"
            className="flex max-w-full flex-wrap justify-end gap-2"
          >
            {turn.files.map((file) => (
              <li
                key={file.id}
                className="flex min-h-control max-w-full items-center gap-2 rounded-md bg-surface px-3 py-1 wide:min-h-control-sm"
              >
                <FileName name={file.name} note={sizeWords(file.size)} />
              </li>
            ))}
          </ul>
        ) : null}
      </article>
    ) : (
      <article
        key={turn.key}
        className="flex w-full flex-col gap-2 text-body text-ink"
      >
        <h2 className="sr-only">
          {turn.writing === undefined ? "JamJar said" : "JamJar is writing"}
        </h2>
        <AgentSaid turn={turn} folds={folds} />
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
