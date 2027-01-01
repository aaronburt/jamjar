import { useId, useState, type ReactNode } from "react";
import type { Check } from "../core/jobs";
import { requestWords } from "../core/words";
import { Button } from "./Button";

interface AskingBlockProps {
  question: string;
  children: ReactNode;
}

export function AskingBlock({ question, children }: AskingBlockProps) {
  const id = useId();
  return (
    <section
      data-on-jam
      aria-labelledby={id}
      className="flex flex-col gap-3 rounded-lg bg-jam-solid p-6 text-on-jam wide:rounded-xl wide:p-8"
    >
      <h2 id={id} className="font-display text-title-sm wide:text-title-md">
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
  const { question, call, allow } = requestWords(check);

  const answer = async (chosen: "allowed" | "denied") => {
    setSending(chosen);
    await onAnswer(chosen);
    setSending(undefined);
  };

  return (
    <AskingBlock question={question}>
      <p className="max-w-bubble text-body">
        {check.verdict === "refused"
          ? "The safety check has refused this chat’s web calls twice in a row, because they do not seem to fit what you asked for."
          : "The safety check could not reach a decision, so this call was not sent."}
      </p>
      <dl className="mt-1 flex flex-col gap-2 rounded-md bg-jam-shade p-4 text-ui">
        <div className="flex flex-col gap-x-4 wide:flex-row">
          <dt className="flex-none font-bold wide:w-number">The call</dt>
          <dd className="min-w-0 font-mono text-output wrap-anywhere">
            {call}
          </dd>
        </div>
        <div className="flex flex-col gap-x-4 wide:flex-row">
          <dt className="flex-none font-bold wide:w-number">Its reason</dt>
          <dd className="min-w-0 wrap-anywhere">“{check.reason}”</dd>
        </div>
      </dl>
      <div className="mt-2 flex flex-wrap gap-3">
        <Button
          type="button"
          kind="on-jam"
          busy={sending === "denied"}
          unavailable={sending === "allowed"}
          onPress={() => void answer("denied")}
        >
          Deny and carry on
        </Button>
        <Button
          type="button"
          kind="on-jam-outline"
          busy={sending === "allowed"}
          unavailable={sending === "denied"}
          onPress={() => void answer("allowed")}
        >
          {allow}
        </Button>
      </div>
    </AskingBlock>
  );
}
