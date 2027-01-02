import { ApiError, readAnswer, type Api } from "./api";
import { emptyMemory, noteCall, type Memory, type NoteChange } from "./memory";
import type { Store } from "./store";

export type JobStatus =
  "queued" | "running" | "waiting" | "done" | "failed" | "stopped";

export function isEnded(status: JobStatus): boolean {
  return status === "done" || status === "failed" || status === "stopped";
}

export type ReplyStyle = "visual" | "text";
export type InternetLevel = "offline" | "limited" | "full";

export interface Job {
  id: string;
  title: string;
  status: JobStatus;
  status_note: string;
  model: string;
  thinking: string;
  safety_check: boolean;
  web: boolean;
  commands: boolean;
  memory: boolean;
  internet: InternetLevel;
  opened_sites: string[];
  jam: string;
  created_at: string;
  updated_at: string;
}

export function needsOwner({ status }: Job): boolean {
  return status === "waiting" || status === "failed";
}

export function needingOwner(jobs: Job[]): Job[] {
  const waiting = ({ status }: Job) => Number(status === "waiting");
  return jobs.filter(needsOwner).toSorted((a, b) => waiting(b) - waiting(a));
}

export const commandTool = "run_command";
export const siteTool = "open_site";

export interface Step {
  id: string;
  description: string;
  command: string;
  note?: boolean;
}

export interface AddedFile {
  id: string;
  name: string;
  size: number;
  added: boolean;
}

export interface Message {
  id: number;
  role: "owner" | "agent" | "tool";
  text: string;
  thinking?: string;
  created_at: string;
  files?: AddedFile[];
  steps?: Step[];
  step_id?: string;
  failed?: boolean;
  skipped?: boolean;
}

export interface Check {
  id: number;
  message_id: number;
  step_id: string;
  tool: string;
  call: string;
  reason: string;
  verdict: "allowed" | "refused" | "unclear" | "unchecked";
  note: string;
  waiting: boolean;
  answer: "" | "allowed" | "denied";
  created_at: string;
}

export interface ShownReply {
  message_id: number;
  place: number;
  count: number;
  started_at: string;
}

export type NumberName =
  | "jobs_at_once"
  | "pause_after"
  | "title_minutes"
  | "command_seconds"
  | "step_output"
  | "search_results"
  | "largest_file_mb"
  | "files_per_message"
  | "keep_unsent_hours"
  | "web_results"
  | "page_seconds"
  | "page_text"
  | "reply_length"
  | "reply_wait_seconds"
  | "retries"
  | "ask_after_refusals"
  | "note_length"
  | "memory_size"
  | "session_hours"
  | "wrong_passwords"
  | "password_wait_minutes"
  | "shortest_password"
  | "heading_chats";

export type HeadingTime =
  "heading_morning" | "heading_afternoon" | "heading_evening" | "heading_night";

export interface NumberSetting {
  value: number;
  start: number;
  least: number;
  most: number;
}

export interface Settings {
  default_model: string;
  default_model_thinking: string;
  classifier_model: string;
  classifier_model_thinking: string;
  classifier_strictness: "lenient" | "balanced" | "strict";
  web_access: boolean;
  fold_steps: boolean;
  classifier_relaxed_about: string;
  classifier_strict_about: string;
  check_commands: boolean;
  title_model: string;
  title_model_thinking: string;
  automatic_summaries: boolean;
  owner_name: string;
  instructions: string;
  default_instructions: string;
  title_instructions: string;
  default_title_instructions: string;
  service_name: string;
  agent_name: string;
  logo: string;
  heading_model: string;
  heading_model_thinking: string;
  suggested_heading: boolean;
  heading_morning: string;
  heading_afternoon: string;
  heading_evening: string;
  heading_night: string;
  time_zone: string;
  starting_times: Record<HeadingTime, string>;
  home_question: string;
  new_chat_web: boolean;
  new_chat_safety_check: boolean;
  new_chat_commands: boolean;
  new_chat_memory: boolean;
  reply_style: ReplyStyle;
  new_chat_internet: InternetLevel;
  numbers: Record<NumberName, NumberSetting>;
}

