import { BrainIcon, CheckIcon, XIcon } from "@phosphor-icons/react";
import { useId, useState } from "react";
import { noteRequestWords, type Note, type NoteRequest } from "../core/memory";
import { FieldError } from "./Field";
import { IconButton } from "./IconButton";

interface NoteRequestBlockProps {
  request: NoteRequest;
  notes: Note[];
  onAnswer: (answer: "allowed" | "denied") => Promise<string | undefined>;
}

export function NoteRequestBlock({
  request,
  notes,
  onAnswer,
}: NoteRequestBlockProps) {
  const id = useId();
  const [sending, setSending] = useState<"allowed" | "denied">();
  const [problem, setProblem] = useState<string>();
  const words = noteRequestWords(request, notes);

  const answer = async (chosen: "allowed" | "denied") => {
    setSending(chosen);
    setProblem(await onAnswer(chosen));
    setSending(undefined);
  };

  return (
    <section
      aria-labelledby={id}
      className="flex max-w-prose items-center gap-3 rounded-md bg-surface py-2 pr-2 pl-4"
    >
      <BrainIcon
        weight="bold"
        className="size-5 flex-none"
        aria-hidden="true"
      />
      <div className="flex min-w-0 flex-1 flex-col">
        <h2 id={id} className="text-small font-bold">
          {words.question}
        </h2>
        <p className="text-ui wrap-anywhere">{words.text}</p>
        {words.before ? (
          <p className="text-small wrap-anywhere text-ink-muted">
            Now: {words.before}
          </p>
        ) : null}
        {problem ? <FieldError>{problem}</FieldError> : null}
      </div>
      <div className="flex flex-none">
        <IconButton
          type="button"
          quiet
          name={words.allow}
          icon={CheckIcon}
          busy={sending === "allowed"}
          onPress={() => void answer("allowed")}
        />
        <IconButton
          type="button"
          quiet
          name={words.deny}
          icon={XIcon}
          busy={sending === "denied"}
          onPress={() => void answer("denied")}
        />
      </div>
    </section>
  );
}
