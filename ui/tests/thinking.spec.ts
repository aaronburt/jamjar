import type { Locator, Page } from "@playwright/test";
import {
  expect,
  expectAccessible,
  expectNoSidewaysScroll,
  expectReadyToType,
  openModel,
  signedInTest,
  startChat,
  test,
} from "./core";
import { gate, type StandIn } from "./stand-in";

const thinker = "deepseek-r1:7b";

signedInTest.use({ twoProviders: true });

signedInTest.beforeEach(({ standIn }) => {
  standIn.models.names = ["plain", thinker];
});

const saved = async (page: Page) => {
  const answer = await page.request.get("/api/settings");
  return ((await answer.json()) as { settings: Record<string, string> })
    .settings;
};

const levelBox = (panel: Locator) =>
  panel.getByRole("button", { name: /Thinking/ });

const chatModel = (page: Page, model: string) =>
  page
    .getByRole("button", { name: `Model for this chat: ${model}`, exact: true })
    .filter({ visible: true });

const levelsSent = (standIn: StandIn) =>
  standIn.asked.map(
    (asked) => (asked as { reasoning_effort?: string }).reasoning_effort,
  );

async function useThinker(page: Page) {
  await page.request.put("/api/settings", {
    data: { default_model: `ollama/${thinker}` },
  });
}

async function pickLevel(page: Page, panel: Locator, level: string) {
  await levelBox(panel).press("Enter");
  await page.getByRole("option", { name: level, exact: true }).click();
}

signedInTest(
  "picking a model that thinks keeps the panel open for its level",
  async ({ page, complaints }) => {
    await page.goto("/settings/models");
    const panel = await openModel(page, "New chats");
    await panel.getByRole("button", { name: /Provider/ }).click();
    await page.getByRole("option", { name: "Ollama" }).click();
    const model = panel.getByRole("combobox");
    await expectReadyToType(model);
    await expect(levelBox(panel)).toBeHidden();
    await model.fill("deepseek");
    await model.press("Enter");

    await expect(levelBox(panel)).toContainText("Model's default");
    expect(await saved(page)).toMatchObject({
      default_model: `ollama/${thinker}`,
      default_model_thinking: "",
    });
    expect((await levelBox(panel).boundingBox())?.height).toBeGreaterThan(43);
    const below = (await levelBox(panel).boundingBox())?.y ?? 0;
    expect(below).toBeGreaterThan((await model.boundingBox())?.y ?? Infinity);
    await levelBox(panel).press("Enter");
    await expect(page.getByRole("option")).toHaveText([
      "Model's default",
      "Low",
      "Medium",
      "High",
    ]);
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);
    await page.getByRole("option", { name: "High" }).click();

    await expect(panel).toBeHidden();
    await expect(
      page.getByRole("button", {
        name: `New chats: ollama/${thinker}. Thinking: high`,
      }),
    ).toBeVisible();
    expect((await saved(page)).default_model_thinking).toBe("high");

    await openModel(page, "New chats");
    await expect(levelBox(panel)).toContainText("High");
    await expectReadyToType(model);
    await model.fill("plain");
    await model.press("Enter");
    await expect(panel).toBeHidden();
    expect(await saved(page)).toMatchObject({
      default_model: "ollama/plain",
      default_model_thinking: "",
    });
    expect(complaints).toEqual([]);
  },
);

signedInTest(
  "a level can only be picked once its model is saved",
  async ({ page }) => {
    const { closed, open } = gate();
    await page.request.put("/api/settings", {
      data: { default_model: "ollama/plain" },
    });
    await page.route("**/api/settings", async (route) => {
      if (route.request().method() === "PUT") {
        await closed;
      }
      await route.continue();
    });
    await page.goto("/settings/models");
    const panel = await openModel(page, "New chats");
    const model = panel.getByRole("combobox");
    await expectReadyToType(model);
    const asked = page.waitForRequest(
      (request) =>
        request.method() === "PUT" && request.url().endsWith("/api/settings"),
    );
    await model.fill("deepseek");
    await model.press("Enter");
    await asked;
    await expect(model).toHaveValue(thinker);
    await page.evaluate(
      () => new Promise((resolve) => requestAnimationFrame(resolve)),
    );
    await expect(levelBox(panel)).toBeHidden({ timeout: 1 });

    open();

    await expect(levelBox(panel)).toBeVisible();
    expect((await saved(page)).default_model).toBe(`ollama/${thinker}`);
  },
);

