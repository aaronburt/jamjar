import {
  expect,
  expectAccessible,
  expectNoSidewaysScroll,
  expectReadyToType,
  openModel,
  signedInTest,
} from "./core";

signedInTest(
  "a key is saved, never shown again, and removed after a question",
  async ({ page, complaints }) => {
    await page.goto("/settings/models");
    const saved = page.getByRole("list", { name: "Providers" });
    await expect(saved.getByRole("listitem")).toHaveCount(1);
    await expect(saved).toContainText("http://127.0.0.1");

    await page.getByRole("button", { name: "Add a provider" }).click();
    await expectAccessible(page);
    await page.getByRole("button", { name: /Provider$/ }).click();
    await page.getByRole("option", { name: "OpenCode Go" }).click();
    const key = page.getByLabel("OpenCode Go key", { exact: true });
    await expect(key).toHaveAttribute("type", "password");
    await page.getByRole("button", { name: "Save" }).click();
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

    await page
      .getByRole("button", { name: "Change the OpenCode Go key" })
      .click();
    await expect(key).toBeFocused();
    await expect(key).toHaveValue("");
    await page.getByRole("button", { name: "Cancel" }).click();
    await expect(key).toBeHidden();
    await expect(saved).toBeFocused();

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
    expect(complaints.filter((each) => !/status of 400/.test(each))).toEqual(
      [],
    );
  },
);

signedInTest(
  "removing the provider of a chosen model says the model can't be used",
  async ({ page }) => {
    await page.goto("/settings/models");
    await page.getByRole("button", { name: "Remove vLLM" }).click();
    await page
      .getByRole("alertdialog")
      .getByRole("button", { name: "Remove vLLM" })
      .click();

    const uses = page.getByRole("list", { name: "Which model does what" });
    await expect(uses.getByRole("listitem")).toHaveText([
      /New chats.*Its provider is not turned on/,
      /Safety check.*Its provider is not turned on/,
      /Chat titles.*Choose a model/,
      /Home page heading.*Choose a model/,
    ]);
    await expectAccessible(page);
  },
);

signedInTest.describe("with no model for the safety check", () => {
  signedInTest.use({ checked: false });

  signedInTest(
    "choosing one lets chats use the web at once",
    async ({ page }) => {
      await page.goto("/settings/chats");
      await expect(page.getByRole("main")).toContainText(
        "The safety check has no model",
      );
      await expectAccessible(page);
      await page.getByRole("link", { name: "Choose one in Models" }).click();
      const model = (await openModel(page, "Safety check")).getByRole(
        "combobox",
      );
      await expectReadyToType(model);
      await model.fill("other");
      await model.press("Enter");
      await expect(page.getByText("Saved.")).toBeAttached();

      await page.goto("/settings/chats");
      await expect(
        page.getByRole("switch", { name: "Web access" }),
      ).toBeChecked();
      await expect(page.getByRole("main")).not.toContainText(
        "The safety check has no model",
      );
    },
  );
});
