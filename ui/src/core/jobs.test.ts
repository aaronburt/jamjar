import { expect, test } from "vitest";
import { ApiError, type Api } from "./api";
import {
  conversation,
  createJobs,
  emptyJobs,
  needingOwner,
  splitAnswer,
  waitingCheck,
  type Check,
  type Job,
  type JobsState,
  type LiveText,
  type Message,
  type Settings,
  type Uploader,
} from "./jobs";
import { createStore } from "./store";

function job(id: string, change: Partial<Job> = {}): Job {
  return {
    id,
    title: `Job ${id}`,
    status: "running",
    status_note: "",
    model: "openai/test-model",
    thinking: "",
    safety_check: true,
    web: true,
    commands: true,
    internet: "limited",
    opened_sites: [],
    memory: true,
    jam: "raspberry",
    created_at: "2027-01-01T12:00:00Z",
    updated_at: "2027-01-01T12:00:00Z",
    ...change,
  };
}

function message(id: number, change: Partial<Message> = {}): Message {
  return {
    id,
    role: "owner",
    text: `Message ${id}`,
    created_at: "2027-01-01T12:00:00Z",
    ...change,
  };
}

function jobsAnswering(
  answer: (...call: unknown[]) => unknown,
  initial: JobsState = emptyJobs,
  uploader: Uploader = () => Promise.reject(new Error("Nothing is uploaded.")),
) {
  const calls: unknown[][] = [];
  const api: Api = {
    call: (...call) => {
      calls.push(call);
      return Promise.resolve().then(() => answer(...call)) as never;
    },
  };
  const store = createStore<JobsState>(initial);
  let signedOut = 0;
  const jobs = createJobs(api, uploader, store, () => signedOut++);
  return { calls, store, jobs, signedOut: () => signedOut };
}

const settings: Settings = {
  default_model: "openai/test-model",
  default_model_thinking: "",
  classifier_model: "openai/checker",
  classifier_model_thinking: "",
  classifier_strictness: "balanced",
  web_access: true,
  fold_steps: true,
  classifier_relaxed_about: "",
  classifier_strict_about: "",
  check_commands: false,
  title_model: "",
  title_model_thinking: "",
  automatic_summaries: true,
  owner_name: "Sam",
  instructions: "You are Jammy.",
  default_instructions: "You are Jammy.",
  service_name: "",
  agent_name: "",
  logo: "",
  heading_model: "",
  heading_model_thinking: "",
  suggested_heading: true,
  heading_morning: "05:00",
  heading_afternoon: "12:00",
  heading_evening: "17:00",
  heading_night: "22:00",
  time_zone: "Europe/London",
  starting_times: {
    heading_morning: "05:00",
    heading_afternoon: "12:00",
    heading_evening: "17:00",
    heading_night: "22:00",
  },
  title_instructions: "Name the chat.",
  default_title_instructions: "Name the chat.",
  home_question: "",
  new_chat_web: true,
  new_chat_safety_check: true,
  new_chat_commands: true,
  reply_style: "visual",
  new_chat_internet: "limited",
  new_chat_memory: true,
  numbers: {} as Settings["numbers"],
};

function check(id: number, change: Partial<Check> = {}): Check {
  return {
    id,
    message_id: 2,
    step_id: "a",
    tool: "web_search",
    call: "shoes",
    reason: "Find shoes",
    verdict: "refused",
    note: "Search for the weather.",
    waiting: true,
    answer: "",
    created_at: "2027-01-01T12:00:00Z",
    ...change,
  };
}

const openJobOne = (...call: unknown[]) =>
  call[1] === "/api/jobs"
    ? { jobs: [job("1")] }
    : { job: job("1"), messages: [message(1)] };

test("loading reads the newest jobs and the settings", async () => {
  const { jobs, store, calls } = jobsAnswering((_, address) =>
    address === "/api/jobs" ? { jobs: [job("2"), job("1")] } : { settings },
  );

  await jobs.load();

  expect(calls.map((call) => call[1])).toEqual([
    "/api/jobs",
    "/api/settings",
    "/api/providers",
    "/api/notes",
  ]);
  expect(store.get().jobs.map((each) => each.id)).toEqual(["2", "1"]);
  expect(store.get().settings).toEqual(settings);
});

test("the suggested heading is read with the settings and changed live", async () => {
  const late = Promise.withResolvers<unknown>();
  const answers: unknown[] = [
    { settings, heading: "Morning, Sam." },
    late.promise,
  ];
  const { jobs, store } = jobsAnswering((_, address) =>
    address === "/api/settings" ? answers.shift() : { jobs: [] },
  );

  await jobs.load();
  expect(store.get().heading).toBe("Morning, Sam.");

  const again = jobs.load();
  jobs.hear({ type: "heading", heading: "" });
  late.resolve({ settings, heading: "Morning, Sam." });
  await again;
  expect(store.get().heading).toBe("");
});

