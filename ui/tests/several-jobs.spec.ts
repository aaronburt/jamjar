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

async function expectCannotEnd(page: Page, isMobile: boolean) {
  const more = page.getByRole("button", { name: "More for this chat" });
  if (!isMobile) {
    await expect(more).toBeHidden();
    return;
  }
  await more.click();
  await expect(
    page.getByRole("switch", { name: "Safety check" }),
  ).toBeVisible();
  await expect(page.getByRole("button", { name: "Mark as done" })).toBeHidden();
  await page.keyboard.press("Escape");
}

signedInTest(
  "a job past the limit says it is queued, and starts when the limit is raised",
  async ({ page, standIn, isMobile }) => {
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
    await expectCannotEnd(page, isMobile);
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
  async ({ page, standIn, isMobile }) => {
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
    await expectCannotEnd(page, isMobile);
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

signedInTest("older jobs are loaded on request", async ({ page, standIn }) => {
  for (let number = 1; number <= 51; number++) {
    standIn.replies.push({ pieces: ["Hello."] });
    await page.request.post("/api/jobs", {
      data: { message: `Job ${number}` },
    });
  }
  await page.goto("/chats");
  const main = page.getByRole("main");
  await expect(main.getByRole("listitem")).toHaveCount(50);
  await expectAccessible(page);

  await main.getByRole("button", { name: "Show older chats" }).click();

  await expect(main.getByRole("listitem")).toHaveCount(51);
  await expect(main.getByRole("link", { name: /^Job 1 Done/ })).toBeFocused();
  await expect(
    main.getByRole("button", { name: "Show older chats" }),
  ).toBeHidden();
});
