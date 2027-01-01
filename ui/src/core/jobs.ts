import { ApiError, type Api } from "./api";
import type { Store } from "./store";

export type JobStatus =
  "queued" | "running" | "waiting" | "done" | "failed" | "stopped";

export interface Job {
  id: number;
  title: string;
  status: JobStatus;
  status_note: string;
  model: string;
  jam: string;
  created_at: string;
  updated_at: string;
}

export interface Step {
  id: string;
  description: string;
  command: string;
}

export interface Message {
  id: number;
  role: "owner" | "agent" | "tool";
  text: string;
  created_at: string;
  steps?: Step[];
  step_id?: string;
  failed?: boolean;
}

export interface LiveText {
  source: "reply" | "command";
  text: string;
}

export type LiveEvent =
  | { type: "job"; job: Job }
  | { type: "message"; job_id: number; message: Message }
  | {
      type: "live";
      job_id: number;
      source: LiveText["source"];
      text: string;
      start?: boolean;
    };

export interface OpenJob {
  id: number;
  reading: "reading" | "ready" | "missing" | "failed";
  messages: Message[];
}

export interface JobsState {
  jobs: Job[];
  reading: "reading" | "ready" | "failed";
  defaultModel?: string;
  open?: OpenJob;
  live: Record<number, LiveText>;
  connectionLost: boolean;
}

export const emptyJobs: JobsState = {
  jobs: [],
  reading: "reading",
  live: {},
  connectionLost: false,
};

export type JobProblem =
  | "no_default_model"
  | "provider_not_configured"
  | "invalid_request"
  | "job_already_ended"
  | "failed"
  | "unreachable";

export type JobOutcome = { ok: true } | { ok: false; problem: JobProblem };
export type StartOutcome =
  { ok: true; id: number } | { ok: false; problem: JobProblem };

interface Settings {
  settings: { default_model: string };
}

export interface Jobs {
  load(): Promise<void>;
  open(id: number): Promise<void>;
  leave(): void;
  hear(event: LiveEvent): void;
  connection(lost: boolean): void;
  start(message: string): Promise<StartOutcome>;
  reply(id: number, message: string): Promise<JobOutcome>;
  stop(id: number): Promise<JobOutcome>;
  setDefaultModel(model: string): Promise<JobOutcome>;
  clear(): void;
}

function withJob(jobs: Job[], job: Job): Job[] {
  return [...jobs.filter((each) => each.id !== job.id), job].toSorted(
    (a, b) => b.id - a.id,
  );
}

function withMessages(messages: Message[], more: Message[]): Message[] {
  const byID = new Map(
    [...messages, ...more].map((message) => [message.id, message]),
  );
  return [...byID.values()].toSorted((a, b) => a.id - b.id);
}

function without(live: JobsState["live"], id: number): JobsState["live"] {
  return Object.fromEntries(
    Object.entries(live).filter(([key]) => Number(key) !== id),
  );
}

