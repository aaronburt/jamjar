import {
  chatAddress,
  expect,
  expectAccessible,
  expectNoSidewaysScroll,
  expectPageStaysPut,
  signedInTest,
  openSteps,
  startChat,
  test,
} from "./core";
import { gate } from "./stand-in";

test("the first start asks for a provider, then a model, then a name, then a job", async ({
  page,
  standIn,
  complaints,
}) => {
  await page.request.put("/api/password", {
    data: { new_password: "a few words in a row" },
  });
  standIn.replies.push({ pieces: ["Hello."] });
  await page.goto("/");
  await expectAccessible(page);
  await page.getByRole("button", { name: /Provider$/ }).click();
  await page.getByRole("option", { name: "vLLM" }).click();
  await page.getByLabel("vLLM address").fill(standIn.address);
  await expectAccessible(page);
  await expectNoSidewaysScroll(page);
  await page.getByRole("button", { name: "Save" }).click();

  const model = page.getByRole("combobox", { name: "Model" });
  await expect(model).toBeEnabled();
  await expectAccessible(page);

  await page.getByRole("button", { name: "Save this model" }).click();
  await expect(model).toHaveAccessibleDescription(/Choose a model first/);
  await expect(model).toBeFocused();
  await model.pressSequentially("test");
  await page.getByRole("option", { name: "test-model" }).click();
  await page.getByRole("button", { name: "Save this model" }).click();

  const name = page.getByLabel("Your name");
  await expect(
    page.getByRole("heading", { name: "What should JamJar call you?" }),
  ).toBeVisible();
  await expectAccessible(page);
  await expectNoSidewaysScroll(page);
  await name.press("Enter");
  await expect(name).toHaveAccessibleDescription("Type your name first.");
  await expect(name).toBeFocused();
  await name.fill("Sam");
  await name.press("Enter");

  const box = page.getByLabel("Say what you want done");
  await expect(
    page.getByRole("heading", { name: "What should JamJar do?" }),
  ).toBeVisible();
  await expect(
    page
      .getByTitle("Model for this chat: vllm/test-model")
      .filter({ visible: true }),
  ).toHaveCount(1);
  await expectAccessible(page);
  await box.fill("Say hello");
  await box.press("Enter");

  await expect(page).toHaveURL(chatAddress);
  await expect(page.getByRole("heading", { name: "Say hello" })).toBeFocused();
  await expect(page).toHaveTitle("Say hello · JamJar");
  await expect(page.getByRole("main")).toContainText(/Done at \d\d:\d\d/);
  await expect(page.getByRole("article").last()).toContainText("Hello.");
  expect(complaints).toEqual([]);
});

signedInTest(
  "a chat shows that it is thinking until its reply has words or a step runs",
  async ({ page, standIn }) => {
    const first = gate();
    const running = gate();
    const second = gate();
    const ending = gate();
    standIn.replies.push(
      {
        pieces: [],
        before: first.closed,
        steps: [{ command: "ls photos", description: "List the photos" }],
      },
      {
        pieces: ["\n\n", "One photo."],
        before: second.closed,
        beforeEnd: ending.closed,
      },
    );
    standIn.commands.push({ pieces: ["a.jpg\n"], beforeEnd: running.closed });
    await page.goto(await startChat(page, "Count the photos"));

    const thinking = page.getByRole("heading", { name: "JamJar is thinking" });
    await expect(thinking).toBeAttached();
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);
    await page.reload();
    await expect(thinking).toBeAttached();

    first.open();
    await expect(page.getByRole("main")).toContainText("Working: List");
    await expect(thinking).toHaveCount(0);

    running.open();
    await expect(thinking).toBeAttached();

    second.open();
    await expect(page.getByRole("main")).toContainText("One photo.");
    await expect(thinking).toHaveCount(0);
    ending.open();
    await expect(page.getByRole("main")).toContainText(/Done at/);
    await expect(thinking).toHaveCount(0);
  },
);

