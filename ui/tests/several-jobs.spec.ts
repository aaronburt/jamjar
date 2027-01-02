import type { Page } from "@playwright/test";
import {
  expect,
  expectAccessible,
  expectNoSidewaysScroll,
  openSteps,
  signedInTest,
  startChat,
} from "./core";
import { gate } from "./stand-in";

async function expectCannotEnd(page: Page) {
  const more = page.getByRole("button", { name: "More for this chat" });
  await more.click();
  await expect(
    page.getByRole("button", { name: "Delete this chat" }),
  ).toBeVisible();
  await expect(page.getByRole("button", { name: "Mark as done" })).toBeHidden();
  await page.keyboard.press("Escape");
}

signedInTest(
  "a job past the limit says it is queued, and starts when the limit is raised",
  async ({ page, standIn }) => {
    const never = gate();
    standIn.replies.push(
      { pieces: ["Busy."], beforeEnd: never.closed },
      { pieces: ["My turn."] },
    );
    await page.goto("/settings/chats");
    const limit = page.getByLabel("Chats working at once");
    await expect(limit).toHaveValue("3");
    await expectAccessible(page);
    await limit.fill("11");
    await limit.blur();
    await expect(limit).toHaveAccessibleDescription(
      /Type a whole number from 1 to 10\./,
    );
    await expectAccessible(page);
    await limit.fill("1");
    await limit.blur();
    await expect(page.getByText("Saved.")).toBeAttached();
    await startChat(page, "First");
    const second = await startChat(page, "Second");

    await page.goto(second);
    const main = page.getByRole("main");
    await expect(main).toContainText(
      "1 chat is working, which is the limit in Settings. This one starts when it finishes.",
    );
    await expectCannotEnd(page);
    await expectAccessible(page);

    await page.request.put("/api/settings", {
      data: { numbers: { jobs_at_once: 2 } },
    });

    await expect(main).toContainText("My turn.");
    never.open();
  },
);

signedInTest(
  "a message to a working job drops the steps that were still to come",
  async ({ page, standIn }) => {
    const running = gate();
    standIn.replies.push(
      {
        pieces: ["Two steps."],
        steps: [
          { command: "ls", description: "List the photos" },
          { command: "rm *", description: "Delete the photos" },
        ],
      },
      { pieces: ["Nothing was deleted."] },
    );
    standIn.commands.push({ pieces: ["a.jpg\n"], beforeEnd: running.closed });
    const chat = await startChat(page, "Tidy up");
    await page.goto(chat);
    const steps = page
      .getByRole("list", { name: "Steps" })
      .getByRole("listitem");
    await expect(steps.nth(0)).toContainText("Working: List the photos");

    const box = page.getByLabel("Add to this chat");
    await expect(page.getByRole("button", { name: "Stop" })).toBeVisible();
    await box.fill("Keep them all");
    await expect(page.getByRole("button", { name: "Stop" })).toBeHidden();
    await expect(page.getByRole("button", { name: "Send" })).toBeVisible();
    await box.press("Enter");
    await expect(page.getByRole("main")).toContainText("Keep them all");
    running.open();

    await expect(page.getByRole("main")).toContainText("Nothing was deleted.");
    await openSteps(page);
    await expect(steps.nth(0)).toContainText("Done: List the photos");
    await expect(steps.nth(1)).toContainText("Not run: Delete the photos");
    await expectAccessible(page);
  },
);

signedInTest(
  "a question waits for the owner, and the job can then be marked done",
  async ({ page, standIn }) => {
    standIn.replies.push(
      {
        pieces: ["I found two folders."],
        webCalls: [
          {
            tool: "ask_owner",
            arguments: { question: "Which one holds the photos?" },
          },
        ],
      },
      { pieces: ["Thank you."] },
    );
    const chat = await startChat(page, "Sort them");
    await page.goto(chat);
    const main = page.getByRole("main");
    await expect(main).toContainText("Waiting for you");
    await expect(page.getByRole("article").last()).toContainText(
      "Which one holds the photos?",
    );
    await expect(page.getByRole("list", { name: "Steps" })).toBeHidden();
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);

    await page.getByRole("button", { name: "More for this chat" }).click();
    await expectAccessible(page, { searching: true });
    await page.getByRole("button", { name: "Mark as done" }).click();

    await expect(main).toContainText(/Done at/);
    await expect(
      page.getByRole("region", { name: "Conversation" }),
    ).toBeFocused();
    await expectCannotEnd(page);
    await page.getByLabel("Add to this chat").fill("The second");
    await page.getByRole("button", { name: "Send" }).click();
    await expect(main).toContainText("Thank you.");
  },
);

signedInTest(
  "a job paused after its model calls asks whether to keep going",
  async ({ page, standIn }) => {
    await page.request.put("/api/settings", {
      data: { numbers: { pause_after: 10 } },
    });
    for (let call = 0; call < 10; call++) {
      standIn.replies.push({ pieces: [], steps: [{ command: "ls" }] });
      standIn.commands.push({ pieces: ["a.jpg\n"] });
    }
    const chat = await startChat(page, "Loop");
    await page.goto(chat);

    const asking = page.getByRole("region", {
      name: "Keep going with this chat?",
    });
    await expect(asking).toContainText(
      "Paused after 10 model calls. Reply to continue.",
    );
    await expect(page.getByPlaceholder("Reply to this chat")).toBeVisible();
    await expectAccessible(page);
  },
);

async function countDone(page: Page): Promise<number> {
  const read = async (address: string) => {
    const answer = await page.request.get(address);
    return (
      (await answer.json()) as {
        jobs: { id: string; status: string; updated_at: string }[];
      }
    ).jobs;
  };
  const newest = await read("/api/jobs");
  const last = newest.at(-1);
  const older = await read(`/api/jobs?before=${last?.updated_at},${last?.id}`);
  return [...newest, ...older].filter(({ status }) => status === "done").length;
}

signedInTest(
  "older jobs are loaded on request, and one that changed first is not listed twice",
  async ({ page, standIn }) => {
    const late = gate();
    standIn.replies.push({ pieces: ["Hello."], beforeEnd: late.closed });
    await startChat(page, "Job 1");
    await expect.poll(() => standIn.asked.length).toBe(1);
    for (let number = 2; number <= 52; number++) {
      standIn.replies.push({ pieces: ["Hello."] });
      await startChat(page, `Job ${number}`);
    }
    await expect.poll(() => countDone(page), { timeout: 15_000 }).toBe(51);
    await page.goto("/chats");
    const main = page.getByRole("main");
    await expect(main.getByRole("listitem")).toHaveCount(50);
    await expectAccessible(page);
    const before = Math.floor(Date.now() / 1000);
    await expect
      .poll(() => Math.floor(Date.now() / 1000))
      .toBeGreaterThan(before);
    late.open();
    await expect(main.getByRole("listitem").first()).toContainText("Job 1Done");
    await expect(main.getByRole("listitem")).toHaveCount(51);

    await main.getByRole("button", { name: "Show older chats" }).click();

    await expect(main.getByRole("listitem")).toHaveCount(52);
    await expect(
      main.getByRole("listitem").last().getByRole("link"),
    ).toBeFocused();
    await expect(
      main.getByRole("button", { name: "Show older chats" }),
    ).toBeHidden();
  },
);