test("opening a job reads it with its messages", async () => {
  const { jobs, store } = jobsAnswering(openJobOne);

  await jobs.open("1");

  expect(store.get().open).toEqual({
    id: "1",
    replies: [],
    reading: "ready",
    messages: [message(1)],
    checks: [],
  });
  expect(store.get().jobs).toEqual([job("1")]);
});

test("opening a job that does not exist says so", async () => {
  const { jobs, store } = jobsAnswering(() => {
    throw new ApiError(404, "job_not_found");
  });

  await jobs.open("7");

  expect(store.get().open).toEqual({
    id: "7",
    replies: [],
    reading: "missing",
    messages: [],
    checks: [],
  });
});

test("a reading that ends after another job was opened is thrown away", async () => {
  const { jobs, store } = jobsAnswering((_, address) => ({
    job: job(address === "/api/jobs/1" ? "1" : "2"),
    messages: [message(address === "/api/jobs/1" ? 1 : 2)],
  }));

  const first = jobs.open("1");
  const second = jobs.open("2");
  await Promise.all([first, second]);

  expect(store.get().open).toMatchObject({ id: "2", messages: [message(2)] });
});

test("what the live channel said while a job was being read is kept", async () => {
  const { jobs, store } = jobsAnswering(openJobOne);

  const reading = jobs.open("1");
  jobs.hear({ type: "message", job_id: "1", message: message(2) });
  jobs.hear({ type: "job", job: job("1", { status: "done" }) });
  await reading;

  expect(store.get().open?.messages.map((each) => each.id)).toEqual([1, 2]);
  expect(store.get().jobs[0]?.status).toBe("done");
});

test("a chat whose replies changed is read again, without the reply set aside", async () => {
  const answers = [
    [message(1), message(2, { role: "agent" })],
    [message(1)],
    [message(1)],
  ];
  const { jobs, store, calls } = jobsAnswering(() => ({
    job: job("1"),
    messages: answers.shift(),
    replies: [
      { message_id: 1, place: 2, count: 2, started_at: "2027-01-01T13:00:00Z" },
    ],
  }));
  await jobs.open("1");

  jobs.hear({ type: "replies", job_id: "2" });
  jobs.hear({ type: "replies", job_id: "1" });
  jobs.hear({ type: "replies", job_id: "1" });
  jobs.hear({
    type: "message",
    job_id: "1",
    message: message(3, { role: "agent" }),
  });
  await expect.poll(() => store.get().open?.messages.length).toBe(2);

  expect(calls).toHaveLength(3);
  expect(store.get().open?.messages.map(({ id }) => id)).toEqual([1, 3]);
  expect(store.get().open?.replies[0]?.place).toBe(2);
});

test("regenerating and going back to a reply call the job's own addresses", async () => {
  const { jobs, calls } = jobsAnswering(() => ({ job: job("1") }));

  await jobs.regenerate("1");
  await jobs.showReply("1", 7, 2);

  expect(calls).toEqual([
    ["POST", "/api/jobs/1/regenerate"],
    ["PUT", "/api/jobs/1/replies/7", { place: 2 }],
  ]);
});

test("live jobs are added newest first and replaced in place", () => {
  const { jobs, store } = jobsAnswering(() => undefined);

  jobs.hear({ type: "job", job: job("1") });
  jobs.hear({ type: "job", job: job("3") });
  jobs.hear({ type: "job", job: job("2") });
  jobs.hear({ type: "job", job: job("3", { status: "done" }) });

  expect(store.get().jobs.map((each) => [each.id, each.status])).toEqual([
    ["3", "done"],
    ["2", "running"],
    ["1", "running"],
  ]);
});

test("live text grows, starts over, and ends with the saved message", async () => {
  const { jobs, store } = jobsAnswering(openJobOne);
  await jobs.open("1");
  const live = (text: string, start?: boolean) =>
    jobs.hear({ type: "live", job_id: "1", source: "reply", text, start });

  live("Let me ", true);
  live("look.");
  expect(store.get().live[1]).toEqual({
    source: "reply",
    text: "Let me look.",
  });
  live("Again", true);
  expect(store.get().live[1]).toEqual({ source: "reply", text: "Again" });
  jobs.hear({ type: "message", job_id: "1", message: message(2) });
  expect(store.get().live[1]).toBeDefined();
  jobs.hear({
    type: "message",
    job_id: "1",
    message: message(3, { role: "agent" }),
  });
  expect(store.get().live[1]).toBeUndefined();
});

