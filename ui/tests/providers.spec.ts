import {
  expect,
  expectAccessible,
  expectNoSidewaysScroll,
  expectReadyToType,
  signedInTest,
} from "./core";

signedInTest(
  "a key is saved, never shown again, and removed after a question",
  async ({ page, complaints }) => {
    await page.goto("/settings");
    const saved = page.getByRole("region", { name: "Providers turned on" });
    await expect(saved.getByRole("listitem")).toHaveCount(1);
    await expect(saved).toContainText("http://127.0.0.1");

    await page.getByRole("button", { name: /Provider to turn on/ }).click();
    await page.getByRole("option", { name: "OpenCode Go" }).click();
    const key = page.getByLabel("OpenCode Go key");
    await expect(key).toHaveAttribute("type", "password");
    await page.getByRole("button", { name: "Save this key" }).click();
    await expect(key).toHaveAccessibleDescription(/Paste the key first/);
    await expect(key).toBeFocused();
    await key.fill("two words");
    await key.press("Enter");
    await expect(key).toHaveAccessibleDescription(/A key has no spaces/);
    await expectAccessible(page);
    await key.fill("sk-secret");
    await key.press("Enter");

    await expect(saved.getByRole("listitem")).toHaveText([
      /OpenCode Go.*Key saved/,
      /vLLM/,
    ]);
    await expect(key).toBeHidden();
    await page.reload();
    await expect(saved.getByRole("listitem")).toHaveCount(2);
    expect(await page.content()).not.toContain("sk-secret");
    expect(
      await (await page.request.get("/api/providers")).text(),
    ).not.toContain("sk-secret");

    await page.getByRole("button", { name: "Remove OpenCode Go" }).click();
    const question = page.getByRole("alertdialog", {
      name: "Remove OpenCode Go?",
    });
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);
    await page.keyboard.press("Escape");
    await expect(question).toBeHidden();
    await expect(saved.getByRole("listitem")).toHaveCount(2);
    await page.getByRole("button", { name: "Remove OpenCode Go" }).click();
    await question.getByRole("button", { name: "Remove OpenCode Go" }).click();

    await expect(question).toBeHidden();
    await expect(saved.getByRole("listitem")).toHaveCount(1);
    await expect(saved).toBeFocused();
    expect(complaints).toEqual([
      "Failed to load resource: the server responded with a status of 400 (Bad Request)",
    ]);
  },
);

signedInTest(
  "removing the provider of a chosen model says the model can't be used",
  async ({ page }) => {
    await page.goto("/settings");
    await page.getByRole("button", { name: "Remove vLLM" }).click();
    await page
      .getByRole("alertdialog")
      .getByRole("button", { name: "Remove vLLM" })
      .click();

    await expect(
      page.getByRole("group", { name: "Default model" }),
    ).toContainText("vllm/test-model can’t be used");
    await expect(
      page.getByRole("group", { name: "Model for the safety check" }),
    ).toContainText("vllm/checker can’t be used");
    await expectAccessible(page);
  },
);

signedInTest.describe("with no model for the safety check", () => {
  signedInTest.use({ checked: false });

  signedInTest(
    "choosing one lets chats use the web at once",
    async ({ page }) => {
      await page.goto("/settings");
      const web = page.getByRole("switch", { name: /Web search/ });
      await expect(web).not.toBeChecked();
      const model = page
        .getByRole("group", { name: "Model for the safety check" })
        .getByRole("combobox");
      await expectReadyToType(model);
      await model.fill("other");
      await model.press("Enter");

      await expect(web).toBeChecked();
    },
  );
});