signedInTest(
  "the model's thoughts can be read while it thinks and afterwards",
  async ({ page, standIn }) => {
    const first = gate();
    const running = gate();
    const second = gate();
    const ending = gate();
    standIn.replies.push(
      {
        thinking: ["The folder ", "**first**."],
        afterThinking: first.closed,
        pieces: [],
        steps: [{ command: "ls photos", description: "List the photos" }],
      },
      {
        thinking: ["Only one photo."],
        afterThinking: second.closed,
        pieces: ["One photo."],
        beforeEnd: ending.closed,
      },
    );
    standIn.commands.push({ pieces: ["a.jpg\n"], beforeEnd: running.closed });
    await page.goto(await startChat(page, "Count the photos"));

    const main = page.getByRole("main");
    const thoughts = page.getByRole("button", { name: "Thoughts" });
    await expect(thoughts).toHaveAttribute("aria-expanded", "false");
    await expect(main).not.toContainText("The folder");
    await expectAccessible(page);
    await thoughts.click();
    await expect(main).toContainText("The folder **first**.");
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);

    first.open();
    await expect(main).toContainText("Working: List");
    await expect(main).toContainText("The folder **first**.");
    running.open();
    await expect(main).toContainText("Only one photo.");
    await expect(main).not.toContainText("The folder");
    await expect(thoughts).toHaveCount(2);

    second.open();
    await expect(
      page.getByRole("heading", { name: "JamJar is writing" }),
    ).toBeAttached();
    await expect(main).toContainText("Only one photo.");
    ending.open();
    await expect(main).toContainText(/Done at/);
    await expect(thoughts).toHaveCount(0);

    await page.reload();
    await openSteps(page);
    await expect(thoughts).toHaveCount(2);
    await expect(main).not.toContainText("The folder");
    await thoughts.first().click();
    await expect(main).toContainText("The folder **first**.");
    await expect(main).not.toContainText("Only one photo.");
    await expectAccessible(page);
  },
);

signedInTest(
  "a job is watched live, from its first words to its last",
  async ({ page, standIn }) => {
    const writing = gate();
    const running = gate();
    standIn.replies.push(
      {
        pieces: ["I will look ", "first."],
        beforeEnd: writing.closed,
        steps: [
          { command: "ls photos", description: "List the photos" },
          { command: "cat missing" },
        ],
      },
      { pieces: ["There is **one** photo.\nNothing else."] },
    );
    standIn.commands.push(
      { pieces: ["a.jpg\n"], beforeEnd: running.closed },
      { pieces: ["no such file\n"], exitCode: 1 },
    );
    await page.goto("/");
    await page.getByLabel("Say what you want done").fill("Sort the photos");
    await page.getByRole("button", { name: "Start this chat" }).click();

    const main = page.getByRole("main");
    await expect(main).toContainText("I will look first.");
    await expect(
      page.getByRole("heading", { name: "JamJar is writing" }),
    ).toBeAttached();
    await expect(main).toContainText("Working");
    await expectAccessible(page);
    writing.open();

    const steps = page
      .getByRole("list", { name: "Steps" })
      .getByRole("listitem");
    await expect(steps.nth(0)).toContainText("Working: List the photos");
    await expect(steps.nth(1)).toContainText("Next: cat missing");
    await expect(steps.nth(0)).toContainText("$ ls photos");
    await expect(steps.nth(0)).toContainText("a.jpg");
    await expectAccessible(page);
    running.open();

    await expect(main).toContainText("There is one photo.");
    await expect(main).toContainText(/Done at/);
    await expect(page.getByRole("button", { name: "Stop" })).toBeHidden();
    await expect(steps).toHaveCount(0);
    await expect(
      page.getByRole("button", { name: /sec · 2 steps · 1 failed/ }),
    ).toBeVisible();
    await expectAccessible(page);
    await openSteps(page);
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);

    await expect(steps.nth(0)).toContainText("Done: List the photos");

    await page.reload();
    await openSteps(page);
    await expect(steps.nth(1)).toContainText("Failed: cat missing");
  },
);

signedInTest(
  "a job can be stopped, and a reply queues it again",
  async ({ page, standIn }) => {
    const never = gate();
    standIn.replies.push({ pieces: ["Thinking"], beforeEnd: never.closed });
    await page.goto("/");
    await page.getByLabel("Say what you want done").fill("Count to a million");
    await page.getByRole("button", { name: "Start this chat" }).click();
    await expect(page.getByRole("main")).toContainText("Thinking");

    await page.getByRole("button", { name: "Stop" }).click();

    await expect(page.getByRole("main")).toContainText(/Stopped at/);
    standIn.replies.push({ pieces: ["One is enough."] });
    const box = page.getByLabel("Add to this chat");
    await expect(box).toHaveAccessibleDescription("");
    await box.fill("Just one, then");
    await box.press("Enter");

    await expect(page.getByRole("main")).toContainText("One is enough.");
    await expect(page.getByRole("main")).toContainText("Just one, then");
    await expect(page.getByRole("main")).toContainText(/Done at/);
    await expect(box).toHaveValue("");
    await expect(box).toBeFocused();
    never.open();
  },
);