test("a job that stops running loses its live text", () => {
  const { jobs, store } = jobsAnswering(() => undefined);
  jobs.hear({
    type: "live",
    job_id: "1",
    source: "reply",
    text: "x",
    start: true,
  });

  jobs.hear({ type: "job", job: job("1", { status: "stopped" }) });

  expect(store.get().live[1]).toBeUndefined();
});

test("a saved message of a job that is not open is not kept", () => {
  const { jobs, store } = jobsAnswering(() => undefined);

  jobs.hear({ type: "message", job_id: "5", message: message(9) });

  expect(store.get().open).toBeUndefined();
});

test("starting a job answers with its id", async () => {
  const { jobs, store, calls } = jobsAnswering(() => ({ job: job("4") }));

  expect(
    await jobs.start("Sort the photos", ["a"], {
      model: "openai/other",
      safety_check: false,
    }),
  ).toEqual({ ok: true, id: "4" });
  expect(calls).toEqual([
    [
      "POST",
      "/api/jobs",
      {
        message: "Sort the photos",
        files: ["a"],
        model: "openai/other",
        safety_check: false,
      },
    ],
  ]);
  expect(store.get().jobs).toEqual([job("4")]);
});

test.each([
  ["no_default_model", "no_default_model"],
  ["provider_not_configured", "provider_not_configured"],
  ["file_not_found", "file_not_found"],
  ["internal_error", "failed"],
])("a refusal with the code %s is reported as %s", async (code, problem) => {
  const { jobs } = jobsAnswering(() => {
    throw new ApiError(409, code);
  });

  expect(await jobs.start("Sort the photos", [], {})).toEqual({
    ok: false,
    problem,
  });
});

test("a refusal because nobody is signed in asks for the password again", async () => {
  const { jobs, signedOut } = jobsAnswering(() => {
    throw new ApiError(401, "not_signed_in");
  });

  await jobs.start("Sort the photos", [], {});

  expect(signedOut()).toBe(1);
});

test("replying and stopping call the job's own addresses", async () => {
  const { jobs, calls } = jobsAnswering((_, address) =>
    address === "/api/jobs/1/stop"
      ? { job: job("1", { status: "stopped" }) }
      : { job: job("1"), message: message(2) },
  );

  await jobs.reply("1", "Go on", ["a"]);
  await jobs.stop("1");

  expect(calls).toEqual([
    ["POST", "/api/jobs/1/messages", { message: "Go on", files: ["a"] }],
    ["POST", "/api/jobs/1/stop"],
  ]);
});

test("a changed setting is sent alone and kept", async () => {
  const { jobs, store, calls } = jobsAnswering(() => ({
    settings: { ...settings, default_model: "openai/other" },
  }));

  expect(await jobs.saveSettings({ default_model: "openai/other" })).toEqual({
    ok: true,
  });
  expect(calls).toEqual([
    ["PUT", "/api/settings", { default_model: "openai/other" }],
  ]);
  expect(store.get().settings?.default_model).toBe("openai/other");
});

test("new limits for memory bring the notes up to date", async () => {
  const memory = { notes: [], waiting: [], used: 0, most: 4096, longest: 200 };
  const { jobs, calls, store } = jobsAnswering((_, address) =>
    address === "/api/notes" ? memory : { settings },
  );

  await jobs.saveSettings({ numbers: { retries: 0 } });
  expect(calls).toHaveLength(1);
  await jobs.saveSettings({ numbers: { note_length: 200 } });
  expect(calls.at(-1)?.slice(0, 2)).toEqual(["GET", "/api/notes"]);
  expect(store.get().memory).toEqual(memory);
});

test("how a model thinks is read, and an answer that fails is missing", async () => {
  const answer = { levels: ["low", "high"], default: "high" };
  const { jobs } = jobsAnswering((_, address) => {
    if (address === "/api/thinking?model=openrouter%2Forg%2Fthinker") {
      return answer;
    }
    throw new ApiError(502, "failed");
  });

  expect(await jobs.thinking("openrouter/org/thinker")).toEqual(answer);
  expect(await jobs.thinking("openai/other")).toBeUndefined();
});

test("a provider's models are read, and a list that fails is missing", async () => {
  const { jobs, calls } = jobsAnswering((_, address) => {
    if (address === "/api/providers/openai/models") {
      return { models: ["first"] };
    }
    throw new ApiError(502, "models_unavailable");
  });

  expect(await jobs.models("openai")).toEqual(["first"]);
  expect(await jobs.models("gemini")).toBeUndefined();
  expect(calls).toHaveLength(2);
});

