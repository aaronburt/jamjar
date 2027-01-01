import {
  expect,
  expectAccessible,
  expectNoSidewaysScroll,
  expectReadyToType,
  openModel,
  signedInTest,
} from "./core";

const savedModel = async (page: import("@playwright/test").Page) => {
  const answer = await page.request.get("/api/settings");
  return ((await answer.json()) as { settings: { default_model: string } })
    .settings.default_model;
};

signedInTest(
  "a model is found by typing and saved once picked",
  async ({ page, standIn, complaints }) => {
    standIn.models.names = Array.from(
      { length: 600 },
      (_, index) => `maker/model-${index}`,
    );
    await page.goto("/settings/models");
    const model = (await openModel(page, "New chats")).getByRole("combobox");
    await expectReadyToType(model);
    await expect(model).toHaveValue("test-model");
    expect((await model.boundingBox())?.height).toBeGreaterThanOrEqual(44);

    await model.fill("model-59");
    await expect(page.getByRole("option")).toHaveCount(12);
    expect(
      (await page.getByRole("option").first().boundingBox())?.height,
    ).toBeGreaterThanOrEqual(44);
    await expectAccessible(page, { searching: true });
    await expectNoSidewaysScroll(page);
    expect(await savedModel(page)).toBe("vllm/test-model");
    await page.getByRole("option", { name: "model-597" }).click();

    await expect(page.getByText("Saved.")).toBeAttached();
    await expect(model).toBeHidden();
    await expect(
      page.getByRole("button", { name: "New chats: vllm/maker/model-597" }),
    ).toContainText("maker/model-597");
    expect(await savedModel(page)).toBe("vllm/maker/model-597");
    await page.reload();
    await openModel(page, "New chats");
    await expect(model).toHaveValue("maker/model-597");
    expect(complaints).toEqual([]);
  },
);

signedInTest("leaving a half typed name changes nothing", async ({ page }) => {
  await page.goto("/settings/models");
  const model = (await openModel(page, "New chats")).getByRole("combobox");
  await expectReadyToType(model);

  await model.fill("oth");
  await model.press("Tab");

  await expect(model).toHaveValue("test-model");
  expect(await savedModel(page)).toBe("vllm/test-model");
});

signedInTest("Enter picks the only match left", async ({ page }) => {
  await page.goto("/settings/models");
  const model = (await openModel(page, "New chats")).getByRole("combobox");
  await expectReadyToType(model);

  await model.fill("oth");
  await model.press("Enter");

  await expect(page.getByText("Saved.")).toBeAttached();
  await expect(model).toBeHidden();
  expect(await savedModel(page)).toBe("vllm/other");
});

signedInTest("a name that is not listed can be typed", async ({ page }) => {
  await page.goto("/settings/models");
  const model = (await openModel(page, "New chats")).getByRole("combobox");
  await expectReadyToType(model);

  await model.fill("brand-new");
  await expect(
    page.getByRole("option", { name: "Use “brand-new”" }),
  ).toBeVisible();
  await model.press("Enter");

  await expect(page.getByText("Saved.")).toBeAttached();
  await expect(page.getByRole("listbox")).toHaveCount(0);
  await expect(model).toBeHidden();
  expect(await savedModel(page)).toBe("vllm/brand-new");
});

signedInTest(
  "a list that fails leaves the name to be typed",
  async ({ page, standIn }) => {
    standIn.models.names = undefined;
    await page.goto("/settings/models");
    const model = (await openModel(page, "New chats")).getByRole("textbox");
    await expect(model).toHaveAccessibleDescription(
      "vLLM did not give its list of models. Type the model's name.",
    );
    await expectAccessible(page);

    await model.fill("typed");
    await model.blur();

    await expect(page.getByText("Saved.")).toBeAttached();
    expect(await savedModel(page)).toBe("vllm/typed");
  },
);

signedInTest.describe("with two providers", () => {
  signedInTest.use({ twoProviders: true });

  signedInTest(
    "changing the provider saves nothing until a model is picked",
    async ({ page, complaints }) => {
      await page.goto("/settings/models");
      const picker = await openModel(page, "New chats");
      const provider = picker.getByRole("button", { name: /Provider/ });
      await expect(provider).toContainText("vLLM");
      await provider.press("Enter");
      await expect(page.getByRole("option")).toHaveText(["Ollama", "vLLM"]);
      await expectAccessible(page);
      await page.getByRole("option", { name: "Ollama" }).click();
      const model = picker.getByRole("combobox");
      await expectReadyToType(model);
      await expect(model).toHaveValue("");
      await expect(model).toHaveAccessibleDescription(
        /Until you choose one, new chats use vllm\/test-model/,
      );
      expect(await savedModel(page)).toBe("vllm/test-model");

      await model.press("ArrowDown");
      await model.press("Enter");

      await expect(page.getByText("Saved.")).toBeAttached();
      expect(await savedModel(page)).toBe("ollama/other");
      expect(complaints).toEqual([]);
    },
  );
});