export type SettingsChange = Partial<
  Omit<Settings, "numbers" | "starting_times" | "logo">
> & {
  numbers?: Partial<Record<NumberName, number>>;
};

export interface Provider {
  id: string;
  name: string;
  needs: "key" | "address";
  state: "off" | "on" | "unreadable";
  address?: string;
}

export interface LiveText {
  source: "thinking" | "reply" | "command";
  text: string;
  thinking?: string;
}

export type LiveEvent =
  | { type: "job"; job: Job }
  | { type: "message"; job_id: string; message: Message }
  | { type: "check"; job_id: string; check: Check }
  | {
      type: "live";
      job_id: string;
      source: LiveText["source"];
      text: string;
      start?: boolean;
    }
  | { type: "notes" }
  | { type: "deleted"; job_id: string }
  | { type: "replies"; job_id: string }
  | { type: "heading"; heading: string };

export interface Found {
  job: Job;
  message_id?: number;
  snippet: string;
}

export interface OpenJob {
  id: string;
  reading: "reading" | "ready" | "missing" | "failed";
  messages: Message[];
  checks: Check[];
  replies: ShownReply[];
}

export interface JobsState {
  jobs: Job[];
  deleted: ReadonlySet<string>;
  olderBefore?: string;
  reading: "reading" | "ready" | "failed";
  settings?: Settings;
  heading: string;
  providers: Provider[];
  providersSaved: number;
  memory: Memory;
  open?: OpenJob;
  live: Record<string, LiveText>;
  connectionLost: boolean;
}

export const emptyJobs: JobsState = {
  jobs: [],
  deleted: new Set(),
  reading: "reading",
  heading: "",
  providers: [],
  providersSaved: 0,
  memory: emptyMemory,
  live: {},
  connectionLost: false,
};

export type JobProblem =
  | "no_default_model"
  | "provider_not_configured"
  | "invalid_request"
  | "job_already_ended"
  | "check_not_waiting"
  | "file_too_large"
  | "file_not_found"
  | "commands_off"
  | "job_busy"
  | "reply_not_found"
  | "memory_full"
  | "note_known"
  | "note_not_found"
  | "failed"
  | "unreachable";

export type JobOutcome = { ok: true } | { ok: false; problem: JobProblem };
export type StartOutcome =
  { ok: true; id: string } | { ok: false; problem: JobProblem };

export type UploadOutcome =
  { ok: true; file: AddedFile } | { ok: false; problem: JobProblem };

export type Uploader = (
  address: string,
  file: File,
  onProgress: (sent: number) => void,
  signal: AbortSignal,
) => Promise<Response>;

export interface Thinking {
  levels: string[];
  default: string;
}

export interface ChatChoices {
  model?: string;
  thinking?: string;
  safety_check?: boolean;
  web?: boolean;
  commands?: boolean;
  memory?: boolean;
  internet?: InternetLevel;
}

export interface Instruction {
  text: string;
  own: boolean;
}

export type OwnRules = Pick<
  Settings,
  "classifier_relaxed_about" | "classifier_strict_about"
>;

export interface Jobs {
  load(): Promise<void>;
  loadOlder(): Promise<JobOutcome>;
  open(id: string): Promise<void>;
  leave(): void;
  hear(event: LiveEvent): void;
  connection(lost: boolean): void;
  start(
    message: string,
    files: string[],
    choices: ChatChoices,
  ): Promise<StartOutcome>;
  reply(id: string, message: string, files: string[]): Promise<JobOutcome>;
  changeChat(id: string, choices: ChatChoices): Promise<JobOutcome>;
  upload(
    file: File,
    onProgress: (sent: number) => void,
    signal: AbortSignal,
  ): Promise<UploadOutcome>;
  removeUpload(id: string): Promise<JobOutcome>;
  regenerate(id: string): Promise<JobOutcome>;
  showReply(id: string, message: number, place: number): Promise<JobOutcome>;
  stop(id: string): Promise<JobOutcome>;
  markDone(id: string): Promise<JobOutcome>;
  remove(id: string): Promise<JobOutcome>;
  answer(
    check: Check,
    jobID: string,
    answer: "allowed" | "denied",
  ): Promise<JobOutcome>;
  saveSettings(change: SettingsChange): Promise<JobOutcome>;
  saveLogo(picture: string): Promise<JobOutcome>;
  removeLogo(): Promise<JobOutcome>;
  saveProvider(id: string, value: string): Promise<JobOutcome>;
  removeProvider(id: string): Promise<JobOutcome>;
  models(provider: string): Promise<string[] | undefined>;
  thinking(model: string): Promise<Thinking | undefined>;
  instructions(): Promise<Instruction[] | undefined>;
  changeMemory(change: NoteChange): Promise<JobOutcome>;
  search(asked: string): Promise<Found[] | undefined>;
  clear(): void;
}