const step = (id: string, description = `Step ${id}`) => ({
  id,
  description,
  command: `run ${id}`,
});
const result = (id: number, stepID: string, failed = false) =>
  message(id, { role: "tool", text: `output ${id}`, step_id: stepID, failed });

test("a conversation joins an agent's messages and pairs each step with its result", () => {
  const turns = conversation(
    [
      message(1),
      message(2, {
        role: "agent",
        text: "Looking.",
        steps: [step("a"), step("b")],
      }),
      result(3, "a"),
      result(4, "b", true),
      message(5, { role: "agent", text: "Done." }),
      message(6),
    ],
    [],
    job("1", { status: "done" }),
    undefined,
  );

  expect(turns).toEqual([
    { key: 1, who: "owner", text: "Message 1", files: [] },
    {
      key: 2,
      who: "agent",
      parts: [
        {
          key: 2,
          text: "Looking.",
          steps: [
            { ...step("a"), state: "done", output: "output 3" },
            { ...step("b"), state: "failed", output: "output 4" },
          ],
        },
        { key: 5, text: "Done.", steps: [] },
      ],
      writing: undefined,
      took: 0,
    },
    { key: 6, who: "owner", text: "Message 6", files: [] },
  ]);
});

test("a result belongs to the latest step of its name", () => {
  const turns = conversation(
    [
      message(1, { role: "agent", steps: [step("a")] }),
      result(2, "a"),
      message(3, { role: "agent", steps: [step("a")] }),
      result(4, "a"),
    ],
    [],
    job("1"),
    undefined,
  );

  const parts = turns[0]?.who === "agent" ? turns[0].parts : [];
  expect(parts.map((part) => part.steps[0]?.output)).toEqual([
    "output 2",
    "output 4",
  ]);
});

test("in a working job the first step without a result is working and shows live output", () => {
  const messages = [
    message(1, { role: "agent", steps: [step("a"), step("b"), step("c")] }),
    result(2, "a"),
  ];

  const turns = conversation(messages, [], job("1"), {
    source: "command",
    text: "half",
  });

  const steps = turns[0]?.who === "agent" ? turns[0].parts[0]?.steps : [];
  expect(steps?.map((each) => [each.state, each.output])).toEqual([
    ["done", "output 2"],
    ["working", "half"],
    ["next", undefined],
  ]);
});

test("in a job that is not working a step without a result did not finish", () => {
  const turns = conversation(
    [message(1, { role: "agent", steps: [step("a")] })],
    [],
    job("1", { status: "stopped" }),
    undefined,
  );

  const steps = turns[0]?.who === "agent" ? turns[0].parts[0]?.steps : [];
  expect(steps?.[0]?.state).toBe("unfinished");
});

test("a reply being written shows in the agent's turn", () => {
  const live = { source: "reply" as const, text: "Let me" };

  expect(conversation([message(1)], [], job("1"), live)).toEqual([
    { key: 1, who: "owner", text: "Message 1", files: [] },
    { key: "writing", who: "agent", parts: [], writing: "Let me" },
  ]);
});

function thinks(
  messages: Message[],
  live?: LiveText,
  status: Job["status"] = "running",
) {
  const last = conversation(messages, [], job("1", { status }), live).at(-1);
  return last?.who === "agent" && last.thinking === true;
}

function saying(source: LiveText["source"], text: string): LiveText {
  return { source, text };
}

test("thoughts show while they arrive, beside the reply, and once saved", () => {
  const { jobs, store } = jobsAnswering(() => undefined);
  const hear = (source: LiveText["source"], text: string, start?: boolean) =>
    jobs.hear({ type: "live", job_id: "1", source, text, start });
  const last = (messages = [message(1)]) =>
    conversation(messages, [], job("1"), store.get().live[1]).at(-1);

  hear("thinking", "\nThey said ", true);
  hear("thinking", "hello.");
  expect(last()).toMatchObject({
    thinking: true,
    thoughts: "They said hello.",
  });

  hear("reply", "Good ", true);
  hear("reply", "morning");
  expect(last()).toMatchObject({
    writing: "Good morning",
    thoughts: "They said hello.",
  });

  hear("reply", "Good day", true);
  expect(last()).toMatchObject({ writing: "Good day", thoughts: undefined });

  const saved = message(2, { role: "agent", thinking: "They said hello.\n" });
  expect(last([message(1), saved])).toMatchObject({
    parts: [{ key: 2, thoughts: "They said hello." }],
  });
});

