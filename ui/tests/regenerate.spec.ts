import {
  expect,
  expectAccessible,
  expectNoSidewaysScroll,
  signedInTest,
  startChat,
} from "./core";
import { gate } from "./stand-in";

signedInTest(
  "a reply is regenerated, and the first one can be shown again",
  async ({ page, standIn, complaints }) => {
    const writing = gate();
    standIn.replies.push(
      { pieces: ["Looking."], steps: [{ command: "ls" }] },
      { pieces: ["Plum jam."] },
      { pieces: ["Quince jam."], beforeEnd: writing.closed },
      { pieces: ["Glad you like it."] },
    );
    standIn.commands.push({ pieces: ["jars\n"] });
    await page.goto(await startChat(page, "Name a jam"));
    const chat = page.getByRole("region", { name: "Conversation" });
    await expect(chat).toContainText("Plum jam.");
    const regenerate = chat.getByRole("button", {
      name: "Regenerate this reply",
    });
    await expect(
      chat.getByRole("button", { name: "Previous reply" }),
    ).toHaveCount(0);

    await regenerate.click();

    await expect(chat).toContainText("Quince jam.");
    await expect(chat).not.toContainText("Plum jam.");
    await expect(regenerate).toHaveCount(0);
    writing.open();
    await expect(regenerate).toBeVisible();
    await expect(chat).toContainText("Reply 2 of 2");
    await expect(
      chat.getByRole("button", { name: "Next reply" }),
    ).toHaveAttribute("aria-disabled", "true");
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);

    const previous = chat.getByRole("button", { name: "Previous reply" });
    await previous.click();

    await expect(chat).toContainText("Plum jam.");
    await expect(chat).not.toContainText("Quince jam.");
    await expect(chat).toContainText("Reply 1 of 2");
    await expect(previous).toBeFocused();

    const box = page.getByRole("textbox", { name: "Add to this chat" });
    await box.fill("Lovely");
    await page.getByRole("button", { name: "Send", exact: true }).click();
    await expect(chat).toContainText("Glad you like it.");
    expect(JSON.stringify(standIn.asked.at(-1))).toContain("Plum jam.");
    expect(JSON.stringify(standIn.asked.at(-1))).not.toContain("Quince jam.");
    await expect(regenerate).toHaveCount(1);
    await chat.getByRole("button", { name: "Next reply" }).click();
    await expect(chat).toContainText("Quince jam.");
    await expect(chat).toContainText("Glad you like it.");
    await page.reload();
    await expect(chat).toContainText("Quince jam.");
    expect(complaints).toEqual([]);
  },
);

signedInTest(
  "a reply is copied with its formatting and as Markdown",
  async ({ page, standIn, context, browserName }) => {
    signedInTest.skip(
      browserName !== "chromium",
      "Only Chromium lets a test read the clipboard.",
    );
    await context.grantPermissions(["clipboard-read", "clipboard-write"]);
    const reply =
      "## Jams\n\n**Plum** is best.\n\n| Jam | Jars |\n| --- | ---: |\n| Plum | 3 |";
    standIn.replies.push(
      { pieces: ["Looking."], steps: [{ command: "ls" }] },
      { pieces: [reply] },
    );
    standIn.commands.push({ pieces: ["jars\n"] });
    await page.goto(await startChat(page, "Compare jams"));
    const chat = page.getByRole("region", { name: "Conversation" });

    await chat.getByRole("button", { name: "Copy this reply" }).click();

    await expect(chat.getByText("Copied", { exact: true })).toBeAttached();
    const copied = await page.evaluate(async () => {
      const [item] = await navigator.clipboard.read();
      const read = async (type: string) =>
        (await item?.getType(type))?.text() ?? "";
      return { text: await read("text/plain"), html: await read("text/html") };
    });
    expect(copied.text).toBe(reply);
    expect(copied.html).toContain("<h2>Jams</h2>");
    expect(copied.html).toContain("<strong>Plum</strong> is best.");
    expect(copied.html).toMatch(/<td[^>]*>3<\/td>/);
    expect(copied.html).not.toMatch(/class=|Looking/);
  },
);

signedInTest(
  "a browser that refuses to copy says so",
  async ({ page, standIn }) => {
    await page.addInitScript(() =>
      Object.defineProperty(navigator, "clipboard", { value: undefined }),
    );
    standIn.replies.push({ pieces: ["Plum."] });
    await page.goto(await startChat(page, "Name a jam"));

    await page.getByRole("button", { name: "Copy this reply" }).click();

    await expect(
      page.getByText("JamJar could not copy this reply."),
    ).toBeVisible();
    await expectAccessible(page);
  },
);

signedInTest(
  "a stopped chat with no reply can be tried again",
  async ({ page, standIn }) => {
    const never = gate();
    standIn.replies.push(
      { pieces: [], before: never.closed },
      { pieces: ["Plum."] },
    );
    await page.goto(await startChat(page, "Name a jam"));
    await page.getByRole("button", { name: "Stop", exact: true }).click();
    const chat = page.getByRole("region", { name: "Conversation" });

    await chat.getByRole("button", { name: "Regenerate this reply" }).click();

    await expect(chat).toContainText("Plum.");
    await expect(chat).not.toContainText("Reply 1 of");
    never.open();
  },
);
