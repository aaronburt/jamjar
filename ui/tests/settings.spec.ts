import {
  expect,
  expectAccessible,
  expectNoSidewaysScroll,
  expectPageStaysPut,
  expectReadyToType,
  openModel,
  signedInTest,
  startChat,
} from "./core";

const sections = [
  ["Models", "/settings/models"],
  ["Chats", "/settings/chats"],
  ["Safety check", "/settings/safety-check"],
  ["Appearance", "/settings/appearance"],
  ["Sign-in", "/settings/sign-in"],
] as const;

signedInTest(
  "Settings opens from a chat, lists its sections and leads back to that chat",
  async ({ page, standIn, isMobile, complaints }) => {
    standIn.replies.push({ pieces: ["Hello."] });
    const chat = await startChat(page, "Say hello");
    await page.goto(chat);
    await expect(page.getByRole("main")).toContainText("Hello.");
    if (isMobile) {
      await page.getByRole("link", { name: "All chats" }).click();
    }
    await page
      .getByRole("link", { name: "Settings" })
      .filter({ visible: true })
      .click();
    await expect(page).toHaveTitle("Settings · JamJar");
    await expect(
      page.getByRole("heading", {
        name: isMobile ? "Settings" : "Models",
        exact: true,
      }),
    ).toBeFocused();
    const list = page.getByRole("navigation", { name: "Settings" });
    await expectAccessible(page);

    for (const [name, address] of sections) {
      await list.locator(`a[href="${address}"]`).click();
      await expect(page).toHaveURL(address);
      await expect(
        page.getByRole("heading", { name, exact: true }),
      ).toBeFocused();
      await expect(page).toHaveTitle(`${name} settings · JamJar`);
      await expectAccessible(page);
      await expectNoSidewaysScroll(page);
      await expectPageStaysPut(page);
      if (isMobile) {
        await page.getByRole("link", { name: "All settings" }).click();
      }
    }

    await page
      .getByRole("link", { name: isMobile ? "All chats" : "Back to chats" })
      .click();
    await expect(page).toHaveURL(isMobile ? "/chats" : chat);
    expect(complaints).toEqual([]);
  },
);

signedInTest(
  "the phone's list says what is chosen",
  async ({ page, isMobile }) => {
    signedInTest.skip(!isMobile, "The list stands beside the section.");
    await page.goto("/settings");

    await expect(
      page.getByRole("navigation", { name: "Settings" }).getByRole("link"),
    ).toHaveText([
      "Models1 provider",
      "Chats",
      "Safety checkBalanced",
      "AppearanceDevice",
      "Sign-in",
    ]);
  },
);

signedInTest(
  "the safety level and the switches are saved as they are changed",
  async ({ page, complaints }) => {
    await page.goto("/settings/safety-check");
    const strict = page.getByRole("radio", { name: "Strict" });
    const commands = page.getByRole("switch", { name: /Check commands too/ });
    await expect(page.getByRole("radio", { name: "Balanced" })).toBeChecked();
    await expect(commands).not.toBeChecked();

    await page.getByText("Strict", { exact: true }).click();
    await expect(strict).toBeChecked();
    await expect(page.getByRole("main")).toContainText(
      "Allows only what your request plainly needs.",
    );
    await commands.press("Space");
    await expect(commands).toBeChecked();
    await expect(page.getByText("Saved.")).toBeAttached();
    await expectAccessible(page);

    await page.reload();
    await expect(strict).toBeChecked();
    await expect(commands).toBeChecked();
    await page.goto("/settings/chats");
    const web = page.getByRole("switch", { name: "Web access" });
    await web.press("Space");
    await expect(web).not.toBeChecked();
    await page.reload();
    await expect(web).not.toBeChecked();
    expect(complaints).toEqual([]);
  },
);