const placeOf = ({ updated_at, id }: Job) => `${updated_at},${id}`;

function withJob(jobs: Job[], job: Job): Job[] {
  return [...jobs.filter((each) => each.id !== job.id), job].toSorted((a, b) =>
    placeOf(a) < placeOf(b) ? 1 : -1,
  );
}

function merged<Row extends { id: number }>(rows: Row[], more: Row[]): Row[] {
  const byID = new Map([...rows, ...more].map((row) => [row.id, row]));
  return [...byID.values()].toSorted((a, b) => a.id - b.id);
}

function without(live: JobsState["live"], id: string): JobsState["live"] {
  return Object.fromEntries(Object.entries(live).filter(([key]) => key !== id));
}

function problemOf(error: unknown): JobProblem {
  if (!(error instanceof ApiError)) {
    return "unreachable";
  }
  if (error.status === 413) {
    return "file_too_large";
  }
  switch (error.code) {
    case "no_default_model":
    case "provider_not_configured":
    case "invalid_request":
    case "job_already_ended":
    case "check_not_waiting":
    case "file_not_found":
    case "commands_off":
    case "job_busy":
    case "reply_not_found":
    case "memory_full":
    case "note_known":
    case "note_not_found":
      return error.code;
  }
  return "failed";
}

async function attempt(act: () => Promise<void>): Promise<JobOutcome> {
  try {
    await act();
  } catch (error) {
    return { ok: false, problem: problemOf(error) };
  }
  return { ok: true };
}

async function unlessItFails<Answer>(
  read: () => Promise<Answer>,
): Promise<Answer | undefined> {
  try {
    return await read();
  } catch {
    return undefined;
  }
}

type Heard = Pick<OpenJob, "messages" | "checks">;

const nothingHeard: Heard = { messages: [], checks: [] };

