import { MagnifyingGlassIcon, XIcon } from "@phosphor-icons/react";
import { useEffect, useRef, useState, type ReactNode } from "react";
import type { Found, Job } from "../core/jobs";
import { messageAddress } from "../core/router";
import { foundTime, markedPieces } from "../core/words";
import { FieldError } from "./Field";
import { IconButton } from "./IconButton";
import { JobList, StartLink } from "./JobList";
import { Link } from "./Link";
import { useFocusAfter } from "./useFocusAfter";
import { useNow } from "./useNow";

const pauseInTyping = 200;
const longestSearch = 200;

export type Search = (asked: string) => Promise<Found[] | undefined>;

interface ChatListProps {
  title: ReactNode;
  atStart?: boolean;
  jobs: Job[];
  deleted: ReadonlySet<string>;
  currentID?: string;
  onOlder?: () => Promise<string | undefined>;
  onSearch: Search;
}

export function ChatList({
  title,
  atStart = false,
  jobs,
  deleted,
  currentID,
  onOlder,
  onSearch,
}: ChatListProps) {
  const [asked, setAsked] = useState<string>();
  const { target: heading, focus } = useFocusAfter<HTMLDivElement>();

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      {asked === undefined ? (
        <div
          ref={heading}
          tabIndex={-1}
          className="flex flex-none items-center py-2 pr-2 pl-5 outline-none"
        >
          <div className="min-w-0 flex-1">{title}</div>
          <IconButton
            type="button"
            quiet
            name="Search your chats"
            icon={MagnifyingGlassIcon}
            onPress={() => setAsked("")}
          />
          <StartLink current={atStart} />
        </div>
      ) : (
        <SearchBox
          asked={asked}
          onAsk={setAsked}
          onClose={() => {
            setAsked(undefined);
            focus();
          }}
        />
      )}
      <div className="relative min-h-0 flex-1 overflow-y-auto px-2 pb-2">
        {asked?.trim() ? (
          <Results
            asked={asked.trim()}
            deleted={deleted}
            currentID={currentID}
            onSearch={onSearch}
          />
        ) : (
          <JobList jobs={jobs} currentID={currentID} onOlder={onOlder} />
        )}
      </div>
    </div>
  );
}

interface SearchBoxProps {
  asked: string;
  onAsk: (asked: string) => void;
  onClose: () => void;
}

function SearchBox({ asked, onAsk, onClose }: SearchBoxProps) {
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => input.current?.focus(), []);
  return (
    <search className="flex-none p-2">
      <div className="relative">
        <MagnifyingGlassIcon
          weight="bold"
          className="pointer-events-none absolute inset-y-0 left-4 my-auto size-5 text-ink-muted"
          aria-hidden="true"
        />
        <input
          ref={input}
          type="text"
          aria-label="Search your chats"
          autoCapitalize="none"
          autoComplete="off"
          enterKeyHint="search"
          maxLength={longestSearch}
          value={asked}
          className="h-control w-full rounded-pill bg-page px-12 text-ui text-ink focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-outline"
          onChange={(event) => onAsk(event.target.value)}
          onKeyDown={(event) => {
            if (event.key === "Escape") {
              onClose();
            }
          }}
        />
        <div className="absolute inset-y-0 right-0">
          <IconButton
            type="button"
            quiet
            name="Close search"
            icon={XIcon}
            onPress={onClose}
          />
        </div>
      </div>
    </search>
  );
}

interface ResultsProps {
  asked: string;
  deleted: ReadonlySet<string>;
  currentID?: string;
  onSearch: Search;
}

function Results({ asked, deleted, currentID, onSearch }: ResultsProps) {
  const now = useNow();
  const [read, setRead] = useState<{
    asked: string;
    found: Found[] | undefined;
  }>();

  useEffect(() => {
    let left = false;
    const waiting = setTimeout(() => {
      void onSearch(asked).then((found) => {
        if (!left) {
          setRead({ asked, found });
        }
      });
    }, pauseInTyping);
    return () => {
      left = true;
      clearTimeout(waiting);
    };
  }, [asked, onSearch]);

  if (!read) {
    return null;
  }
  const found = read.found?.filter(({ job }) => !deleted.has(job.id));
  if (!found) {
    return (
      <div className="px-3 py-2">
        <FieldError>JamJar could not search. Try again.</FieldError>
      </div>
    );
  }
  const count = found.length;
  return (
    <>
      <output
        className={
          count === 0 ? "block px-3 py-2 text-small text-ink-muted" : "sr-only"
        }
      >
        {count === 0
          ? "No chats found"
          : `${count} ${count === 1 ? "chat" : "chats"} found`}
      </output>
      <ul aria-label="Chats found" className="flex flex-col gap-1">
        {found.map(({ job, message_id, snippet }) => {
          const current = job.id === currentID;
          return (
            <li key={job.id}>
              <Link
                to={messageAddress(job.id, message_id)}
                jam={job.jam}
                current={current}
                className={`flex flex-col gap-1 rounded-md px-3 py-2 text-small text-ink no-underline -outline-offset-2 ${current ? "bg-page" : "hover:bg-surface-hover"}`}
              >
                <span className="flex gap-3">
                  <span className="min-w-0 flex-1 truncate font-bold">
                    <Marked text={job.title} asked={read.asked} />
                  </span>
                  <span className="flex-none text-ink-muted tabular-nums">
                    {foundTime(job.updated_at, now)}
                  </span>
                </span>
                {snippet ? (
                  <span className="line-clamp-2 wrap-anywhere text-ink-muted">
                    <Marked text={snippet} asked={read.asked} />
                  </span>
                ) : null}
              </Link>
            </li>
          );
        })}
      </ul>
    </>
  );
}

function Marked({ text, asked }: { text: string; asked: string }) {
  return markedPieces(text, asked).map((piece, place) =>
    piece.found ? (
      <mark
        key={place}
        className="bg-transparent font-bold text-ink underline decoration-2 underline-offset-2"
      >
        {piece.text}
      </mark>
    ) : (
      piece.text
    ),
  );
}