test("a working job is thinking until its reply has words or a step runs", () => {
  const asked = message(1);
  const planned = message(2, { role: "agent", steps: [step("a")] });
  const ran = result(3, "a");

  expect(thinks([asked])).toBe(true);
  expect(thinks([asked], saying("thinking", "Hmm"))).toBe(true);
  expect(thinks([asked], saying("reply", "Let me"))).toBe(false);
  expect(thinks([asked, planned])).toBe(false);
  expect(thinks([asked, planned], saying("command", "half"))).toBe(false);
  expect(thinks([asked, planned, message(4)])).toBe(false);
  expect(thinks([asked, planned, ran])).toBe(true);
  expect(thinks([asked, planned, ran, message(4)])).toBe(true);
  for (const status of ["queued", "waiting", "done", "stopped"] as const) {
    expect(thinks([asked], undefined, status)).toBe(false);
  }
});

test("a call that waits for the owner says so, with the steps after it next", () => {
  const messages = [
    message(2, { role: "agent", steps: [step("a"), step("b")] }),
  ];
  const states = (status: Job["status"], waiting: boolean) => {
    const turns = conversation(
      messages,
      [check(1, { waiting })],
      job("1", { status }),
      undefined,
    );
    const steps = turns[0]?.who === "agent" ? turns[0].parts[0]?.steps : [];
    return steps?.map((each) => [each.state, each.check?.id]);
  };

  expect(states("waiting", true)).toEqual([
    ["waiting", 1],
    ["next", undefined],
  ]);
  expect(states("running", false)).toEqual([
    ["working", 1],
    ["next", undefined],
  ]);
  expect(states("stopped", true)).toEqual([
    ["unfinished", 1],
    ["unfinished", undefined],
  ]);
});

test("only a job that waits for the owner has a waiting call", () => {
  const checks = [check(1, { waiting: false }), check(2)];

  expect(waitingCheck(checks, job("1", { status: "waiting" }))?.id).toBe(2);
  expect(waitingCheck(checks, job("1", { status: "stopped" }))).toBeUndefined();
});

test("a check heard live replaces the one that was read", async () => {
  const { jobs, store } = jobsAnswering(() => ({
    job: job("1"),
    messages: [message(1)],
    checks: [check(1)],
  }));
  await jobs.open("1");

  const answered = check(1, { waiting: false, answer: "allowed" });
  jobs.hear({ type: "check", job_id: "1", check: answered });
  jobs.hear({ type: "check", job_id: "2", check: check(9) });

  expect(store.get().open?.checks).toEqual([answered]);
});

test("answering a call sends the answer to that call", async () => {
  const { jobs, calls, store } = jobsAnswering(() => ({
    job: job("1", { status: "queued" }),
  }));

  expect(await jobs.answer(check(3), "1", "denied")).toEqual({ ok: true });

  expect(calls).toEqual([
    ["POST", "/api/jobs/1/checks/3", { answer: "denied" }],
  ]);
  expect(store.get().jobs[0]?.status).toBe("queued");
});

function pagesOf(all: Job[], size: number) {
  return (_: unknown, address: unknown) => {
    if (address === "/api/settings") {
      return { settings };
    }
    if (address === "/api/providers") {
      return { providers: [] };
    }
    const before = String(address).split("before=")[1];
    const rest = all.filter(
      (each) => !before || `${each.updated_at},${each.id}` < before,
    );
    return { jobs: rest.slice(0, size), more: rest.length > size };
  };
}

test("older jobs are added a page at a time until there are none left", async () => {
  const all = ["5", "4", "3", "2", "1"].map((id) => job(id));
  const { jobs, store } = jobsAnswering(pagesOf(all, 2));
  const shown = () => store.get().jobs.map((each) => each.id);

  await jobs.load();
  expect(shown()).toEqual(["5", "4"]);
  expect(store.get().olderBefore).toBe("2027-01-01T12:00:00Z,4");

  expect(await jobs.loadOlder()).toEqual({ ok: true });
  expect(shown()).toEqual(["5", "4", "3", "2"]);

  await jobs.loadOlder();
  expect(shown()).toEqual(["5", "4", "3", "2", "1"]);
  expect(store.get().olderBefore).toBeUndefined();
});

test("loading again reads every job already shown", async () => {
  const all = ["5", "4", "3", "2", "1"].map((id) => job(id));
  const { jobs, store } = jobsAnswering(pagesOf(all, 2));
  await jobs.load();
  await jobs.loadOlder();
  all[3] = job("2", { status: "done" });

  await jobs.load();

  expect(store.get().jobs.find((each) => each.id === "2")?.status).toBe("done");
  expect(store.get().olderBefore).toBe("2027-01-01T12:00:00Z,2");
});