export function createJobs(
  api: Api,
  uploader: Uploader,
  store: Store<JobsState>,
  onSignedOut: () => void,
): Jobs {
  const heardWhileReading = new Map<string, Job>();
  const removing = new Set<string>();
  let readings = 0;
  let heardSinceAsking = { ...nothingHeard };
  let headingsHeard = 0;
  let memoryAsked = 0;
  let memoryKept = 0;
  let readBackTo: string | undefined;

  const change = (part: Partial<JobsState>) =>
    store.set({ ...store.get(), ...part });

  const signedIn = async <Answer>(
    ask: () => Promise<Answer>,
  ): Promise<Answer> => {
    try {
      return await ask();
    } catch (error) {
      if (error instanceof ApiError && error.code === "not_signed_in") {
        onSignedOut();
      }
      throw error;
    }
  };

  const call = <Answer>(...request: Parameters<Api["call"]>) =>
    signedIn(() => api.call<Answer>(...request));

  const reading = async (read: () => Promise<void>) => {
    readings++;
    try {
      await read();
    } finally {
      readings--;
      if (readings === 0) {
        heardWhileReading.clear();
      }
    }
  };

  const keepRead = (read: Job[]) => {
    change({
      jobs: read
        .filter((job) => !store.get().deleted.has(job.id))
        .map((job) => heardWhileReading.get(job.id) ?? job)
        .reduce(withJob, store.get().jobs),
    });
  };

  const keepJob = (job: Job) => {
    if (store.get().deleted.has(job.id)) {
      return;
    }
    const { jobs, live } = store.get();
    change({
      jobs: withJob(jobs, job),
      live: job.status === "running" ? live : without(live, job.id),
    });
  };

  const dropJobs = (ids: string[]) => {
    const { jobs, live, open, deleted } = store.get();
    change({
      deleted: new Set([...deleted, ...ids]),
      jobs: jobs.filter((job) => !ids.includes(job.id)),
      live: ids.reduce(without, live),
      open:
        open && ids.includes(open.id)
          ? {
              id: open.id,
              reading: "missing",
              messages: [],
              checks: [],
              replies: [],
            }
          : open,
    });
  };

  const readPage = async (before?: string) => {
    const page = await call<{ jobs: Job[]; more: boolean; needs_you?: Job[] }>(
      "GET",
      before === undefined ? "/api/jobs" : `/api/jobs?before=${before}`,
    );
    const oldest = page.jobs.at(-1);
    const last = oldest && placeOf(oldest);
    return {
      jobs: [...page.jobs, ...(page.needs_you ?? [])],
      next: page.more ? last : undefined,
      last,
    };
  };

  const readBack = async () => {
    const jobs: Job[] = [];
    let page = await readPage();
    jobs.push(...page.jobs);
    while (page.next && page.next > (readBackTo ?? page.next)) {
      page = await readPage(page.next);
      jobs.push(...page.jobs);
    }
    return { jobs, next: page.next };
  };

  const changeJob = (...request: Parameters<Api["call"]>) =>
    reading(async () => {
      const { job } = await call<{ job: Job }>(...request);
      keepJob(heardWhileReading.get(job.id) ?? job);
    });

  const end = (id: string, how: "stop" | "done") =>
    attempt(() => changeJob("POST", `/api/jobs/${id}/${how}`));

  const keepMemory = async (...request: Parameters<Api["call"]>) => {
    memoryAsked++;
    const asked = memoryAsked;
    const memory = await call<Memory>(...request);
    if (asked > memoryKept) {
      memoryKept = asked;
      change({ memory });
    }
  };

  const changeProvider = (
    method: "PUT" | "DELETE",
    id: string,
    body?: { value: string },
  ) =>
    attempt(async () => {
      const { providers } = await call<{ providers: Provider[] }>(
        method,
        `/api/providers/${id}`,
        body,
      );
      change({
        providers,
        providersSaved: store.get().providersSaved + 1,
      });
    });

  const readOpen = (id: string) =>
    reading(async () => {
      if (store.get().open?.id !== id) {
        change({
          open: {
            id,
            reading: "reading",
            messages: [],
            checks: [],
            replies: [],
          },
        });
      }
      const heard = { ...nothingHeard };
      heardSinceAsking = heard;
      const finish = (reached: Partial<OpenJob>) => {
        const { open } = store.get();
        if (open?.id === id && heardSinceAsking === heard) {
          change({ open: { ...open, ...reached } });
        }
      };
      try {
        const answer = await call<{
          job: Job;
          messages: Message[];
          checks?: Check[];
          replies?: ShownReply[];
        }>("GET", `/api/jobs/${id}`);
        keepRead([answer.job]);
        finish({
          reading: "ready",
          messages: merged(answer.messages, heard.messages),
          checks: merged(answer.checks ?? [], heard.checks),
          replies: answer.replies ?? [],
        });
      } catch (error) {
        const missing =
          error instanceof ApiError && error.code === "job_not_found";
        if (missing) {
          dropJobs([id]);
        }
        finish({ reading: missing ? "missing" : "failed" });
      }
    });

  const changeLogo = (method: "PUT" | "DELETE", body?: unknown) =>
    attempt(async () => {
      const answer = await call<{ settings: Settings }>(
        method,
        "/api/logo",
        body,
      );
      change({ settings: answer.settings });
    });

  return {
    load: () =>
      reading(async () => {
        const heardBefore = headingsHeard;
        const known = store.get().jobs;
        try {
          const [list, settings, { providers }] = await Promise.all([
            readBack(),
            call<{ settings: Settings; heading?: string }>(
              "GET",
              "/api/settings",
            ),
            call<{ providers: Provider[] }>("GET", "/api/providers"),
            keepMemory("GET", "/api/notes"),
          ]);
          const { jobs: read, next: oldest = "" } = list;
          dropJobs(
            known
              .filter(
                (job) =>
                  placeOf(job) > oldest &&
                  !heardWhileReading.has(job.id) &&
                  !read.some(({ id }) => id === job.id),
              )
              .map(({ id }) => id),
          );
          keepRead(read);
          change({
            reading: "ready",
            olderBefore: list.next,
            settings: settings.settings,
            heading:
              headingsHeard === heardBefore
                ? (settings.heading ?? "")
                : store.get().heading,
            providers,
          });
        } catch {
          change({ reading: "failed" });
        }
      }),
    loadOlder: () =>
      attempt(() =>
        reading(async () => {
          const page = await readPage(store.get().olderBefore);
          readBackTo = page.last ?? readBackTo;
          keepRead(page.jobs);
          change({ olderBefore: page.next });
        }),
      ),
    open: readOpen,
    leave: () => change({ open: undefined }),
    hear(event) {
      switch (event.type) {
        case "job":
          if (readings > 0) {
            heardWhileReading.set(event.job.id, event.job);
          }
          keepJob(event.job);
          return;
        case "message": {
          const { open, live } = store.get();
          if (open?.id === event.job_id) {
            heardSinceAsking.messages = merged(heardSinceAsking.messages, [
              event.message,
            ]);
          }
          change({
            open:
              open?.id === event.job_id
                ? {
                    ...open,
                    messages: merged(open.messages, [event.message]),
                  }
                : open,
            live:
              event.message.role === "owner"
                ? live
                : without(live, event.job_id),
          });
          return;
        }
        case "check": {
          const { open } = store.get();
          if (open?.id === event.job_id) {
            heardSinceAsking.checks = merged(heardSinceAsking.checks, [
              event.check,
            ]);
            change({
              open: { ...open, checks: merged(open.checks, [event.check]) },
            });
          }
          return;
        }
        case "heading":
          headingsHeard++;
          change({ heading: event.heading });
          return;
        case "deleted":
          if (!removing.has(event.job_id)) {
            dropJobs([event.job_id]);
          }
          return;
        case "replies":
          if (store.get().open?.id === event.job_id) {
            void readOpen(event.job_id);
          }
          return;
        case "notes":
          void attempt(() => keepMemory("GET", "/api/notes"));
          return;
        case "live": {
          const { live } = store.get();
          const last = live[event.job_id];
          const before = event.start ? "" : (last?.text ?? "");
          const startedAfter =
            last?.source === "thinking" ? last.text : undefined;
          const thinking = event.start ? startedAfter : last?.thinking;
          change({
            live: {
              ...live,
              [event.job_id]: {
                source: event.source,
                text: before + event.text,
                thinking: event.source === "reply" ? thinking : undefined,
              },
            },
          });
        }
      }
    },
    connection: (connectionLost) => change({ connectionLost }),
    async start(message, files, choices) {
      try {
        const { job } = await call<{ job: Job }>("POST", "/api/jobs", {
          message,
          files,
          ...choices,
        });
        if (!store.get().jobs.some((each) => each.id === job.id)) {
          keepJob(job);
        }
        return { ok: true, id: job.id };
      } catch (error) {
        return { ok: false, problem: problemOf(error) };
      }
    },
    reply: (id, message, files) =>
      attempt(async () => {
        await call("POST", `/api/jobs/${id}/messages`, { message, files });
      }),
    changeChat: (id, choices) =>
      attempt(() => changeJob("PUT", `/api/jobs/${id}`, choices)),
    async upload(file, onProgress, signal) {
      try {
        const answer = await signedIn(async () =>
          readAnswer<{ file: AddedFile }>(
            await uploader(
              `/api/uploads?name=${encodeURIComponent(file.name)}`,
              file,
              onProgress,
              signal,
            ),
          ),
        );
        return { ok: true, file: answer.file };
      } catch (error) {
        return { ok: false, problem: problemOf(error) };
      }
    },
    removeUpload: (id) =>
      attempt(() => call<void>("DELETE", `/api/uploads/${id}`)),
    regenerate: (id) =>
      attempt(() => changeJob("POST", `/api/jobs/${id}/regenerate`)),
    showReply: (id, message, place) =>
      attempt(() =>
        changeJob("PUT", `/api/jobs/${id}/replies/${message}`, { place }),
      ),
    stop: (id) => end(id, "stop"),
    markDone: (id) => end(id, "done"),
    remove: (id) =>
      attempt(async () => {
        removing.add(id);
        try {
          await call<void>("DELETE", `/api/jobs/${id}`);
        } catch (error) {
          if (!(error instanceof ApiError && error.code === "job_not_found")) {
            throw error;
          }
        } finally {
          removing.delete(id);
        }
        dropJobs([id]);
      }),
    answer: (check, jobID, answer) =>
      attempt(() =>
        changeJob("POST", `/api/jobs/${jobID}/checks/${check.id}`, {
          answer,
        }),
      ),
    saveSettings: (asked) =>
      attempt(async () => {
        const answer = await call<{ settings: Settings }>(
          "PUT",
          "/api/settings",
          asked,
        );
        change({ settings: answer.settings });
        if (asked.numbers?.note_length || asked.numbers?.memory_size) {
          await keepMemory("GET", "/api/notes");
        }
      }),
    saveLogo: (picture) => changeLogo("PUT", { picture }),
    removeLogo: () => changeLogo("DELETE"),
    saveProvider: (id, value) => changeProvider("PUT", id, { value }),
    removeProvider: (id) => changeProvider("DELETE", id),
    models: (provider) =>
      unlessItFails(async () => {
        const answer = await call<{ models: string[] }>(
          "GET",
          `/api/providers/${provider}/models`,
        );
        return answer.models;
      }),
    thinking: (model) =>
      unlessItFails(() =>
        call<Thinking>(
          "GET",
          `/api/thinking?model=${encodeURIComponent(model)}`,
        ),
      ),
    instructions: () =>
      unlessItFails(async () => {
        const answer = await call<{ instructions: Instruction[] }>(
          "GET",
          "/api/safety-check/instructions",
        );
        return answer.instructions;
      }),
    changeMemory: (asked) => attempt(() => keepMemory(...noteCall(asked))),
    search: (asked) =>
      unlessItFails(async () => {
        const answer = await call<{ results: Found[] }>(
          "GET",
          `/api/search?q=${encodeURIComponent(asked)}`,
        );
        return answer.results;
      }),
    clear() {
      readBackTo = undefined;
      store.set(emptyJobs);
    },
  };
}

