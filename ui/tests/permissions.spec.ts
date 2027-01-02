import type { Page } from "@playwright/test";
import {
  chatAddress,
  expect,
  expectAccessible,
  expectNoSidewaysScroll,
  pickInternet,
  signedInTest,
  startChat,
} from "./core";

const can = (page: Page, what: string) =>
  page
    .getByRole("button", { name: `What this chat can do: ${what}` })
    .filter({ visible: true });

const flip = (page: Page, name: string) =>
  page.getByRole("switch", { name }).press("Space");

const remove = (file: string) => ({
  pieces: [],
  steps: [{ command: `rm ${file}`, description: "Tidy up" }],
});

signedInTest(
  "a chat started without commands is not given them and takes no files",
  async ({ page, standIn, complaints }) => {
    standIn.replies.push({ pieces: ["Three surprises."] });
    await page.goto("/");
    await can(page, "everything").click();
    await flip(page, "Commands");
    await expect(
      page.getByText("Any topic while Commands is off."),
    ).toBeVisible();
    await expectAccessible(page, { searching: true });
    await expectNoSidewaysScroll(page);
    await page.keyboard.press("Escape");
    await expect(page.getByRole("button", { name: "Add files" })).toBeHidden();

    await page
      .getByRole("textbox", { name: "Say what you want done" })
      .fill("Wander about");
    await page.getByRole("button", { name: "Start this chat" }).click();
    await expect(page).toHaveURL(chatAddress);
    await expect(page.getByRole("main")).toContainText("Three surprises.");
    await expect(can(page, "web. Safety check, on")).toBeVisible();
    await expect(page.getByRole("button", { name: "Add files" })).toBeHidden();
    await expectAccessible(page);
    expect(JSON.stringify(standIn.asked)).not.toContain('"run_command"');
    expect(JSON.stringify(standIn.asked)).toContain(
      "Commands are switched off for this chat",
    );
    expect(complaints).toEqual([]);
  },
);

signedInTest(
  "the switches of a chat change what its next step is given",
  async ({ page, standIn, isMobile }) => {
    standIn.replies.push({ pieces: ["First."] }, { pieces: ["Second."] });
    await page.goto(await startChat(page, "Say something"));
    await expect(page.getByRole("main")).toContainText("First.");

    await (
      isMobile
        ? page.getByRole("button", { name: "More for this chat" })
        : can(page, "everything")
    ).click();
    await flip(page, "Web");
    await expect(page.getByRole("switch", { name: "Web" })).not.toBeChecked();
    await expect(
      page.getByRole("switch", { name: "Safety check" }),
    ).toBeHidden();
    await pickInternet(page, "Full");
    await expect(
      page.getByRole("switch", { name: "Safety check" }),
    ).toBeVisible();
    await expect(
      page.locator(
        'button[title^="What this chat can do: commands, with full internet."]',
      ),
    ).toBeVisible();
    await pickInternet(page, "Offline");
    await expect(
      page.getByRole("switch", { name: "Safety check" }),
    ).toBeHidden();
    await expectNoSidewaysScroll(page);
    await page.keyboard.press("Escape");
    await expect(can(page, "commands. Safety")).toBeVisible();

    await page.getByRole("textbox", { name: /this chat/ }).fill("Again");
    await page.getByRole("button", { name: "Send" }).click();
    await expect(page.getByRole("main")).toContainText("Second.");
    expect(JSON.stringify(standIn.asked[0])).toContain('"web_search"');
    expect(JSON.stringify(standIn.asked[1])).not.toContain('"web_search"');

    await can(page, "commands").click();
    await flip(page, "Commands");
    await page.keyboard.press("Escape");
    await expect(can(page, "only answer")).toBeVisible();
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);
  },
);

signedInTest(
  "a command the safety check refuses twice waits for the owner",
  async ({ page, standIn }) => {
    await page.request.put("/api/settings", { data: { check_commands: true } });
    const refuse = '{"verdict":"refuse","guidance":"Keep the originals."}';
    standIn.replies.push(remove("one"), remove("two"));
    standIn.verdicts.push(refuse, refuse);
    await page.goto(await startChat(page, "Rename my photos"));

    const request = page.getByRole("region", { name: "Allow this command?" });
    await expect(request).toContainText("rm two");
    await expect(request).toContainText("“Tidy up”");
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);

    standIn.commands.push({ pieces: ["gone"] });
    standIn.replies.push({ pieces: ["All tidy."] });
    await request.getByRole("button", { name: "Allow this command" }).click();
    await expect(page.getByRole("main")).toContainText("All tidy.");
  },
);
