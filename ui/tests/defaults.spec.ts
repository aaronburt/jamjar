import type { Page } from "@playwright/test";
import {
  expect,
  expectAccessible,
  expectNoSidewaysScroll,
  signedInTest,
} from "./core";

const more = (page: Page) =>
  page.getByRole("button", { name: "More", exact: true });

const folded = [
  ["models", ["Longest reply", "Give up on a reply after", "Retries after"]],
  [
    "chats",
    [
      "Check titles every",
      "Stop a command after",
      "Output read from a step",
      "Chats shown in a search",
      "Largest file",
      "Files in a message",
      "Clear unsent files after",
      "Results per search",
      "Stop loading a page after",
      "Text read from a page",
    ],
  ],
  ["instructions", ["For chat titles"]],
  ["memory", ["Longest note", "Room for notes"]],
  [
    "sign-in",
    [
      "Stay signed in for",
      "Wrong passwords before a wait",
      "Length of the wait",
      "Shortest password",
    ],
  ],
] as const;

signedInTest(
  "rarely changed settings wait under More in their own section",
  async ({ page, complaints }) => {
    for (const [section, labels] of folded) {
      await page.goto(`/settings/${section}`);
      await expect(more(page)).toHaveAttribute("aria-expanded", "false");
      for (const label of labels) {
        await expect(page.getByLabel(label)).toBeHidden();
      }
      await more(page).click();
      for (const label of labels) {
        await expect(page.getByLabel(label)).toBeVisible();
      }
      await expectAccessible(page);
      await expectNoSidewaysScroll(page);
      await page.setViewportSize({ width: 320, height: 700 });
      await expect(() => expectNoSidewaysScroll(page)).toPass();
      await page.setViewportSize({ width: 1280, height: 800 });
    }
    expect(complaints).toEqual([]);
  },
);

signedInTest(
  "a changed number is kept, and an arrow puts the starting one back",
  async ({ page }) => {
    await page.goto("/settings/chats");
    await more(page).click();
    const output = page.getByLabel("Output read from a step");
    const back = page.getByRole("button", { name: /^Back to/ });
    await expect(output).toHaveValue("32,000");
    await expect(back).toHaveCount(0);

    await output.fill("200,001");
    await output.blur();
    await expect(output).toHaveAccessibleDescription(
      /Type a whole number from 4,000 to 200,000\./,
    );
    await output.fill("64000");
    await output.blur();
    await expect(back).toHaveAccessibleName("Back to 32,000 characters");
    await expectAccessible(page);

    await page.reload();
    await more(page).click();
    await expect(output).toHaveValue("64,000");
    await back.click();
    await expect(output).toHaveValue("32,000");
    await expect(output).toBeFocused();
    await expect(back).toHaveCount(0);
    await page.reload();
    await more(page).click();
    await expect(output).toHaveValue("32,000");
  },
);

signedInTest(
  "a new chat starts with what Settings says, and can still differ",
  async ({ page, standIn }) => {
    await page.goto("/settings/chats");
    const start = page.getByRole("group", { name: "New chats start with" });
    const web = start.getByRole("button", { name: "Web" });
    await expect(start.getByRole("button", { pressed: true })).toHaveCount(4);
    await web.press("Space");
    await expect(web).toHaveAttribute("aria-pressed", "false");
    await expectAccessible(page);

    standIn.replies.push({ pieces: ["Hello."] });
    await page.goto("/");
    await page
      .getByRole("button", { name: "What this chat can do" })
      .filter({ visible: true })
      .click();
    await expect(page.getByRole("switch", { name: "Web" })).not.toBeChecked();
    await page.keyboard.press("Escape");
    const box = page.getByRole("textbox", { name: "Say what you want done" });
    await box.fill("Say hello");
    await box.press("Enter");
    await expect(page.getByRole("main")).toContainText("Hello.");
    const answer = await page.request.get("/api/jobs");
    const { jobs } = (await answer.json()) as { jobs: { web: boolean }[] };
    expect(jobs.map((job) => job.web)).toEqual([false]);
  },
);

signedInTest(
  "the home page asks the question Settings holds",
  async ({ page }) => {
    await page.goto("/settings/appearance");
    const question = page.getByLabel("Home page question");
    await expect(question).toHaveAttribute(
      "placeholder",
      "What should JamJar do?",
    );
    await question.fill("What is next?");
    await question.press("Enter");
    await expect(page.getByText("Saved.")).toBeAttached();
    await expectAccessible(page);
    await page.goto("/");
    await expect(
      page.getByRole("heading", { name: "What is next?" }),
    ).toBeVisible();

    await page.goto("/settings/appearance");
    await page
      .getByRole("button", { name: "Back to What should JamJar do?" })
      .click();
    await expect(question).toHaveValue("");
    await expect(page.getByText("Saved.")).toBeAttached();
    await page.goto("/");
    await expect(
      page.getByRole("heading", { name: "What should JamJar do?" }),
    ).toBeVisible();
  },
);

signedInTest(
  "what the chat titles model is told can be rewritten and put back",
  async ({ page }) => {
    await page.goto("/settings/instructions");
    await more(page).click();
    const box = page.getByLabel("For chat titles");
    const first = await box.inputValue();
    expect(first).not.toBe("");
    await box.fill("Name the chat like a newspaper headline.");
    await page.getByRole("button", { name: "Save title instructions" }).click();
    await expect(page.getByText("Saved.")).toBeAttached();
    await page.reload();
    await more(page).click();
    await expect(box).toHaveValue("Name the chat like a newspaper headline.");
    await page.getByRole("button", { name: "Back to default" }).click();
    await expect(box).toHaveValue(first);
  },
);

signedInTest(
  "a shorter password is taken once Settings allows it",
  async ({ page }) => {
    await page.goto("/settings/sign-in");
    await more(page).click();
    const shortest = page.getByLabel("Shortest password");
    await shortest.fill("12");
    await shortest.blur();
    await expect(page.getByText("Saved.")).toBeAttached();
    await page.getByRole("button", { name: "Change your password" }).click();
    await page.getByLabel("Current password").fill("a few words in a row");
    const chosen = page.getByLabel("New password");
    await chosen.fill("eleven char");
    await chosen.press("Enter");
    await expect(chosen).toHaveAccessibleDescription(
      /That password has 11 characters\. It needs at least 12\./,
    );
    await chosen.fill("twelve chars");
    await chosen.press("Enter");
    await expect(page.getByText("Your password is changed.")).toBeAttached();
  },
);
