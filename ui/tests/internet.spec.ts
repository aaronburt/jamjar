import type { Page } from "@playwright/test";
import {
  chatAddress,
  expect,
  expectAccessible,
  expectNoSidewaysScroll,
  signedInTest,
  startChat,
} from "./core";

const openPermissions = (page: Page, isMobile: boolean) =>
  (isMobile
    ? page.getByRole("button", { name: "More for this chat" })
    : page.getByRole("button", { name: /^What this chat can do/ })
  ).click();

const level = (page: Page, name: string) =>
  page
    .getByRole("group", { name: "Internet for commands", exact: true })
    .getByRole("radio", { name });

signedInTest(
  "a new chat starts on Limited and can start on another level",
  async ({ page, standIn, complaints }) => {
    standIn.replies.push({ pieces: ["Nothing went online."] });
    await page.goto("/");
    await page
      .getByRole("button", { name: /^What this chat can do/ })
      .filter({ visible: true })
      .click();
    await expect(level(page, "Limited")).toBeChecked();
    await expect(
      page.getByText(/^Commands can only reach pip and npm\./),
    ).toBeVisible();
    await expectAccessible(page, { searching: true });
    await expectNoSidewaysScroll(page);
    await level(page, "Offline").press("Space");
    await expect(page.getByText("Commands can’t go online.")).toBeVisible();
    await page.keyboard.press("Escape");

    await page
      .getByRole("textbox", { name: "Say what you want done" })
      .fill("Stay in");
    await page.getByRole("button", { name: "Start this chat" }).click();
    await expect(page).toHaveURL(chatAddress);
    await expect(page.getByRole("main")).toContainText("Nothing went online.");
    expect(JSON.stringify(standIn.asked)).toContain("with no internet.");
    expect(JSON.stringify(standIn.asked)).not.toContain('"open_site"');
    expect(complaints).toEqual([]);
  },
);

signedInTest(
  "a chat shows the sites it opened until its level changes",
  async ({ page, standIn, isMobile }) => {
    standIn.verdicts.push('{"verdict":"allow"}');
    standIn.replies.push(
      {
        pieces: [],
        webCalls: [
          {
            tool: "open_site",
            arguments: { site: "github.com", reason: "Get the source code" },
          },
        ],
      },
      { pieces: ["It is open."] },
    );
    await page.goto(await startChat(page, "Get the source code from GitHub"));
    await expect(page.getByRole("main")).toContainText("It is open.");

    await openPermissions(page, isMobile);
    await expect(page.getByText("Opened: github.com")).toBeVisible();
    const web = page.getByRole("switch", { name: "Web" });
    await web.press("Space");
    await expect(
      page.getByText("Commands can only reach pip and npm while Web is off."),
    ).toBeVisible();
    await expect(page.getByText("Opened: github.com")).toBeHidden();
    await web.press("Space");
    await expect(page.getByText("Opened: github.com")).toBeVisible();
    await expectAccessible(page, { searching: true });
    await expectNoSidewaysScroll(page);
    await level(page, "Full").press("Space");
    await expect(level(page, "Full")).toBeChecked();
    await expect(page.getByText("Opened: github.com")).toBeHidden();
    await expect(
      page.getByText(
        "Commands can reach any public site. Each one is checked first.",
      ),
    ).toBeVisible();
  },
);

signedInTest("the starting level is chosen in Settings", async ({ page }) => {
  await page.goto("/settings/chats");
  const start = page.getByRole("group", {
    name: "Internet for commands in new chats",
  });
  await expect(start.getByRole("radio", { name: "Limited" })).toBeChecked();
  await start.getByRole("radio", { name: "Offline" }).press("Space");
  await expect(page.getByText("Saved.")).toBeAttached();
  await page.reload();
  await expect(start.getByRole("radio", { name: "Offline" })).toBeChecked();
  await expectAccessible(page);
  await expectNoSidewaysScroll(page);
});