test("a job with something new moves to the top", async () => {
  const all = ["3", "2", "1"].map((id) => job(id));
  const { jobs, store } = jobsAnswering(pagesOf(all, 5));
  await jobs.load();
  jobs.hear({
    type: "job",
    job: job("1", { updated_at: "2027-01-01T12:05:00Z" }),
  });
  expect(store.get().jobs.map(({ id }) => id)).toEqual(["1", "3", "2"]);
});

test("a job that moves up while the list is read is not taken for deleted", async () => {
  const moved = job("1", { updated_at: "2027-01-01T12:05:00Z" });
  let hears = false;
  const { jobs, store } = jobsAnswering((_, address) => {
    if (hears && address === "/api/jobs") {
      jobs.hear({ type: "job", job: moved });
      return { jobs: [job("3"), job("2")], more: false };
    }
    return pagesOf([job("3"), job("2"), job("1")], 5)(_, address);
  });
  await jobs.load();
  hears = true;
  await jobs.load();
  expect(store.get().jobs.map(({ id }) => id)).toEqual(["1", "3", "2"]);
});

test("older jobs that cannot be read are reported", async () => {
  const { jobs } = jobsAnswering(() => {
    throw new TypeError("no network");
  });

  expect(await jobs.loadOlder()).toEqual({ ok: false, problem: "unreachable" });
});

test("marking a job as done keeps what the server answers", async () => {
  const { jobs, store, calls } = jobsAnswering(() => ({
    job: job("1", { status: "done" }),
  }));

  expect(await jobs.markDone("1")).toEqual({ ok: true });

  expect(calls[0]?.slice(0, 2)).toEqual(["POST", "/api/jobs/1/done"]);
  expect(store.get().jobs[0]?.status).toBe("done");
});

test("a step dropped for the owner's message reads as not run", () => {
  const turns = conversation(
    [
      message(1, {
        role: "agent",
        steps: [{ id: "a", description: "", command: "ls" }],
      }),
      message(2, { role: "tool", step_id: "a", failed: true, skipped: true }),
    ],
    [],
    job("1"),
    undefined,
  );

  expect(turns[0]).toMatchObject({
    parts: [{ steps: [{ state: "skipped" }] }],
  });
});

test("saving and removing a provider keep the list the server answers", async () => {
  const openai = { id: "openai", name: "OpenAI", needs: "key" as const };
  const { jobs, store, calls } = jobsAnswering((method) => ({
    providers: [{ ...openai, state: method === "PUT" ? "on" : "off" }],
  }));

  expect(await jobs.saveProvider("openai", "sk")).toEqual({ ok: true });
  expect(store.get().providers).toEqual([{ ...openai, state: "on" }]);
  expect(await jobs.removeProvider("openai")).toEqual({ ok: true });
  expect(store.get().providers).toEqual([{ ...openai, state: "off" }]);

  expect(calls).toEqual([
    ["PUT", "/api/providers/openai", { value: "sk" }],
    ["DELETE", "/api/providers/openai", undefined],
  ]);
  expect(store.get().providersSaved).toBe(2);
});

const minuteOf = (minute: number) => `2027-01-01T12:0${minute}:00Z`;
const tookOf = (read: Message[], status: Job["status"] = "running") =>
  conversation(read, [], job("1", { status }), undefined).map((turn) =>
    turn.who === "agent" ? turn.took : turn.who,
  );

test("a turn says how long it took once it is over and its steps are settled", () => {
  const messages = [
    message(1, { created_at: minuteOf(0) }),
    message(2, { role: "agent", steps: [step("a")], created_at: minuteOf(1) }),
    message(3, { created_at: minuteOf(2) }),
  ];
  const answered = [
    ...messages,
    { ...result(4, "a"), created_at: minuteOf(3) },
  ];

  expect(tookOf(messages)).toEqual(["owner", undefined, "owner"]);
  expect(tookOf(answered)).toEqual(["owner", 180_000, "owner", undefined]);
  expect(tookOf(messages.slice(0, 2))).toEqual(["owner", undefined]);
  expect(tookOf(messages.slice(0, 2), "stopped")).toEqual(["owner", 60_000]);
});

test("a regenerated reply is timed from when it was asked for again", () => {
  const messages = [
    message(1, { created_at: minuteOf(0) }),
    message(4, { role: "agent", created_at: minuteOf(9) }),
  ];
  const reply = {
    message_id: 1,
    place: 2,
    count: 2,
    started_at: minuteOf(8),
  };

  const [, turn] = conversation(
    messages,
    [],
    job("1", { status: "done" }),
    undefined,
    [reply],
  );

  expect(turn).toMatchObject({ reply, took: 60_000 });
});

