import {
  CaretDownIcon,
  CaretRightIcon,
  CheckIcon,
  DotsThreeIcon,
  GlobeIcon,
  MinusIcon,
  ShieldCheckIcon,
  ShieldSlashIcon,
  TerminalWindowIcon,
  UserIcon,
  XIcon,
} from "@phosphor-icons/react";
import { createContext, useContext, useState } from "react";
import {
  commandTool,
  splitAnswer,
  type AgentPart,
  type Check,
  type ShownReply,
  type ShownStep,
  type Turn,
} from "../core/jobs";
import { FileName } from "./FileName";
import { useServiceName } from "./ServiceName";
import { countWords, foldedWords, sizeWords, verdictLine } from "../core/words";
import { Reply } from "./Reply";
import { ReplyActions } from "./ReplyActions";
import { Spinner } from "./Spinner";
import { Thinking } from "./Thinking";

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
              {step.note || (step.check && step.check.tool !== commandTool)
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

type ThoughtsKey = AgentPart["key"] | "live";

interface Following {
  newest?: ThoughtsKey;
  open: boolean;
  setOpen: (open: boolean) => void;
}

const FollowingContext = createContext<Following>({
  open: false,
  setOpen: () => undefined,
});

interface ThoughtsProps {
  name: ThoughtsKey;
  text: string;
  arriving?: boolean;
}

function Thoughts({ name, text, arriving = false }: ThoughtsProps) {
  const following = useContext(FollowingContext);
  const [chosen, setChosen] = useState(false);
  const isNewest = following.newest === name;
  const open = isNewest ? following.open : chosen;
  const setOpen = isNewest ? following.setOpen : setChosen;
  return (
    <div className="flex flex-col items-start gap-1">
      <button
        type="button"
        aria-expanded={open}
        className={`${line} -ml-2`}
        onClick={() => setOpen(!open)}
      >
        {arriving ? (
          <Thinking />
        ) : (
          <DotsThreeIcon
            weight="bold"
            className="size-5 flex-none"
            aria-hidden="true"
          />
        )}
        <span className={arriving ? "sr-only" : ""}>Thoughts</span>
        <Caret open={open} />
      </button>
      {open ? (
        <p className="mb-2 ml-1 max-w-prose border-l-2 border-hairline pl-5 text-small wrap-anywhere whitespace-pre-wrap text-ink-muted">
          {text}
        </p>
      ) : null}
    </div>
  );
}

function newestThoughts(turns: Turn[]): ThoughtsKey | undefined {
  const last = turns.findLast((turn) => turn.who === "agent");
  return last?.thoughts === undefined
    ? last?.parts.findLast((part) => part.thoughts !== undefined)?.key
    : "live";
}

function Parts({
  parts,
  early = [],
}: {
  parts: AgentPart[];
  early?: ShownStep[];
}) {
  return parts.map((part) => (
    <div key={part.key} data-message={part.key} className="flex flex-col gap-2">
      {part.thoughts ? (
        <div className={isEarly(part, early) ? "max-wide:hidden" : ""}>
          <Thoughts name={part.key} text={part.thoughts} />
        </div>
      ) : null}
      {part.text ? <Reply text={part.text} /> : null}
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

function isEarly({ steps }: AgentPart, early: ShownStep[]): boolean {
  return steps.length > 0 && steps.every((step) => early.includes(step));
}

interface FoldedProps {
  took: number;
  parts: AgentPart[];
  answer: AgentPart[];
  unfolded: boolean;
}

function Folded({ took, parts, answer, unfolded }: FoldedProps) {
  const [open, setOpen] = useState(unfolded);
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
          {answer.map(({ key, thoughts }) =>
            thoughts ? <Thoughts key={key} name={key} text={thoughts} /> : null,
          )}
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

interface AgentSaidProps {
  turn: AgentTurn;
  folds: boolean;
  found?: number;
}

function AgentSaid({ turn, folds, found }: AgentSaidProps) {
  const { parts, took } = turn;
  const { work, answer, text } = splitAnswer(turn);
  if (!folds || took === undefined || work.length === 0) {
    return took === undefined ? (
      <AtWork parts={parts} />
    ) : (
      <Parts parts={parts} />
    );
  }
  const holdsFound = work.some((part) => part.key === found);
  return (
    <>
      <Folded
        key={holdsFound ? found : "folded"}
        took={took}
        parts={work}
        answer={answer}
        unfolded={holdsFound}
      />
      {answer.length === 0 && text ? <Reply text={text} /> : null}
      <Parts parts={answer.map((part) => ({ ...part, thoughts: undefined }))} />
    </>
  );
}

function doing(turn: AgentTurn): string {
  if (turn.thinking) {
    return "is thinking";
  }
  return turn.writing === undefined ? "said" : "is writing";
}

interface ConversationProps {
  turns: Turn[];
  folds: boolean;
  found?: number;
  busy: boolean;
  onCopyFail: () => void;
  onRegenerate: () => void;
  onShowReply: (reply: ShownReply, place: number) => void;
}

export function Conversation({
  turns,
  folds,
  found,
  busy,
  onCopyFail,
  onRegenerate,
  onShowReply,
}: ConversationProps) {
  const name = useServiceName();
  const [open, setOpen] = useState(false);
  const shown = turns.map((turn, place) =>
    turn.who === "owner" ? (
      <article
        key={turn.key}
        data-message={turn.key}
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
        key={`reply-to-${turns[place - 1]?.key}`}
        className="flex w-full flex-col gap-2 text-body text-ink"
      >
        <h2 className="sr-only">
          {name} {doing(turn)}
        </h2>
        <AgentSaid key={turn.key} turn={turn} folds={folds} found={found} />
        {turn.thoughts ? (
          <Thoughts name="live" text={turn.thoughts} arriving={turn.thinking} />
        ) : null}
        {turn.thinking && !turn.thoughts ? <Thinking /> : null}
        {turn.writing === undefined ? null : (
          <div>
            <Reply text={turn.writing} writing />
            <span
              aria-hidden="true"
              className="mt-1 inline-block h-5 w-2 rounded-sm bg-ink-muted align-middle"
            />
          </div>
        )}
        {busy && place === turns.length - 1 ? null : (
          <ReplyActions
            text={splitAnswer(turn).text}
            reply={turn.reply}
            held={busy}
            onCopyFail={onCopyFail}
            onRegenerate={place === turns.length - 1 ? onRegenerate : undefined}
            onShow={onShowReply}
          />
        )}
      </article>
    ),
  );
  return (
    <FollowingContext value={{ newest: newestThoughts(turns), open, setOpen }}>
      {shown}
    </FollowingContext>
  );
}
