import { CheckIcon, DotsThreeIcon, TrashIcon } from "@phosphor-icons/react";
import { useLayoutEffect, useRef, useState, type Ref } from "react";
import { fileLimits } from "../core/added-files";
import type { Drafts } from "../core/drafts";
import {
  conversation,
  waitingCheck,
  type ChatChoices,
  type Check,
  type Job,
  type Jobs,
  type JobsState,
  type JobOutcome,
  type OpenJob,
} from "../core/jobs";
import {
  isPaused,
  pausedQuestion,
  queueLine,
  requestWords,
  statusLine,
} from "../core/words";
import { Banner } from "../parts/Banner";
import { useAgentName } from "../parts/AgentName";
import { Dialog } from "../parts/Dialog";
import { Conversation } from "../parts/Conversation";
import { NoteRequestBlock } from "../parts/NoteRequestBlock";
import { Lid } from "../parts/Lid";
import { useNow } from "../parts/useNow";
import { Panel, PanelRow } from "../parts/Panel";
import { MessageBox } from "../parts/MessageBox";
import { SpokenReply } from "../parts/Reply";
import { AskingBlock, RequestBlock } from "../parts/RequestBlock";
import {
  ChatModel,
  ChatMemory,
  ChatPermissions,
  MemorySwitch,
  PermissionSwitches,
  showsShield,
} from "./ChatControls";
import { problemWords } from "./StartScreen";

interface JobScreenProps {
  state: JobsState;
  open: OpenJob;
  job: Job;
  jobs: Jobs;
  drafts: Drafts;
  found?: number;
  titleRef: Ref<HTMLHeadingElement>;
  onDeleted: () => void;
}

const nearTheEnd = 48;

const aboveTheFound = 16;

function useStayingAtTheEnd(found: number | undefined) {
  const region = useRef<HTMLDivElement>(null);
  const request = useRef<HTMLDivElement>(null);
  const atEnd = useRef(true);
  const reached = useRef<number>(undefined);
  useLayoutEffect(() => {
    if (!region.current) {
      return;
    }
    if (found !== reached.current) {
      reached.current = found;
      const message = region.current.querySelector(`[data-message="${found}"]`);
      if (message) {
        atEnd.current = false;
        region.current.scrollTop +=
          message.getBoundingClientRect().top -
          region.current.getBoundingClientRect().top -
          aboveTheFound;
      }
    }
    if (!atEnd.current) {
      return;
    }
    region.current.scrollTop = region.current.scrollHeight;
    const asked = request.current?.getBoundingClientRect();
    const shown = region.current.getBoundingClientRect();
    if (asked && asked.top < shown.top) {
      region.current.scrollTop -= shown.top - asked.top;
    }
  });
  return {
    region,
    request,
    onScroll() {
      if (region.current) {
        const { scrollHeight, scrollTop, clientHeight } = region.current;
        atEnd.current = scrollHeight - scrollTop - clientHeight < nearTheEnd;
      }
    },
  };
}