test("a reply that never came has a turn of its own once the chat stopped", () => {
  const reply = { message_id: 1, place: 2, count: 2, started_at: minuteOf(1) };
  const shown = (read: Message[], status: Job["status"]) =>
    conversation(read, [], job("1", { status }), undefined, [reply]);
  const empty = { key: "after-1", who: "agent", parts: [], reply };

  expect(shown([message(1)], "failed")[1]).toEqual(empty);
  expect(shown([message(1)], "queued")).toHaveLength(1);
  expect(shown([message(1), message(2)], "running")[1]).toEqual(empty);
  expect(
    conversation([message(1)], [], job("1", { status: "failed" }), undefined),
  ).toHaveLength(2);
});

const said = (id: number, text: string, steps = [] as Message["steps"]) =>
  message(id, { role: "agent", text, steps });
const answerOf = (read: Message[]) => {
  const [turn] = conversation(read, [], job("1"), undefined);
  return turn?.who === "agent" ? splitAnswer(turn).text : undefined;
};

test("a turn's answer is what follows its last step, or else its last words", () => {
  expect(answerOf([said(1, "Looking.", [step("a")]), said(2, "Plum.")])).toBe(
    "Plum.",
  );
  expect(answerOf([said(1, "Looking.", [step("a")])])).toBe("Looking.");
  expect(answerOf([said(1, "One."), said(2, "Two.")])).toBe("One.\n\nTwo.");
});

test("news heard before an answer arrives is newer than the answer", async () => {
  const { jobs, store } = jobsAnswering(() => {
    jobs.hear({ type: "job", job: job("1", { status: "done" }) });
    return { job: job("1", { status: "queued" }) };
  });

  await jobs.answer(check(1), "1", "allowed");

  expect(store.get().jobs[0]?.status).toBe("done");
});

test("changing a chat sends only what changed and keeps the answer", async () => {
  const changed = job("1", { model: "openai/other" });
  const { jobs, store, calls } = jobsAnswering(() => ({ job: changed }), {
    ...emptyJobs,
    jobs: [job("1")],
  });

  expect(await jobs.changeChat("1", { model: "openai/other" })).toEqual({
    ok: true,
  });
  expect(calls).toEqual([["PUT", "/api/jobs/1", { model: "openai/other" }]]);
  expect(store.get().jobs).toEqual([changed]);
});

function uploading(answer: () => Promise<Response>) {
  const addresses: string[] = [];
  return {
    addresses,
    ...jobsAnswering(
      () => undefined,
      emptyJobs,
      (address) => {
        addresses.push(address);
        return answer();
      },
    ),
  };
}
const upload = (jobs: ReturnType<typeof uploading>["jobs"]) =>
  jobs.upload(
    new File(["x"], "a & b.txt"),
    () => undefined,
    new AbortController().signal,
  );

test("an upload is named in its address and answers with the file", async () => {
  const file = { id: "f", name: "a & b.txt", size: 1, added: false };
  const { jobs, addresses } = uploading(() =>
    Promise.resolve(Response.json({ file }, { status: 201 })),
  );
  expect(await upload(jobs)).toEqual({ ok: true, file });
  expect(addresses).toEqual(["/api/uploads?name=a%20%26%20b.txt"]);
});

test.each([
  [Response.json({ error: { code: "file_too_large" } }, { status: 413 })],
  [new Response("<html>Too big</html>", { status: 413 })],
])(
  "an upload refused for its size says so, whoever refused it",
  async (answer) => {
    const { jobs } = uploading(() => Promise.resolve(answer));
    expect(await upload(jobs)).toEqual({
      ok: false,
      problem: "file_too_large",
    });
  },
);

test("an upload that is cut off could not reach JamJar", async () => {
  const { jobs } = uploading(() => Promise.reject(new Error("Cut off.")));
  expect(await upload(jobs)).toEqual({ ok: false, problem: "unreachable" });
});

test("an upload after signing out asks for the password again", async () => {
  const { jobs, signedOut } = uploading(() =>
    Promise.resolve(
      Response.json({ error: { code: "not_signed_in" } }, { status: 401 }),
    ),
  );
  await upload(jobs);
  expect(signedOut()).toBe(1);
});

test("taking a file back removes it from JamJar", async () => {
  const { jobs, calls } = jobsAnswering(() => undefined);
  await jobs.removeUpload("f");
  expect(calls).toEqual([["DELETE", "/api/uploads/f"]]);
});

