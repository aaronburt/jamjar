import type { Page } from "@playwright/test";
import {
  chatAddress,
  expect,
  expectAccessible,
  expectNoSidewaysScroll,
  expectReadyToType,
  openSteps,
  signedInTest,
  startChat,
} from "./core";
import { gate } from "./stand-in";

const modelButton = (page: Page, model: string) =>
  page
    .getByRole("button", { name: `Model for this chat: ${model}` })
    .filter({ visible: true });

async function pickOther(page: Page) {
  await modelButton(page, "vllm/test-model").click();
  const panel = page.getByRole("dialog", { name: "Model for this chat" });
  const model = panel.getByRole("combobox");
  await expectReadyToType(model);
  await expectAccessible(page, { searching: true });
  await expectNoSidewaysScroll(page);
  await model.fill("oth");
  await model.press("Enter");
  await expect(panel).toBeHidden();
  await expect(modelButton(page, "vllm/other")).toBeVisible();
}

const defaultModel = async (page: Page) => {
  const answer = await page.request.get("/api/settings");
  return ((await answer.json()) as { settings: { default_model: string } })
    .settings.default_model;
};

async function pick(page: Page, files: { name: string; text: string }[]) {
  await expect(page.getByRole("button", { name: "Add files" })).toBeVisible();
  await page.locator("input[type=file]").setInputFiles(
    files.map(({ name, text }) => ({
      name,
      mimeType: "text/plain",
      buffer: Buffer.from(text),
    })),
  );
}

signedInTest(
  "a chat's model changes for its next step and leaves the default alone",
  async ({ page, standIn, complaints }) => {
    standIn.replies.push({ pieces: ["First."] }, { pieces: ["Second."] });
    await page.goto(await startChat(page, "Say something"));
    await expect(page.getByRole("main")).toContainText("First.");

    await pickOther(page);
    await page.getByRole("textbox", { name: /this chat/ }).fill("Again");
    await page.getByRole("button", { name: "Send" }).click();

    await expect(page.getByRole("main")).toContainText("Second.");
    expect(standIn.asked).toMatchObject([
      { model: "test-model" },
      { model: "other" },
    ]);
    expect(await defaultModel(page)).toBe("vllm/test-model");
    expect(complaints).toEqual([]);
  },
);

signedInTest(
  "a new chat starts with the model and safety check chosen for it, and only it",
  async ({ page, standIn }) => {
    standIn.replies.push({ pieces: ["Hello."] });
    await page.goto("/");
    await pickOther(page);
    await page
      .getByRole("button", {
        name: "What this chat can do: everything. Safety check, on",
      })
      .filter({ visible: true })
      .click();
    await page.getByRole("switch", { name: "Safety check" }).press("Space");
    await expect(
      page.getByText("You allow or deny each web call."),
    ).toBeVisible();
    await expectAccessible(page, { searching: true });
    await page.keyboard.press("Escape");
    await page
      .getByRole("textbox", { name: "Say what you want done" })
      .fill("Say hello");
    await page.getByRole("button", { name: "Start this chat" }).click();

    await expect(page).toHaveURL(chatAddress);
    await expect(modelButton(page, "vllm/other")).toBeVisible();
    await expect(
      page.getByRole("button", {
        name: "What this chat can do: everything. Safety check, off",
      }),
    ).toBeVisible();
    await expect(page.getByRole("main")).toContainText("Hello.");
    expect(standIn.asked).toMatchObject([{ model: "other" }]);

    await page.goto("/");
    await expect(modelButton(page, "vllm/test-model")).toBeVisible();
    await expect(
      page
        .getByRole("button", {
          name: "What this chat can do: everything. Safety check, on",
        })
        .filter({ visible: true }),
    ).toBeVisible();
  },
);