export interface ShownStep extends Step {
  state:
    | "done"
    | "failed"
    | "skipped"
    | "working"
    | "waiting"
    | "next"
    | "unfinished";
  output?: string;
  check?: Check;
}

export interface AgentPart {
  key: number;
  text: string;
  thoughts?: string;
  steps: ShownStep[];
}

export type Turn =
  | { key: number; who: "owner"; text: string; files: AddedFile[] }
  | {
      key: number | "writing" | `after-${number}`;
      who: "agent";
      parts: AgentPart[];
      writing?: string;
      thinking?: true;
      thoughts?: string;
      took?: number;
      reply?: ShownReply;
    };

type AgentTurn = Extract<Turn, { who: "agent" }>;

export function splitAnswer({ parts }: AgentTurn) {
  const lastAtWork = parts.findLastIndex((part) => part.steps.length > 0);
  const work = parts.slice(0, lastAtWork + 1);
  const answer = parts.slice(lastAtWork + 1);
  const text = answer
    .map((part) => part.text)
    .filter((words) => words !== "")
    .join("\n\n");
  return { work, answer, text: text || (work.at(-1)?.text ?? "") };
}

interface WorkSpan {
  from: number;
  to: number;
  steps: ShownStep[];
}

export function waitingCheck(checks: Check[], job: Job): Check | undefined {
  return job.status === "waiting"
    ? checks.find((check) => check.waiting)
    : undefined;
}