test("the chats that need the owner are those that wait, then those that failed", () => {
  const jobs = (
    ["failed", "running", "waiting", "done", "waiting"] as const
  ).map((status, place) => job(String(place), { status }));
  expect(needingOwner(jobs).map(({ id }) => id)).toEqual(["2", "4", "0"]);
});

test("a chat that needs the owner is kept however old it is", async () => {
  const { jobs, store } = jobsAnswering((_, address) =>
    address === "/api/jobs"
      ? {
          jobs: [job("9")],
          more: true,
          needs_you: [job("1", { status: "failed" })],
        }
      : { settings, providers: [] },
  );
  await jobs.load();
  expect(store.get().jobs.map(({ id }) => id)).toEqual(["9", "1"]);
  expect(store.get().olderBefore).toBe("2027-01-01T12:00:00Z,9");
});

const remembered = (used: number) => ({
  notes: [],
  waiting: [],
  used,
  most: 8192,
  longest: 500,
});

test("memory is read again when another page or a chat changed it", async () => {
  const { jobs, store, calls } = jobsAnswering(() => remembered(12));

  jobs.hear({ type: "notes" });
  await expect.poll(() => store.get().memory.used).toBe(12);

  expect(calls).toEqual([["GET", "/api/notes"]]);
});

test("changing memory keeps what the core answers, and says why it refused", async () => {
  let refuse = false;
  const { jobs, store } = jobsAnswering(() => {
    if (refuse) {
      throw new ApiError(409, "memory_full");
    }
    return remembered(5);
  });

  expect(await jobs.changeMemory({ kind: "add", text: "tea" })).toEqual({
    ok: true,
  });
  refuse = true;
  expect(await jobs.changeMemory({ kind: "add", text: "jam" })).toEqual({
    ok: false,
    problem: "memory_full",
  });

  expect(store.get().memory).toEqual(remembered(5));
});

test("an older reading of memory does not replace a newer one", async () => {
  const old = Promise.withResolvers<unknown>();
  const { jobs, store } = jobsAnswering((method) =>
    method === "GET" ? old.promise : remembered(2),
  );

  jobs.hear({ type: "notes" });
  await jobs.changeMemory({ kind: "remove", id: 1 });
  old.resolve(remembered(1));
  await Promise.resolve();

  expect(store.get().memory.used).toBe(2);
});

test("a search asks for the words as they were typed", async () => {
  const found = [{ job: job("1"), message_id: 3, snippet: "a & b" }];
  const { jobs, calls } = jobsAnswering(() => ({ results: found }));

  expect(await jobs.search("a & b")).toEqual(found);
  expect(calls).toEqual([["GET", "/api/search?q=a%20%26%20b"]]);
});

test("a deleted chat leaves the list and does not come back", async () => {
  const { jobs, store, calls } = jobsAnswering((method) =>
    method === "DELETE" ? undefined : { jobs: [job("2"), job("1")] },
  );
  await jobs.load();

  expect(await jobs.remove("2")).toEqual({ ok: true });
  jobs.hear({ type: "deleted", job_id: "2" });
  jobs.hear({ type: "job", job: job("2") });
  await jobs.load();

  expect(calls.filter(([method]) => method === "DELETE")).toEqual([
    ["DELETE", "/api/jobs/2"],
  ]);
  expect(store.get().jobs.map(({ id }) => id)).toEqual(["1"]);
});

test("a chat that another device already deleted counts as deleted", async () => {
  const { jobs } = jobsAnswering(() => {
    throw new ApiError(404, "job_not_found");
  });
  expect(await jobs.remove("1")).toEqual({ ok: true });
});

test("a chat that could not be deleted stays", async () => {
  const { jobs, store } = jobsAnswering(
    () => {
      throw new ApiError(500, "internal_error");
    },
    { ...emptyJobs, jobs: [job("1")] },
  );
  expect(await jobs.remove("1")).toEqual({ ok: false, problem: "failed" });
  expect(store.get().jobs).toHaveLength(1);
});

test("an open chat that another device deletes is shown as gone", async () => {
  const { jobs, store } = jobsAnswering(openJobOne);
  await jobs.open("1");

  jobs.hear({ type: "deleted", job_id: "1" });

  expect(store.get().jobs).toEqual([]);
  expect(store.get().open?.reading).toBe("missing");
});

test("a chat deleted while the page was offline is gone after the next read", async () => {
  let listed = [job("3"), job("2")];
  const { jobs, store } = jobsAnswering(() => ({ jobs: listed, more: true }), {
    ...emptyJobs,
    jobs: [job("1")],
  });
  await jobs.load();
  listed = [job("3"), job("15")];

  await jobs.load();

  expect(store.get().jobs.map(({ id }) => id)).toEqual(["3", "15", "1"]);
});