signedInTest(
  "with the safety check off, each web call waits for the owner",
  async ({ page, standIn, isMobile }) => {
    const reading = gate();
    standIn.replies.push(
      { pieces: ["Hello."] },
      {
        pieces: [],
        before: reading.closed,
        webCalls: [
          {
            tool: "web_search",
            arguments: { words: "hats", reason: "You asked about hats" },
          },
        ],
      },
      { pieces: ["Ten hats it is."] },
    );
    standIn.webAnswers.push("Ten hats");
    await page.goto(await startChat(page, "Say hello"));
    await expect(page.getByRole("main")).toContainText("Hello.");

    await page
      .getByRole("button", {
        name: isMobile
          ? "More for this chat"
          : "What this chat can do: everything. Safety check, on",
      })
      .click();
    await page.getByRole("switch", { name: "Safety check" }).press("Space");
    await expect(
      page.getByRole("switch", { name: "Safety check" }),
    ).not.toBeChecked();
    await expectNoSidewaysScroll(page);
    await page.keyboard.press("Escape");
    await expect(
      page.getByRole("button", {
        name: "What this chat can do: everything. Safety check, off",
      }),
    ).toBeVisible();

    await page
      .getByRole("textbox", { name: /this chat/ })
      .fill("Find me some hats");
    await page.getByRole("button", { name: "Send" }).click();
    reading.open();
    const request = page.getByRole("region", {
      name: "Allow this web search?",
    });
    await expect(request).toContainText("hats");
    await expect(request).toContainText("“You asked about hats”");
    await expect(request).not.toContainText("safety check");
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);
    expect(standIn.webCalls).toEqual([]);

    await request.getByRole("button", { name: "Allow", exact: true }).click();
    await expect(page.getByRole("main")).toContainText("Ten hats it is.");
    await openSteps(page);
    await expect(page.getByRole("main")).toContainText("You allowed this.");
    expect(standIn.webCalls).toHaveLength(1);
  },
);

signedInTest(
  "added files go into the chat with the message",
  async ({ page, standIn, complaints }) => {
    standIn.replies.push({ pieces: ["Read both."] });
    await page.goto("/");
    const chosen = page.waitForEvent("filechooser");
    await page.getByRole("button", { name: "Add files" }).click();
    expect((await chosen).isMultiple()).toBe(true);
    await pick(page, [
      { name: "shortlist.csv", text: "model,kWh" },
      { name: "a long name that needs to wrap on phones.pdf", text: "pdf" },
      { name: "wrong.txt", text: "wrong" },
    ]);
    const files = page.getByRole("list", { name: "Files to send" });
    await expect(files).toContainText("shortlist.csv 9 bytes");
    await expect(files).toContainText("wrong.txt 5 bytes");
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);

    await page.getByRole("button", { name: "Remove wrong.txt" }).click();
    await expect(files.getByRole("listitem")).toHaveCount(2);
    await expect(
      page.getByRole("textbox", { name: "Say what you want done" }),
    ).toBeFocused();
    await page.keyboard.press("Enter");

    await expect(page).toHaveURL(chatAddress);
    await expect(
      page.getByRole("heading", { level: 1, name: /^shortlist\.csv/ }),
    ).toBeVisible();
    await expect(page.getByRole("main")).toContainText("Read both.");
    await expect(
      page.getByRole("list", { name: "Files you added" }),
    ).toContainText("shortlist.csv 9 bytes");
    expect(standIn.files).toEqual([
      { name: "shortlist.csv", text: "model,kWh" },
      { name: "a long name that needs to wrap on phones.pdf", text: "pdf" },
    ]);
    expect(JSON.stringify(standIn.asked)).toContain("uploads/shortlist.csv");
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);
    expect(complaints).toEqual([]);
  },
);

signedInTest(
  "sending waits for a file that is still being added",
  async ({ page, standIn }) => {
    const sending = gate();
    await page.route("**/api/uploads?*", async (route) => {
      await sending.closed;
      await route.continue();
    });
    standIn.replies.push({ pieces: ["Hello."] }, { pieces: ["Got it."] });
    await page.goto(await startChat(page, "Say hello"));
    await expect(page.getByRole("main")).toContainText("Hello.");
    await pick(page, [{ name: "notes.txt", text: "notes" }]);
    await expect(
      page.getByRole("progressbar", { name: "Adding notes.txt" }),
    ).toBeVisible();
    await expectAccessible(page);

    const send = page.getByRole("button", { name: "Send" });
    await send.click();
    await expect(send).toHaveAttribute("aria-busy", "true");
    expect(standIn.asked).toHaveLength(1);

    sending.open();
    await expect(page.getByRole("main")).toContainText("Got it.");
    await expect(
      page.getByRole("list", { name: "Files to send" }),
    ).toBeHidden();
    expect(standIn.files).toEqual([{ name: "notes.txt", text: "notes" }]);
  },
);

