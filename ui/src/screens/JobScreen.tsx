import { useLayoutEffect, useRef, useState, type Ref } from "react";
import {
  conversation,
  waitingCheck,
  type Check,
  type Job,
  type Jobs,
  type JobsState,
  type OpenJob,
} from "../core/jobs";
import {
  isEnded,
  isPaused,
  pausedQuestion,
  queueLine,
  requestWords,
  statusLine,
} from "../core/words";
import { Banner } from "../parts/Banner";
import { Button } from "../parts/Button";
import { Conversation } from "../parts/Conversation";
import { Lid } from "../parts/Lid";
import { useNow } from "../parts/useNow";
import { MessageBox } from "../parts/MessageBox";
import { AskingBlock, RequestBlock } from "../parts/RequestBlock";
import { problemWords } from "./StartScreen";

interface JobScreenProps {
  state: JobsState;
  open: OpenJob;
  job: Job;
  jobs: Jobs;
  titleRef: Ref<HTMLHeadingElement>;
}

const nearTheEnd = 48;

function useStayingAtTheEnd() {
  const region = useRef<HTMLDivElement>(null);
  const request = useRef<HTMLDivElement>(null);
  const atEnd = useRef(true);
  useLayoutEffect(() => {
    if (!region.current || !atEnd.current) {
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
  titleRef,
}: JobScreenProps) {
  const now = useNow();
  const [ending, setEnding] = useState<"stop" | "markDone">();
  const [endProblem, setEndProblem] = useState<{
    headline: string;
    words: string;
  }>();
  const [answerProblem, setAnswerProblem] = useState<string>();
  const live = state.live[job.id];
  const turns = conversation(open.messages, open.checks, job, live);
  const asking = waitingCheck(open.checks, job);
  const { region, request, onScroll } = useStayingAtTheEnd();
  const latestReply = open.messages.findLast(
    (message) => message.role === "agent" && message.text !== "",
  );
  const ended = isEnded(job.status);

  const paused = isPaused(job);
  const queued =
    job.status === "queued" && state.settings
      ? queueLine(
          state.jobs.filter((each) => each.status === "running").length,
          state.settings.jobs_at_once,
        )
      : undefined;
  const asked = asking ? requestWords(asking).question : pausedQuestion;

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

  const answer = async (check: Check, chosen: "allowed" | "denied") => {
    const outcome = await jobs.answer(check, job.id, chosen);
    setAnswerProblem(outcome.ok ? undefined : problemWords(outcome.problem));
    if (outcome.ok) {
      region.current?.focus();
    }
  };

  return (
    <main
      data-jam={job.jam}
      className="relative flex min-h-0 min-w-0 flex-1 flex-col overflow-y-auto"
    >
      <div className="flex flex-none flex-col items-center px-5 py-4  wide:px-12 wide:pt-8">
        <div className="flex w-full max-w-measure flex-col gap-4">
          <header className="flex flex-wrap items-center gap-x-4 gap-y-3 wide:flex-nowrap wide:gap-x-6">
            <Lid status={job.status} size="heading" />
            <div className="flex min-w-0 flex-1 flex-col gap-1">
              <h1
                ref={titleRef}
                tabIndex={-1}
                className="text-ui font-bold wrap-anywhere wide:font-display wide:text-title-md"
              >
                {job.title}
              </h1>
              <p
                className={
                  job.status === "waiting"
                    ? "text-ui font-bold"
                    : "text-ui text-ink-muted"
                }
              >
                {statusLine(job.status, job.updated_at, now)}
              </p>
              <p className="text-small wrap-anywhere text-ink-muted tabular-nums">
                Chat {job.id} · {job.model}
              </p>
            </div>
            {job.status === "done" ? null : (
              <div className="flex basis-full flex-wrap gap-3 wide:flex-none wide:basis-auto">
                {job.status === "queued" ? null : (
                  <Button
                    type="button"
                    kind="secondary"
                    busy={ending === "markDone"}
                    unavailable={ending === "stop"}
                    onPress={() => void end("markDone")}
                  >
                    Mark as done
                  </Button>
                )}
                {ended ? null : (
                  <Button
                    type="button"
                    kind="secondary"
                    busy={ending === "stop"}
                    unavailable={ending === "markDone"}
                    onPress={() => void end("stop")}
                  >
                    Stop this chat
                  </Button>
                )}
              </div>
            )}
          </header>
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
      <section
        ref={region}
        tabIndex={0}
        aria-label="Conversation"
        className="relative flex min-h-lid-xl flex-1 flex-col items-center overflow-y-auto px-5 py-4 -outline-offset-4 wide:px-12"
        onScroll={onScroll}
      >
        <div className="flex w-full max-w-measure flex-col gap-6">
          <Conversation turns={turns} />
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
      <output className="sr-only">
        {asking || paused
          ? `This chat is waiting for you. ${asked}`
          : latestReply
            ? `JamJar said: ${latestReply.text}`
            : ""}
      </output>
      <div className="relative flex max-h-1/2 flex-none flex-col items-center overflow-y-auto px-5 py-4 wide:px-12">
        <div className="w-full max-w-measure">
          <MessageBox
            key={job.id}
            label={
              job.status === "waiting" && !asking
                ? "Reply to this chat"
                : "Add to this chat"
            }
            action="Send"
            hint={ended ? "A new message queues this chat again." : undefined}
            onSend={async (message) => {
              const outcome = await jobs.reply(job.id, message);
              return outcome.ok ? undefined : problemWords(outcome.problem);
            }}
          />
        </div>
      </div>
    </main>
  );
}