function thoughtsIn(thinking = ""): string | undefined {
  return thinking.trim() || undefined;
}

export function conversation(
  messages: Message[],
  checks: Check[],
  job: Job,
  live: LiveText | undefined,
  replies: ShownReply[] = [],
): Turn[] {
  const turns: Turn[] = [];
  const replyTo = (turn: Turn | undefined) =>
    replies.find((reply) => reply.message_id === turn?.key);
  const agentTurn = (key: number | "writing") => {
    const last = turns[turns.length - 1];
    if (last?.who === "agent") {
      return last;
    }
    const started = {
      key,
      who: "agent" as const,
      parts: [],
      writing: undefined,
      reply: replyTo(last),
    };
    turns.push(started);
    return started as AgentTurn;
  };
  const shown: ShownStep[] = [];
  let askedAt: number | undefined;
  const worked = new Map<AgentTurn, WorkSpan>();
  const emptyTurn = (after: number, reply?: ShownReply) =>
    turns.push({ key: `after-${after}`, who: "agent", parts: [], reply });
  for (const message of messages) {
    const at = Date.parse(message.created_at);
    switch (message.role) {
      case "owner": {
        const last = turns.at(-1);
        const unanswered = last?.who === "owner" ? replyTo(last) : undefined;
        if (unanswered && unanswered.count > 1) {
          emptyTurn(unanswered.message_id, unanswered);
        }
        if (turns.at(-1)?.who !== "owner") {
          askedAt = at;
        }
        turns.push({
          key: message.id,
          who: "owner",
          text: message.text,
          files: message.files ?? [],
        });
        break;
      }
      case "agent": {
        const steps = (message.steps ?? []).map((step): ShownStep => ({
          ...step,
          state: "unfinished",
          check: checks.find(
            (check) =>
              check.message_id === message.id && check.step_id === step.id,
          ),
        }));
        shown.push(...steps);
        const turn = agentTurn(message.id);
        const span = worked.get(turn) ?? {
          from: turn.reply
            ? Date.parse(turn.reply.started_at)
            : (askedAt ?? at),
          to: at,
          steps: [],
        };
        span.to = at;
        span.steps.push(...steps);
        worked.set(turn, span);
        turn.parts.push({
          key: message.id,
          text: message.text,
          thoughts: thoughtsIn(message.thinking),
          steps,
        });
        break;
      }
      case "tool": {
        const step = shown.findLast((each) => each.id === message.step_id);
        if (step) {
          const ended = message.failed ? "failed" : "done";
          step.state = message.skipped ? "skipped" : ended;
          step.output = message.text;
          for (const span of worked.values()) {
            if (span.steps.includes(step)) {
              span.to = Math.max(span.to, at);
            }
          }
        }
      }
    }
  }
  const lastTurn = turns[turns.length - 1];
  for (const [turn, { from, to, steps }] of worked) {
    const settled =
      turn !== lastTurn && steps.every((step) => step.state !== "unfinished");
    if (settled || isEnded(job.status)) {
      turn.took = to - from;
    }
  }
  const latest = lastTurn?.who === "agent" ? lastTurn.parts.at(-1) : undefined;
  const open = latest?.steps.filter((step) => step.state === "unfinished");
  const idle = shown.every((step) => step.state !== "unfinished");
  const asking = waitingCheck(checks, job) !== undefined;
  if (job.status !== "running" && !asking) {
    const cutShort = job.status === "failed" || job.status === "stopped";
    const reply = replyTo(lastTurn);
    if (
      lastTurn?.who === "owner" &&
      (cutShort || (reply && job.status !== "queued"))
    ) {
      emptyTurn(lastTurn.key, reply);
    }
    return turns;
  }
  open?.forEach((step, place) => {
    const first = asking ? "waiting" : "working";
    step.state = place === 0 ? first : "next";
  });
  if (asking) {
    return turns;
  }
  if (live?.source === "command" && open?.[0]) {
    open[0].output = live.text;
  }
  if (live?.source === "reply") {
    const turn = agentTurn("writing");
    turn.writing = live.text;
    turn.thoughts = thoughtsIn(live.thinking);
  } else if (idle) {
    const turn = agentTurn("writing");
    turn.thinking = true;
    turn.thoughts =
      live?.source === "thinking" ? thoughtsIn(live.text) : undefined;
  }
  return turns;
}
