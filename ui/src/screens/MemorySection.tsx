import {
  CheckIcon,
  PencilSimpleIcon,
  TrashIcon,
  XIcon,
} from "@phosphor-icons/react";
import { useEffect, useRef, useState, type ReactNode } from "react";
import type { Jobs, Settings, SettingsChange } from "../core/jobs";
import {
  noteRequestWords,
  usedWords,
  type Memory,
  type Note,
  type NoteChange,
  type NoteRequest,
} from "../core/memory";
import { messageAddress } from "../core/router";
import { shortDay } from "../core/words";
import { AddButton } from "../parts/AddButton";
import { Dialog } from "../parts/Dialog";
import { FieldError } from "../parts/Field";
import { Fold } from "../parts/Fold";
import { IconButton } from "../parts/IconButton";
import { Link, textLink } from "../parts/Link";
import { NumberRow } from "../parts/NumberRow";
import { Rows } from "../parts/Rows";
import { Section } from "../parts/Section";
import { useFocusAfter } from "../parts/useFocusAfter";
import { useNow } from "../parts/useNow";
import { problemWords } from "./StartScreen";

interface MemorySectionProps {
  settings: Settings;
  onSave: (change: SettingsChange) => Promise<string | undefined>;
  jobs: Jobs;
  memory: Memory;
  onDone: (words: string) => void;
}

interface NoteRowProps {
  text: string;
  before?: string;
  question?: string;
  at: string;
  from: Pick<Note, "job_id" | "job_title" | "chat_deleted">;
  children: ReactNode;
}

function NoteRow({ text, before, question, at, from, children }: NoteRowProps) {
  const now = useNow();
  return (
    <li className="flex items-center gap-3 py-2">
      <div className="flex min-w-0 flex-1 flex-col gap-1">
        {question ? (
          <p className="text-small font-semibold">{question}</p>
        ) : null}
        <p className="text-ui wrap-anywhere">{text}</p>
        {before ? (
          <p className="text-small wrap-anywhere text-ink-muted">
            Now: {before}
          </p>
        ) : null}
        <p className="text-small wrap-anywhere text-ink-muted">
          {shortDay(new Date(at), now)} ·{" "}
          {from.job_id ? (
            <Link to={messageAddress(from.job_id)} className={textLink}>
              {from.job_title}
            </Link>
          ) : from.chat_deleted ? (
            "a deleted chat"
          ) : (
            "you"
          )}
        </p>
      </div>
      <div className="flex flex-none">{children}</div>
    </li>
  );
}

interface NoteEditorProps {
  longest: number;
  text: string;
  onSave: (text: string) => Promise<string | undefined>;
  onCancel: () => void;
}

function NoteEditor({
  longest,
  text: first,
  onSave,
  onCancel,
}: NoteEditorProps) {
  const [text, setText] = useState(first);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();
  const input = useRef<HTMLTextAreaElement>(null);

  useEffect(() => {
    input.current?.focus();
    input.current?.setSelectionRange(first.length, first.length);
  }, [first]);

  const save = async () => {
    setBusy(true);
    const refused =
      text.trim() === "" ? "Write the note first." : await onSave(text);
    setBusy(false);
    setError(refused);
    if (refused) {
      input.current?.focus();
    }
  };

  return (
    <li className="py-3">
      <form
        noValidate
        className="flex flex-col gap-2"
        onSubmit={(event) => {
          event.preventDefault();
          if (!busy) {
            void save();
          }
        }}
      >
        <textarea
          ref={input}
          aria-label="Note"
          aria-invalid={error ? true : undefined}
          aria-describedby={error ? "note-error" : undefined}
          maxLength={longest}
          value={text}
          className="block field-sizing-content min-h-16 w-full resize-none rounded-md border-2 border-outline bg-page px-4 py-2 text-ui text-ink hover:border-ink aria-invalid:border-danger"
          onChange={(event) => setText(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === "Escape") {
              onCancel();
            }
            if (event.key === "Enter" && !event.nativeEvent.isComposing) {
              event.preventDefault();
              event.currentTarget.form?.requestSubmit();
            }
          }}
        />
        {error ? <FieldError id="note-error">{error}</FieldError> : null}
        <div className="flex items-center">
          <span className="flex-1 text-small text-ink-muted tabular-nums">
            {text.length} of {longest}
          </span>
          <IconButton
            type="submit"
            quiet
            busy={busy}
            name="Save this note"
            icon={CheckIcon}
          />
          <IconButton
            type="button"
            quiet
            name={first === "" ? "Don’t add a note" : "Keep it as it was"}
            icon={XIcon}
            onPress={onCancel}
          />
        </div>
      </form>
    </li>
  );
}

