import {
  CheckIcon,
  GlobeIcon,
  TerminalWindowIcon,
  XIcon,
} from "@phosphor-icons/react";
import { useId, useState, type ReactNode } from "react";
import { commandTool, type Check } from "../core/jobs";
import { requestWords } from "../core/words";
import { Button } from "./Button";

interface AskingBlockProps {
  question: string;
  compact?: boolean;
  children: ReactNode;
}

export function AskingBlock({
  question,
  compact = false,
  children,
}: AskingBlockProps) {
  const id = useId();
  return (
    <section
      data-on-jam
      aria-labelledby={id}
      className={`flex flex-col gap-3 rounded-lg bg-jam-solid text-on-jam ${compact ? "p-4 wide:p-5" : "p-6 wide:rounded-xl wide:p-8"}`}
    >
      <h2
        id={id}
        className={`font-display ${compact ? "text-title-xs wide:text-title-sm" : "text-title-sm wide:text-title-md"}`}
      >
        {question}
      </h2>
      {children}
    </section>
  );
}

interface RequestBlockProps {
  check: Check;
  onAnswer: (answer: "allowed" | "denied") => Promise<void>;
}

export function RequestBlock({ check, onAnswer }: RequestBlockProps) {
  const [sending, setSending] = useState<"allowed" | "denied">();
  const unchecked = check.verdict === "unchecked";
  const isCommand = check.tool === commandTool;
  const Drawing = isCommand ? TerminalWindowIcon : GlobeIcon;
  const { question, call, allow, deny } = requestWords(check);

  const answer = async (chosen: "allowed" | "denied") => {
    setSending(chosen);
    await onAnswer(chosen);
    setSending(undefined);
  };

  return (
    <AskingBlock question={question} compact={unchecked}>
      {unchecked ? (
        <div className="flex gap-3 rounded-md bg-jam-shade px-4 py-3 text-ui">
          <Drawing
            weight="bold"
            className="size-5 flex-none"
            aria-hidden="true"
          />
          <div className="min-w-0">
            <p className="font-mono text-output wrap-anywhere">{call}</p>
            <p className="wrap-anywhere">“{check.reason}”</p>
          </div>
        </div>
      ) : (
        <>
          <p className="max-w-bubble text-body">
            {check.verdict === "refused"
              ? "The safety check has refused this chat twice in a row, because what it tried does not seem to fit what you asked for."
              : `The safety check could not reach a decision, so this ${isCommand ? "command was not run" : "call was not sent"}.`}
          </p>
          <dl className="mt-1 flex flex-col gap-2 rounded-md bg-jam-shade p-4 text-ui">
            <div className="flex flex-col gap-x-4 wide:flex-row">
              <dt className="flex-none font-bold wide:w-number">
                {isCommand ? "The command" : "The call"}
              </dt>
              <dd className="min-w-0 font-mono text-output wrap-anywhere">
                {call}
              </dd>
            </div>
            {check.reason === "" ? null : (
              <div className="flex flex-col gap-x-4 wide:flex-row">
                <dt className="flex-none font-bold wide:w-number">
                  Its reason
                </dt>
                <dd className="min-w-0 wrap-anywhere">“{check.reason}”</dd>
              </div>
            )}
          </dl>
        </>
      )}
      <div className="mt-2 flex flex-wrap gap-3">
        <Button
          type="button"
          kind="on-jam"
          busy={sending === "denied"}
          unavailable={sending === "allowed"}
          onPress={() => void answer("denied")}
        >
          {unchecked ? (
            <XIcon weight="bold" className="size-5" aria-hidden="true" />
          ) : null}
          {deny}
        </Button>
        <Button
          type="button"
          kind="on-jam-outline"
          busy={sending === "allowed"}
          unavailable={sending === "denied"}
          onPress={() => void answer("allowed")}
        >
          {unchecked ? (
            <CheckIcon weight="bold" className="size-5" aria-hidden="true" />
          ) : null}
          {allow}
        </Button>
      </div>
    </AskingBlock>
  );
}