signedInTest(
  "a chat's thinking level changes for its next step only in that chat",
  async ({ page, standIn, complaints }) => {
    standIn.replies.push({ pieces: ["First."] }, { pieces: ["Second."] });
    await useThinker(page);
    await page.goto(await startChat(page, "Say something"));
    await expect(page.getByRole("main")).toContainText("First.");

    await chatModel(page, `ollama/${thinker}`).click();
    const panel = page.getByRole("dialog", { name: "Model for this chat" });
    await expectAccessible(page);
    await pickLevel(page, panel, "Low");
    await expect(panel).toBeHidden();
    await expect(
      chatModel(page, `ollama/${thinker}. Thinking: low`),
    ).toBeVisible();
    await page.getByRole("textbox", { name: /this chat/ }).fill("Again");
    await page.getByRole("button", { name: "Send" }).click();

    await expect(page.getByRole("main")).toContainText("Second.");
    expect(levelsSent(standIn)).toEqual([undefined, "low"]);
    expect((await saved(page)).default_model_thinking).toBe("");
    expect(complaints).toEqual([]);
  },
);

signedInTest(
  "a new chat starts with the level picked for it",
  async ({ page, standIn }) => {
    standIn.replies.push({ pieces: ["Hello."] });
    await useThinker(page);
    await page.request.put("/api/settings", {
      data: { default_model_thinking: "high" },
    });
    await page.goto("/");
    await chatModel(page, `ollama/${thinker}. Thinking: high`).click();
    const panel = page.getByRole("dialog", { name: "Model for this chat" });
    await pickLevel(page, panel, "Medium");
    await page
      .getByRole("textbox", { name: "Say what you want done" })
      .fill("Say hello");
    await page.getByRole("button", { name: "Start this chat" }).click();

    await expect(page.getByRole("main")).toContainText("Hello.");
    await expect(
      chatModel(page, `ollama/${thinker}. Thinking: medium`),
    ).toBeVisible();
    expect(levelsSent(standIn)).toEqual(["medium"]);
  },
);

signedInTest(
  "a level that can't be read says so and leaves the model usable",
  async ({ page }) => {
    await useThinker(page);
    await page.route("**/api/thinking?*", (route) => route.abort());
    await page.goto("/settings/models");
    const panel = await openModel(page, "New chats");

    await expect(
      panel.getByText("JamJar could not read how this model thinks."),
    ).toBeVisible();
    await expect(levelBox(panel)).toBeHidden();
  },
);

test("the first start saves the level together with the model", async ({
  page,
  standIn,
}) => {
  standIn.models.names = ["plain", thinker];
  await page.request.put("/api/password", {
    data: { new_password: "a few words in a row" },
  });
  await page.request.put("/api/providers/ollama", {
    data: { value: standIn.address },
  });
  await page.goto("/");
  const form = page.getByRole("main");
  const model = form.getByRole("combobox");
  await expectReadyToType(model);
  await model.fill("deepseek");
  await model.press("Enter");
  await pickLevel(page, form, "High");
  expect((await saved(page)).default_model).toBe("");
  await page.getByRole("button", { name: "Save this model" }).click();

  await expect(page.getByText("What should JamJar call you?")).toBeVisible();
  expect(await saved(page)).toMatchObject({
    default_model: `ollama/${thinker}`,
    default_model_thinking: "high",
  });
});