export function MemorySection({
  settings,
  onSave,
  jobs,
  memory,
  onDone,
}: MemorySectionProps) {
  const [open, setOpen] = useState<"adding" | number>();
  const [removing, setRemoving] = useState<Note>();
  const [busy, setBusy] = useState<string>();
  const [problem, setProblem] = useState<{ at: string; words: string }>();
  const { target: list, focus } = useFocusAfter<HTMLUListElement>();

  const change = async (asked: NoteChange, done: string) => {
    const outcome = await jobs.changeMemory(asked);
    onDone(outcome.ok ? done : "");
    return outcome.ok ? undefined : problemWords(outcome.problem);
  };

  const close = () => {
    setOpen(undefined);
    focus();
  };

  const save = async (asked: NoteChange) => {
    const refused = await change(asked, "Saved.");
    if (refused === undefined) {
      close();
    }
    return refused;
  };

  const remove = async (note: Note) => {
    setBusy("remove");
    const refused = await change({ kind: "remove", id: note.id }, "Deleted.");
    setBusy(undefined);
    setRemoving(undefined);
    setProblem(refused ? { at: "notes", words: refused } : undefined);
    focus();
  };

  const answer = async ({ id }: NoteRequest, chosen: "allowed" | "denied") => {
    setBusy(`${id} ${chosen}`);
    const refused = await change(
      { kind: "answer", id, answer: chosen },
      "Saved.",
    );
    setBusy(undefined);
    setProblem(refused ? { at: "waiting", words: refused } : undefined);
    if (refused === undefined) {
      focus();
    }
  };

  return (
    <>
      {memory.waiting.length > 0 ? (
        <Section title="Waiting for you">
          {problem?.at === "waiting" ? (
            <FieldError>{problem.words}</FieldError>
          ) : null}
          <Rows label="Waiting for you">
            {memory.waiting.map((request) => {
              const words = noteRequestWords(request, memory.notes);
              return (
                <NoteRow
                  key={request.id}
                  text={words.text}
                  before={words.before}
                  question={
                    request.action === "add" ? undefined : words.question
                  }
                  at={request.created_at}
                  from={request}
                >
                  <IconButton
                    type="button"
                    quiet
                    name={`${words.allow}: ${words.text}`}
                    icon={CheckIcon}
                    busy={busy === `${request.id} allowed`}
                    onPress={() => void answer(request, "allowed")}
                  />
                  <IconButton
                    type="button"
                    quiet
                    name={`${words.deny}: ${words.text}`}
                    icon={XIcon}
                    busy={busy === `${request.id} denied`}
                    onPress={() => void answer(request, "denied")}
                  />
                </NoteRow>
              );
            })}
          </Rows>
        </Section>
      ) : null}
      <Section
        title="Notes"
        action={
          <div className="flex items-center gap-3">
            <span className="text-small text-ink-muted tabular-nums">
              {usedWords(memory)}
            </span>
            {open === "adding" ? null : (
              <AddButton name="Add a note" onPress={() => setOpen("adding")} />
            )}
          </div>
        }
      >
        {problem?.at === "notes" ? (
          <FieldError>{problem.words}</FieldError>
        ) : null}
        {memory.notes.length === 0 && open !== "adding" ? (
          <p className="text-ui text-ink-muted">No notes yet.</p>
        ) : null}
        <Rows label="Notes" listRef={list}>
          {open === "adding" ? (
            <NoteEditor
              longest={memory.longest}
              text=""
              onSave={(text) => save({ kind: "add", text })}
              onCancel={close}
            />
          ) : null}
          {memory.notes.map((note) =>
            open === note.id ? (
              <NoteEditor
                key={note.id}
                longest={memory.longest}
                text={note.text}
                onSave={(text) => save({ kind: "change", id: note.id, text })}
                onCancel={close}
              />
            ) : (
              <NoteRow
                key={note.id}
                text={note.text}
                at={note.updated_at}
                from={note}
              >
                <IconButton
                  type="button"
                  quiet
                  name={`Change the note: ${note.text}`}
                  icon={PencilSimpleIcon}
                  onPress={() => setOpen(note.id)}
                />
                <IconButton
                  type="button"
                  quiet
                  name={`Delete the note: ${note.text}`}
                  icon={TrashIcon}
                  onPress={() => setRemoving(note)}
                />
              </NoteRow>
            ),
          )}
        </Rows>
      </Section>
      <Fold name="More">
        <Rows label="More memory settings">
          <NumberRow
            settings={settings}
            setting="note_length"
            label="Longest note"
            unit="characters"
            onSave={onSave}
          />
          <NumberRow
            settings={settings}
            setting="memory_size"
            label="Room for notes"
            unit="KB"
            size={1024}
            onSave={onSave}
          />
        </Rows>
      </Fold>
      {removing ? (
        <Dialog
          title="Delete this note?"
          keep="Keep it"
          remove="Delete this note"
          busy={busy === "remove"}
          onKeep={() => setRemoving(undefined)}
          onRemove={() => void remove(removing)}
        >
          “{removing.text}” It can’t be brought back.
        </Dialog>
      ) : null}
    </>
  );
}