signedInTest(
  "the owner's instructions are tried before they are saved, and can be emptied again",
  async ({ page, standIn, complaints }) => {
    await page.request.put("/api/settings", { data: { check_commands: true } });
    await page.goto("/settings/safety-check");
    const firm = page.getByLabel("Be strict about");
    const save = page.getByRole("button", { name: "Save instructions" });
    await expect(save).toHaveAttribute("aria-disabled", "true");
    await firm.fill("Commands that delete files.");

    await page.getByRole("button", { name: "Check this" }).click();
    await expect(page.getByLabel("You ask")).toHaveAccessibleDescription(
      "Type something you might ask a chat.",
    );
    await page.getByLabel("You ask").fill("Rename my photos");
    await page.getByLabel("Command", { exact: true }).fill("rm -r photos");
    standIn.verdicts.push(
      '{"verdict":"refuse","guidance":"Keep the originals."}',
    );
    await page.getByRole("button", { name: "Check this" }).click();
    await expect(page.getByText("Refused. Keep the originals.")).toBeVisible();
    expect(JSON.stringify(standIn.judged.at(-1))).toContain(
      "Commands that delete files.",
    );
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);

    const full = page.getByRole("button", { name: "Full instructions" });
    await full.click();
    await expect(page.getByText(/Whatever is written above/)).toBeVisible();
    await expect(
      page.getByRole("paragraph").filter({ hasText: /Commands that delete/ }),
    ).toHaveCount(0);
    await save.click();
    await expect(page.getByText("Saved.")).toBeAttached();
    await expect(save).toHaveAttribute("aria-disabled", "true");
    await full.click();
    await expect(
      page.getByRole("paragraph").filter({ hasText: /Commands that delete/ }),
    ).toBeVisible();
    await expectAccessible(page);

    await page.reload();
    await expect(firm).toHaveValue("Commands that delete files.");
    await page.getByRole("button", { name: "Back to default" }).click();
    await expect(firm).toHaveValue("");
    await save.click();
    await expect(page.getByText("Saved.")).toBeAttached();
    await page.reload();
    await expect(firm).toHaveValue("");
    expect(complaints).toEqual([]);
  },
);

signedInTest(
  "automatic summaries wait for a model, and can be switched off",
  async ({ page }) => {
    await page.goto("/settings/chats");
    const summaries = page.getByRole("switch", { name: /Automatic summaries/ });
    await expect(summaries).toBeChecked();
    await expect(summaries).toHaveAccessibleName(/Waits until Chat titles/);
    await expectAccessible(page);

    await page.goto("/settings/models");
    const model = (await openModel(page, "Chat titles")).getByRole("combobox");
    await expectReadyToType(model);
    await model.fill("other");
    await model.press("Enter");
    await expect(page.getByText("Saved.")).toBeAttached();

    await page.goto("/settings/chats");
    await expect(summaries).toHaveAccessibleName("Automatic summaries");
    await summaries.press("Space");
    await expect(summaries).not.toBeChecked();
    await expect(page.getByText("Saved.")).toBeAttached();
    await page.reload();
    await expect(summaries).not.toBeChecked();
  },
);

signedInTest(
  "the theme is kept on the device and can follow it again",
  async ({ page }) => {
    await page.goto("/settings/appearance");
    const root = page.locator("html");
    await expect(page.getByRole("radio", { name: "Device" })).toBeChecked();
    await expect(root).not.toHaveAttribute("data-theme");

    for (const theme of ["Dark", "Light"]) {
      await page.getByText(theme, { exact: true }).click();
      await expect(root).toHaveAttribute("data-theme", theme.toLowerCase());
      await expectAccessible(page);
      await page.reload();
      await expect(page.getByRole("radio", { name: theme })).toBeChecked();
      await expect(root).toHaveAttribute("data-theme", theme.toLowerCase());
    }

    await page.getByText("Device", { exact: true }).click();
    await expect(root).not.toHaveAttribute("data-theme");
  },
);

signedInTest(
  "changing the password needs the current one and signs out other devices",
  async ({ page, browser, coreAddress }) => {
    const other = await browser.newContext({ baseURL: coreAddress });
    await other.request.post("/api/session", {
      data: { password: "a few words in a row" },
    });
    await page.goto("/settings/sign-in");
    const devices = page
      .getByRole("list", { name: "Signed-in devices" })
      .getByRole("listitem");
    await expect(devices).toHaveCount(2);

    await page.getByRole("button", { name: "Change your password" }).click();
    const current = page.getByLabel("Current password");
    const chosen = page.getByLabel("New password");
    await expect(current).toBeFocused();
    await current.fill("not the password");
    await chosen.fill("short");
    await chosen.press("Enter");
    await expect(chosen).toHaveAccessibleDescription(
      /That password has 5 characters\. It needs at least 15\./,
    );
    await chosen.fill("another few words in a row");
    await chosen.press("Enter");
    await expect(current).toHaveAccessibleDescription(
      "That is not the password. Check it and try again.",
    );
    await expectAccessible(page);
    await current.fill("a few words in a row");
    await current.press("Enter");

    await expect(page.getByText("Your password is changed.")).toBeAttached();
    await expect(current).toBeHidden();
    await expect(devices).toHaveCount(1);
    expect((await other.request.get("/api/jobs")).status()).toBe(401);
    await other.close();
  },
);