export function JobScreen({
  state,
  open,
  job,
  jobs,
  drafts,
  found,
  titleRef,
  onDeleted,
}: JobScreenProps) {
  const name = useAgentName();
  const now = useNow();
  const [ending, setEnding] = useState<"stop" | "markDone">();
  const [endProblem, setEndProblem] = useState<{
    headline: string;
    words: string;
  }>();
  const [deleting, setDeleting] = useState<"asking" | "busy">();
  const [answerProblem, setAnswerProblem] = useState<string>();
  const live = state.live[job.id];
  const turns = conversation(
    open.messages,
    open.checks,
    job,
    live,
    open.replies,
  );
  const asking = waitingCheck(open.checks, job);
  const { region, request, onScroll } = useStayingAtTheEnd(found);
  const latestReply = open.messages.findLast(
    (message) => message.role === "agent" && message.text !== "",
  );
  const waiting = job.status === "waiting" && !asking;

  const paused = isPaused(job);
  const queued =
    job.status === "queued" && state.settings
      ? queueLine(
          state.jobs.filter((each) => each.status === "running").length,
          state.settings.numbers.jobs_at_once.value,
        )
      : undefined;
  const asked = asking ? requestWords(asking).question : pausedQuestion;

  const change = async (choices: ChatChoices) => {
    const outcome = await jobs.changeChat(job.id, choices);
    return outcome.ok ? undefined : problemWords(outcome.problem);
  };

  const switchPermission = async (choices: ChatChoices) => {
    const words = await change(choices);
    setEndProblem(
      words === undefined
        ? undefined
        : { headline: "JamJar could not change what this chat can do.", words },
    );
    return words;
  };

  const canEnd = job.status !== "done" && job.status !== "queued";

  const end = async (how: "stop" | "markDone") => {
    setEnding(how);
    const outcome = await jobs[how](job.id);
    setEnding(undefined);
    if (outcome.ok || outcome.problem === "job_already_ended") {
      setEndProblem(undefined);
      region.current?.focus();
      return;
    }
    setEndProblem({
      headline:
        how === "stop"
          ? "JamJar could not stop this chat."
          : "JamJar could not mark this chat as done.",
      words: problemWords(outcome.problem),
    });
  };

  const remove = async () => {
    setDeleting("busy");
    const outcome = await jobs.remove(job.id);
    if (outcome.ok) {
      onDeleted();
      return;
    }
    setDeleting(undefined);
    setEndProblem({
      headline: "JamJar could not delete this chat.",
      words: problemWords(outcome.problem),
    });
  };

  const changeReplies = async (
    headline: string,
    calling: Promise<JobOutcome>,
  ) => {
    const outcome = await calling;
    setEndProblem(
      outcome.ok
        ? undefined
        : { headline, words: problemWords(outcome.problem) },
    );
    return outcome.ok;
  };

  const regenerate = async () => {
    if (
      await changeReplies(
        "JamJar could not regenerate this reply.",
        jobs.regenerate(job.id),
      )
    ) {
      region.current?.focus();
    }
  };

  const answer = async (check: Check, chosen: "allowed" | "denied") => {
    const outcome = await jobs.answer(check, job.id, chosen);
    setAnswerProblem(outcome.ok ? undefined : problemWords(outcome.problem));
    if (outcome.ok) {
      region.current?.focus();
    }
  };

  const answerNote = async (id: number, chosen: "allowed" | "denied") => {
    const outcome = await jobs.changeMemory({
      kind: "answer",
      id,
      answer: chosen,
    });
    if (!outcome.ok) {
      return problemWords(outcome.problem);
    }
    region.current?.focus();
    return undefined;
  };

  return (
    <main
      data-jam={job.jam}
      className="relative flex min-h-0 min-w-0 flex-1 flex-col overflow-y-auto"
    >
      <header className="flex min-h-control-lg flex-none flex-wrap items-center gap-x-3 gap-y-1 border-b-2 border-hairline py-1 pr-2 pl-4 wide:min-h-16 wide:flex-nowrap wide:py-2 wide:pr-5 wide:pl-6">
        <span title={statusLine(job.status, job.updated_at, now)}>
          <Lid status={job.status} size="heading" />
        </span>
        <h1
          ref={titleRef}
          tabIndex={-1}
          className="min-w-0 flex-1 basis-number text-ui font-bold wrap-anywhere wide:text-title-xs"
        >
          {job.title}
          <span className="sr-only">
            , {statusLine(job.status, job.updated_at, now)}
          </span>
        </h1>
        <div className="ml-auto flex max-w-field min-w-0 items-center gap-2">
          <div
            className={`flex-none ${showsShield(job) ? "" : "max-wide:hidden"}`}
          >
            {state.settings ? (
              <ChatPermissions
                chat={job}
                settings={state.settings}
                onChange={switchPermission}
              />
            ) : null}
          </div>
          <div className={`flex-none ${job.memory ? "max-wide:hidden" : ""}`}>
            <ChatMemory on={job.memory} onChange={switchPermission} />
          </div>
          <div className="flex min-w-0 max-wide:hidden">
            <ChatModel
              jobs={jobs}
              state={state}
              model={job.model}
              level={job.thinking}
              onChange={change}
            />
          </div>
          <div className="flex-none">
            <Panel
              name="More for this chat"
              width="menu"
              face={
                <DotsThreeIcon
                  weight="bold"
                  className="size-5"
                  aria-hidden="true"
                />
              }
            >
              {(close) => (
                <>
                  <div className="px-3 wide:hidden">
                    {state.settings ? (
                      <PermissionSwitches
                        chat={job}
                        settings={state.settings}
                        onChange={switchPermission}
                      />
                    ) : null}
                    <MemorySwitch on={job.memory} onChange={switchPermission} />
                  </div>
                  <hr className="my-1 border-t-2 border-hairline wide:hidden" />
                  {canEnd ? (
                    <PanelRow
                      icon={CheckIcon}
                      onPress={() => {
                        close();
                        void end("markDone");
                      }}
                    >
                      Mark as done
                    </PanelRow>
                  ) : null}
                  <PanelRow
                    icon={TrashIcon}
                    danger
                    onPress={() => {
                      close();
                      setDeleting("asking");
                    }}
                  >
                    Delete this chat
                  </PanelRow>
                </>
              )}
            </Panel>
          </div>
        </div>
      </header>
      {endProblem || answerProblem || state.connectionLost ? (
        <div className="flex flex-none flex-col items-center px-3 pt-3 wide:px-10">
          <div className="flex w-full max-w-conversation flex-col gap-3">
            {endProblem ? (
              <Banner headline={endProblem.headline}>{endProblem.words}</Banner>
            ) : null}
            {answerProblem ? (
              <Banner headline="JamJar could not take that answer.">
                {answerProblem}
              </Banner>
            ) : null}
            {state.connectionLost ? (
              <output className="block rounded-md bg-ink px-5 py-3 text-ui text-on-ink">
                <strong className="font-bold">
                  The live connection dropped.
                </strong>{" "}
                What you see may be out of date. Trying again.
              </output>
            ) : null}
          </div>
        </div>
      ) : null}
      <section
        ref={region}
        tabIndex={0}
        aria-label="Conversation"
        className="relative flex min-h-lid-xl flex-1 flex-col items-center overflow-y-auto p-4  -outline-offset-4 wide:px-10 wide:py-6"
        onScroll={onScroll}
      >
        <div className="flex w-full max-w-conversation flex-col gap-4 wide:gap-5">
          <Conversation
            turns={turns}
            found={found}
            folds={state.settings?.fold_steps ?? true}
            busy={
              job.status === "running" ||
              job.status === "queued" ||
              asking !== undefined
            }
            onCopyFail={() =>
              setEndProblem({
                headline: "JamJar could not copy this reply.",
                words:
                  "Browsers let a page copy only over HTTPS or on localhost. Select the text and copy it yourself.",
              })
            }
            onRegenerate={() => void regenerate()}
            onShowReply={(reply, place) =>
              void changeReplies(
                "JamJar could not show that reply.",
                jobs.showReply(job.id, reply.message_id, place),
              )
            }
          />
          {state.memory.waiting
            .filter(({ job_id }) => job_id === job.id)
            .map((noted) => (
              <NoteRequestBlock
                key={noted.id}
                request={noted}
                notes={state.memory.notes}
                onAnswer={(chosen) => answerNote(noted.id, chosen)}
              />
            ))}
          {asking ? (
            <div ref={request}>
              <RequestBlock
                key={asking.id}
                check={asking}
                onAnswer={(chosen) => answer(asking, chosen)}
              />
            </div>
          ) : null}
          {paused ? (
            <div ref={request}>
              <AskingBlock question={pausedQuestion}>
                <p className="text-body">{job.status_note}</p>
              </AskingBlock>
            </div>
          ) : null}
          {queued ? (
            <p className="max-w-prose text-body text-ink-muted">{queued}</p>
          ) : null}
          {job.status_note && !asking && !paused ? (
            job.status === "failed" ? (
              <Banner headline="This chat failed.">{job.status_note}</Banner>
            ) : (
              <p className="max-w-prose text-body text-ink-muted">
                {job.status_note}
              </p>
            )
          ) : null}
        </div>
      </section>
      {deleting ? (
        <Dialog
          title="Delete this chat?"
          keep="Keep it"
          remove="Delete this chat"
          busy={deleting === "busy"}
          onKeep={() => setDeleting(undefined)}
          onRemove={() => void remove()}
        >
          Its messages and files can’t be brought back. Notes it added to memory
          stay.
        </Dialog>
      ) : null}
      <output className="sr-only">
        {asking || paused ? (
          `This chat is waiting for you. ${asked}`
        ) : latestReply ? (
          <>
            {name} said: <SpokenReply text={latestReply.text} />
          </>
        ) : null}
      </output>
      <div className="relative flex max-h-1/2 flex-none flex-col items-center overflow-y-auto px-3 pt-1 pb-3 wide:px-10 wide:pb-5">
        <div className="w-full max-w-conversation">
          <MessageBox
            key={job.id}
            label={waiting ? "Reply to this chat" : "Add to this chat"}
            prompt={waiting ? "Reply to this chat" : undefined}
            action="Send"
            stopping={ending === "stop"}
            onStop={
              job.status === "running" || job.status === "queued"
                ? () => void end("stop")
                : undefined
            }
            drafts={drafts}
            chat={job.id}
            takes={
              job.commands && state.settings
                ? fileLimits(state.settings)
                : undefined
            }
            onSend={async (message, files) => {
              const outcome = await jobs.reply(job.id, message, files);
              return outcome.ok ? undefined : problemWords(outcome.problem);
            }}
          />
        </div>
      </div>
    </main>
  );
}
