import type { Page } from "@playwright/test";
import {
  expect,
  expectAccessible,
  expectNoSidewaysScroll,
  signedInTest,
  startChat,
} from "./core";

const suggest = (text: string) => ({
  pieces: [],
  webCalls: [{ tool: "suggest_note", arguments: { action: "add", text } }],
});

const notes = (page: Page) =>
  page.getByRole("list", { name: "Notes" }).getByRole("listitem");

const brain = (page: Page, state: "on" | "off") =>
  page
    .getByRole("button", { name: `Memory is switched ${state}` })
    .filter({ visible: true });

signedInTest(
  "a note suggested in one chat reaches others once approved and is gone once deleted",
  async ({ page, standIn, complaints }) => {
    standIn.replies.push(
      suggest("No trains before 08:00."),
      { pieces: ["Take the 08:12."] },
      { pieces: ["Not known yet."] },
      { pieces: ["Known."] },
      { pieces: ["Forgotten."] },
    );
    const chat = await startChat(page, "Find a train");
    await page.goto(chat);
    await expect(page.getByRole("main")).toContainText("Take the 08:12.");
    const asked = page.getByRole("region", { name: "Remember this?" });
    await expect(asked).toContainText("No trains before 08:00.");
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);

    await page.goto(await startChat(page, "Before"));
    await expect(page.getByRole("main")).toContainText("Not known yet.");
    await expect(asked).toBeHidden();
    expect(JSON.stringify(standIn.asked[2])).not.toContain("No trains before");

    await page.goto(chat);
    await asked
      .getByRole("button", { name: "Remember this note", exact: true })
      .click();
    await expect(asked).toBeHidden();
    await page.goto(await startChat(page, "After"));
    await expect(page.getByRole("main")).toContainText("Known.");
    expect(JSON.stringify(standIn.asked[3])).toContain(
      "- [1] No trains before 08:00.",
    );

    await page.goto("/settings/memory");
    await expect(notes(page)).toHaveCount(1);
    await expect(
      notes(page).getByRole("link", { name: "Find a train" }),
    ).toHaveAttribute("href", chat);
    await page.getByRole("button", { name: /^Delete the note/ }).click();
    await expectAccessible(page);
    await page.getByRole("button", { name: "Delete this note" }).click();
    await expect(page.getByText("No notes yet.")).toBeVisible();
    await page.goto(await startChat(page, "Later"));
    await expect(page.getByRole("main")).toContainText("Forgotten.");
    expect(JSON.stringify(standIn.asked[4])).not.toContain("No trains before");
    expect(complaints).toEqual([]);
  },
);

signedInTest(
  "the owner answers, adds and changes notes in Settings",
  async ({ page, standIn }) => {
    standIn.replies.push(
      {
        pieces: [],
        webCalls: ["Likes tea.", "Has a cat."].map((text) => ({
          tool: "suggest_note",
          arguments: { action: "add", text },
        })),
      },
      { pieces: ["Fine."] },
    );
    await page.goto(await startChat(page, "Chat with me"));
    await expect(page.getByRole("main")).toContainText("Fine.");

    await page.goto("/settings");
    const row = page
      .getByRole("navigation", { name: "Settings" })
      .getByRole("link", { name: /^Memory/ });
    await expect(row).toHaveAccessibleName("Memory 2 waiting for you");
    await row.click();
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);
    await page
      .getByRole("button", {
        name: "Remember this note: Likes tea.",
        exact: true,
      })
      .click();
    await page
      .getByRole("button", { name: "Don’t remember this note: Has a cat." })
      .click();
    await expect(notes(page)).toHaveCount(1);
    await expect(
      page.getByRole("heading", { name: "Waiting for you" }),
    ).toBeHidden();

    await page.getByRole("button", { name: "Add a note" }).click();
    const field = page.getByRole("textbox", { name: "Note" });
    await expect(field).toBeFocused();
    await field.fill("Likes tea.");
    await page.getByRole("button", { name: "Save this note" }).click();
    await expect(field).toHaveAccessibleDescription(
      "Memory already holds this note.",
    );
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);
    await field.fill("Prefers pounds.");
    await field.press("Enter");
    await expect(notes(page)).toHaveCount(2);
    await expect(notes(page).first()).toContainText("Today · you");

    await page
      .getByRole("button", { name: "Change the note: Prefers pounds." })
      .click();
    await field.fill("Prefers euros.");
    await field.press("Escape");
    await expect(notes(page).first()).toContainText("Prefers pounds.");
    await page
      .getByRole("button", { name: "Change the note: Prefers pounds." })
      .click();
    await field.fill("Prefers euros.");
    await field.press("Enter");
    await expect(notes(page).first()).toContainText("Prefers euros.");
    await expect(page.getByText("0.0 of 8 KB")).toBeVisible();
  },
);

signedInTest(
  "a chat with memory switched off is not given notes",
  async ({ page, standIn }) => {
    await page.request.post("/api/notes", { data: { text: "Likes tea." } });
    standIn.replies.push({ pieces: ["Hello."] });
    await page.goto("/");
    await brain(page, "on").click();
    await page.getByRole("switch", { name: "Memory" }).press("Space");
    await expectAccessible(page, { searching: true });
    await expectNoSidewaysScroll(page);
    await page.keyboard.press("Escape");
    await expect(brain(page, "off")).toHaveAttribute(
      "title",
      "Memory is switched off",
    );
    await page
      .getByRole("textbox", { name: "Say what you want done" })
      .fill("Hello");
    await page.getByRole("button", { name: "Start this chat" }).click();
    await expect(page.getByRole("main")).toContainText("Hello.");

    const asked = JSON.stringify(standIn.asked[0]);
    expect(asked).not.toContain("Likes tea.");
    expect(asked).not.toContain('"suggest_note"');
    expect(asked).toContain("Memory is switched off for this chat");

    await brain(page, "off").click();
    await page.getByRole("switch", { name: "Memory" }).press("Space");
    await page.keyboard.press("Escape");
    await expect(brain(page, "off")).toBeHidden();
    await expectAccessible(page);
  },
);

signedInTest(
  "the owner's own instructions replace the default until it is put back",
  async ({ page, standIn, complaints }) => {
    standIn.replies.push({ pieces: ["Bonjour."] });
    await page.goto("/settings/instructions");
    const field = page.getByLabel("For every chat");
    const save = page.getByRole("button", { name: "Save instructions" });
    const back = page.getByRole("button", { name: "Back to default" });
    await expect(field).toHaveValue(/^You are JamJar/);
    await expect(back).toBeHidden();
    await expect(save).toHaveAttribute("aria-disabled", "true");
    const first = await field.inputValue();

    await field.fill("");
    await expect(save).toHaveAttribute("aria-disabled", "true");
    await expect(page.getByText(/go back to the default/)).toBeVisible();
    await expectAccessible(page);
    await field.fill("Answer in French.");
    await save.click();
    await expect(page.getByText("Saved.")).toBeAttached();
    await expectNoSidewaysScroll(page);

    await page.goto(await startChat(page, "Hello"));
    await expect(page.getByRole("main")).toContainText("Bonjour.");
    expect(JSON.stringify(standIn.asked[0])).toContain("Answer in French.");
    expect(JSON.stringify(standIn.asked[0])).not.toContain("You are JamJar");

    await page.goto("/settings/instructions");
    await expect(field).toHaveValue("Answer in French.");
    await back.click();
    await expect(field).toHaveValue(first);
    await save.click();
    await expect(page.getByText("Saved.")).toBeAttached();
    await expect(back).toBeHidden();
    expect(complaints).toEqual([]);
  },
);