signedInTest(
  "a file that could not be added stops the message until it is taken out",
  async ({ page, standIn }) => {
    await page.route("**/api/uploads?*", (route) =>
      route.fulfill({ status: 413, body: "Too big" }),
    );
    standIn.replies.push({ pieces: ["Hello."] }, { pieces: ["Fine."] });
    await page.goto(await startChat(page, "Say hello"));
    await expect(page.getByRole("main")).toContainText("Hello.");
    await pick(page, [{ name: "film.mov", text: "film" }]);
    await expect(page.getByRole("alert")).toHaveText("film.mov Over 100 MB");
    const box = page.getByRole("textbox", { name: /this chat/ });
    await box.fill("Go on without it");
    await box.press("Enter");
    await expect(box).toHaveAccessibleDescription(
      "Take out the files that could not be added, then send.",
    );
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);
    expect(standIn.asked).toHaveLength(1);

    await page.getByRole("button", { name: "Remove film.mov" }).click();
    await box.press("Enter");
    await expect(page.getByRole("main")).toContainText("Fine.");
  },
);

signedInTest(
  "a heading that is given focus has no outline, and controls keep theirs",
  async ({ page, standIn }) => {
    standIn.replies.push({ pieces: ["Hello."] });
    await page.goto("/");
    const box = page.getByRole("textbox", { name: "Say what you want done" });
    await box.fill("Say hello");
    await box.press("Enter");
    await expect(page).toHaveURL(chatAddress);
    const heading = page.getByRole("heading", { level: 1 });
    await expect(heading).toBeFocused();
    await expect(heading).toHaveCSS("outline-style", "none");

    await page.keyboard.press("Tab");
    await expect(page.locator(":focus")).toHaveCSS("outline-style", "solid");
    await expect(page.locator(":focus")).toHaveCSS("outline-width", "3px");
  },
);

signedInTest(
  "chats that need the owner come first, with the only lids",
  async ({ page, standIn, isMobile }) => {
    const never = gate();
    const statusIs = (chat: string, status: string) =>
      expect
        .poll(async () => {
          const answer = await page.request.get(
            chat.replace("/chats/", "/api/jobs/"),
          );
          return ((await answer.json()) as { job: { status: string } }).job
            .status;
        })
        .toBe(status);
    standIn.replies.push({
      pieces: [],
      webCalls: [
        { tool: "web_search", arguments: { words: "hats", reason: "Hats" } },
      ],
    });
    const waits = await page.request.post("/api/jobs", {
      data: { message: "Waits", safety_check: false },
    });
    const { job } = (await waits.json()) as { job: { id: string } };
    await statusIs(`/chats/${job.id}`, "waiting");
    const failed = await startChat(page, "Breaks");
    await statusIs(failed, "failed");
    standIn.replies.push({ pieces: ["Hello."] });
    await statusIs(await startChat(page, "Finishes"), "done");
    standIn.replies.push({ pieces: ["Busy."], beforeEnd: never.closed });
    const working = await startChat(page, "Works on");

    await page.goto("/chats");
    const main = page.getByRole("main");
    const rows = (name: string) =>
      main.getByRole("list", { name }).getByRole("link");
    await expect(rows("Need you")).toHaveText([/^Waits/, /^Breaks/]);
    await expect(rows("Need you").locator("svg")).toHaveCount(2);
    await expect(rows("Other chats")).toHaveText([/^Works on/, /^Finishes/]);
    await expect(rows("Other chats").locator("svg")).toHaveCount(0);
    await expect(rows("Other chats")).not.toContainText([/\d:\d\d/]);
    await expectAccessible(page);

    if (isMobile) {
      await page.goto(working);
      await expect(
        page
          .getByRole("list", { name: "Other chats that need you" })
          .getByRole("link"),
      ).toHaveCount(2);
      await page.goto("/chats");
    }
    await page.request.post(failed.replace("/chats/", "/api/jobs/") + "/done");
    await expect(rows("Need you")).toHaveText([/^Waits/]);
    never.open();
  },
);