function problemOf(error: unknown): JobProblem {
  if (!(error instanceof ApiError)) {
    return "unreachable";
  }
  switch (error.code) {
    case "no_default_model":
    case "provider_not_configured":
    case "invalid_request":
    case "job_already_ended":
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

export function createJobs(
  api: Api,
  store: Store<JobsState>,
  onSignedOut: () => void,
): Jobs {
  const heardWhileReading = new Map<number, Job>();
  let readings = 0;

  const change = (part: Partial<JobsState>) =>
    store.set({ ...store.get(), ...part });

  const call = async <Answer>(
    ...request: Parameters<Api["call"]>
  ): Promise<Answer> => {
    try {
      return await api.call<Answer>(...request);
    } catch (error) {
      if (error instanceof ApiError && error.code === "not_signed_in") {
        onSignedOut();
      }
      throw error;
    }
  };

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
        .map((job) => heardWhileReading.get(job.id) ?? job)
        .reduce(withJob, store.get().jobs),
    });
  };

  const keepJob = (job: Job) => {
    const { jobs, live } = store.get();
    change({
      jobs: withJob(jobs, job),
      live: job.status === "running" ? live : without(live, job.id),
    });
  };

  return {
    load: () =>
      reading(async () => {
        try {
          const [list, settings] = await Promise.all([
            call<{ jobs: Job[] }>("GET", "/api/jobs"),
            call<Settings>("GET", "/api/settings"),
          ]);
          keepRead(list.jobs);
          change({
            reading: "ready",
            defaultModel: settings.settings.default_model,
          });
        } catch {
          change({ reading: "failed" });
        }
      }),
    open: (id) =>
      reading(async () => {
        const already = store.get().open;
        if (already?.id !== id) {
          change({ open: { id, reading: "reading", messages: [] } });
        }
        const finish = (reached: OpenJob["reading"], read: Message[]) => {
          const open = store.get().open;
          if (open?.id === id) {
            change({
              open: {
                id,
                reading: reached,
                messages: withMessages(read, open.messages),
              },
            });
          }
        };
        try {
          const answer = await call<{ job: Job; messages: Message[] }>(
            "GET",
            `/api/jobs/${id}`,
          );
          keepRead([answer.job]);
          finish("ready", answer.messages);
        } catch (error) {
          const missing =
            error instanceof ApiError && error.code === "job_not_found";
          finish(missing ? "missing" : "failed", []);
        }
      }),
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
          change({
            open:
              open?.id === event.job_id
                ? {
                    ...open,
                    messages: withMessages(open.messages, [event.message]),
                  }
                : open,
            live:
              event.message.role === "owner"
                ? live
                : without(live, event.job_id),
          });
          return;
        }
        case "live": {
          const { live } = store.get();
          const before = event.start ? "" : (live[event.job_id]?.text ?? "");
          change({
            live: {
              ...live,
              [event.job_id]: {
                source: event.source,
                text: before + event.text,
              },
            },
          });
        }
      }
    },
    connection: (connectionLost) => change({ connectionLost }),
    async start(message) {
      try {
        const { job } = await call<{ job: Job }>("POST", "/api/jobs", {
          message,
        });
        if (!store.get().jobs.some((each) => each.id === job.id)) {
          keepJob(job);
        }
        return { ok: true, id: job.id };
      } catch (error) {
        return { ok: false, problem: problemOf(error) };
      }
    },
    reply: (id, message) =>
      attempt(async () => {
        await call("POST", `/api/jobs/${id}/messages`, { message });
      }),
    stop: (id) =>
      attempt(async () => {
        const { job } = await call<{ job: Job }>(
          "POST",
          `/api/jobs/${id}/stop`,
        );
        keepJob(job);
      }),
    setDefaultModel: (model) =>
      attempt(async () => {
        const answer = await call<Settings>("PUT", "/api/settings", {
          default_model: model,
        });
        change({ defaultModel: answer.settings.default_model });
      }),
    clear: () => store.set(emptyJobs),
  };
}

export interface ShownStep extends Step {
  state: "done" | "failed" | "working" | "next" | "unfinished";
  output?: string;
}

export interface AgentPart {
  key: number;
  text: string;
  steps: ShownStep[];
}

export type Turn =
  | { key: number; who: "owner"; text: string }
  | {
      key: number | "writing";
      who: "agent";
      parts: AgentPart[];
      writing?: string;
    };

export function conversation(
  messages: Message[],
  job: Job,
  live: LiveText | undefined,
): Turn[] {
  const turns: Turn[] = [];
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
    };
    turns.push(started);
    return started as Extract<Turn, { who: "agent" }>;
  };
  const shown: ShownStep[] = [];
  for (const message of messages) {
    switch (message.role) {
      case "owner":
        turns.push({ key: message.id, who: "owner", text: message.text });
        break;
      case "agent": {
        const steps = (message.steps ?? []).map((step): ShownStep => ({
          ...step,
          state: "unfinished",
        }));
        shown.push(...steps);
        agentTurn(message.id).parts.push({
          key: message.id,
          text: message.text,
          steps,
        });
        break;
      }
      case "tool": {
        const step = shown.findLast((each) => each.id === message.step_id);
        if (step) {
          step.state = message.failed ? "failed" : "done";
          step.output = message.text;
        }
      }
    }
  }
  if (job.status !== "running") {
    return turns;
  }
  const lastTurn = turns[turns.length - 1];
  const latest = lastTurn?.who === "agent" ? lastTurn.parts.at(-1) : undefined;
  const open = latest?.steps.filter((step) => step.state === "unfinished");
  open?.forEach((step, place) => {
    step.state = place === 0 ? "working" : "next";
  });
  if (live?.source === "command" && open?.[0]) {
    open[0].output = live.text;
  }
  if (live?.source === "reply") {
    agentTurn("writing").writing = live.text;
  }
  return turns;
}