signedInTest("a job that fails says why", async ({ page }) => {
  await page.goto("/");
  await page.getByLabel("Say what you want done").fill("Do anything");
  await page.getByRole("button", { name: "Start this chat" }).click();

  await expect(page.getByRole("alert")).toContainText("This chat failed.");
  await expect(page.getByRole("alert")).toContainText(
    "The test gave no answer for this.",
  );
  await expectAccessible(page);
});

signedInTest(
  "the jobs are listed newest first, and each opens",
  async ({ page, standIn }) => {
    standIn.replies.push({ pieces: ["One."] }, { pieces: ["Two."] });
    const first = await startChat(page, "First job");
    await startChat(page, "Second job");
    await page.goto("/chats");
    const list = page.getByRole("main").getByRole("listitem");
    await expect(list).toHaveText([/Second job.*Done/, /First job.*Done/]);
    await expectAccessible(page);

    await list.nth(1).getByRole("link").click();

    await expect(page).toHaveURL(first);
    await expect(
      page.getByRole("heading", { name: "First job" }),
    ).toBeFocused();
    await page.goBack();
    await expect(
      page.getByRole("heading", { name: "Chats", level: 1 }),
    ).toBeFocused();
  },
);

signedInTest("a job that does not exist says so", async ({ page }) => {
  await startChat(page, "Say hello");
  await page.goto("/chats/1");

  await expect(
    page.getByRole("heading", { name: "There is no such chat" }),
  ).toBeVisible();
  await expect(page.getByRole("main")).toContainText(
    "There is no chat at this address.",
  );
  await expectAccessible(page);
});

signedInTest(
  "a dropped connection is said, and the page catches up when it returns",
  async ({ page, standIn }) => {
    const answer = gate();
    standIn.replies.push({ pieces: ["Here it is."], before: answer.closed });
    const chat = await startChat(page, "Wait for me");
    let drop: (() => void) | undefined;
    let refuse = false;
    await page.routeWebSocket("/api/live", (socket) => {
      if (refuse) {
        void socket.close();
        return;
      }
      socket.connectToServer();
      drop = () => void socket.close();
    });
    await page.goto(chat);
    await expect(
      page.getByRole("heading", { name: "Wait for me" }),
    ).toBeVisible();

    refuse = true;
    drop?.();
    await expect(page.getByText("The live connection dropped.")).toBeVisible();
    await expectAccessible(page);
    answer.open();
    refuse = false;

    await expect(page.getByRole("main")).toContainText("Here it is.");
    await expect(page.getByText("The live connection dropped.")).toBeHidden();
  },
);

signedInTest(
  "a long conversation opens at its end and keeps the heading and message box in reach",
  async ({ page, standIn }) => {
    standIn.replies.push({
      pieces: [`${"A line of a long reply.\n".repeat(200)}The very end.`],
    });
    const chat = await startChat(page, "W".repeat(80));
    await page.goto(chat);

    await expect(
      page.getByRole("article").getByText("The very end."),
    ).toBeInViewport();
    await expect(page.getByLabel("Add to this chat")).toBeInViewport();
    await expect(page.getByRole("heading", { level: 1 })).toBeInViewport();
    await page.setViewportSize({ width: 320, height: 568 });
    await expectNoSidewaysScroll(page);
    await expect(page.getByLabel("Add to this chat")).toBeInViewport();
  },
);

signedInTest(
  "a conversation with many steps scrolls by itself and the page stays put",
  async ({ page, standIn }) => {
    const steps = Array.from({ length: 20 }, (_, index) => ({
      command: `echo ${index}`,
      description: `Step number ${index}`,
    }));
    standIn.commands.push(...steps.map(() => ({ pieces: ["fine\n"] })));
    standIn.replies.push(
      { pieces: ["I will try every tool."], steps },
      { pieces: ["Every step worked."] },
    );
    await page.goto("/");
    await page.getByLabel("Say what you want done").fill("Try every tool");
    await page.getByRole("button", { name: "Start this chat" }).click();
    await expect(page.getByText("Every step worked.").first()).toBeVisible();

    await expectPageStaysPut(page);
    await expect(
      page.getByRole("heading", { name: "Try every tool", level: 1 }),
    ).toBeInViewport();
    await expect(page.getByRole("button", { name: "Send" })).toBeInViewport();
  },
);
