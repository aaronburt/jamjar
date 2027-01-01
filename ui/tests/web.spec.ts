import type { Page } from "@playwright/test";
import {
  expect,
  expectAccessible,
  expectNoSidewaysScroll,
  openSteps,
  signedInTest,
  startChat,
} from "./core";
import type { StandIn } from "./stand-in";

const allow = '{"verdict":"allow"}';
const refuse = '{"verdict":"refuse","guidance":"Search for the weather."}';

const search = (words: string) => ({
  pieces: [],
  webCalls: [
    { tool: "web_search", arguments: { words, reason: `Find ${words}` } },
  ],
});

async function askTwiceRefused(page: Page, standIn: StandIn) {
  standIn.replies.push(search("shoes"), search("hats"));
  standIn.verdicts.push(refuse, refuse);
  const chat = await startChat(page, "What is the weather?");
  await page.goto(chat);
  await expect(
    page.getByRole("heading", { name: "Let this chat search the web?" }),
  ).toBeVisible();
}

signedInTest(
  "a call refused twice asks the owner, who allows it",
  async ({ page, standIn }) => {
    await askTwiceRefused(page, standIn);
    const request = page.getByRole("region", {
      name: "Let this chat search the web?",
    });
    await expect(request).toContainText("refused this chat’s web calls twice");
    await expect(request).toContainText("Web search · “hats”");
    await expect(request).toContainText("“Find hats”");
    await expect(page.getByRole("main")).toContainText(
      "Refused by the safety check.",
    );
    await expect(
      page.getByText(
        "This chat is waiting for you. Let this chat search the web?",
      ),
    ).toBeAttached();
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);

    standIn.webAnswers.push("Ten hats");
    standIn.replies.push({ pieces: ["Hats it is."] });
    await request.getByRole("button", { name: "Allow this search" }).click();

    await expect(page.getByRole("article").last()).toContainText("Hats it is.");
    await expect(request).toBeHidden();
    await expect(
      page.getByRole("region", { name: "Conversation" }),
    ).toBeFocused();
    await openSteps(page);
    await expect(page.getByRole("main")).toContainText("You allowed this.");
    expect(standIn.webCalls).toEqual([
      expect.objectContaining({
        name: "web_search",
        arguments: { words: "hats" },
      }),
    ]);
  },
);

signedInTest(
  "a denied call is not sent and the job carries on",
  async ({ page, standIn }) => {
    await askTwiceRefused(page, standIn);
    standIn.replies.push({ pieces: ["Without hats, then."] });

    await page
      .getByRole("button", { name: "Deny and carry on" })
      .press("Enter");

    await expect(page.getByRole("article").last()).toContainText(
      "Without hats, then.",
    );
    await openSteps(page);
    await expect(page.getByRole("main")).toContainText("You denied this.");
    expect(standIn.webCalls).toEqual([]);
  },
);

signedInTest(
  "a request taller than the space opens at its question",
  async ({ page, standIn }) => {
    await page.setViewportSize({ width: 320, height: 568 });
    await askTwiceRefused(page, standIn);

    await expect(
      page.getByRole("heading", { name: "Let this chat search the web?" }),
    ).toBeInViewport();
    await expectNoSidewaysScroll(page);
  },
);

signedInTest(
  "an allowed call shows its verdict and what came back",
  async ({ page, standIn }) => {
    standIn.replies.push(search("rain"), { pieces: ["It will rain."] });
    standIn.verdicts.push(allow);
    standIn.webAnswers.push("Rain at noon");
    const chat = await startChat(page, "What is the weather?");
    await page.goto(chat);

    await expect(page.getByRole("article").last()).toContainText(
      "It will rain.",
    );
    await openSteps(page);
    const step = page
      .getByRole("list", { name: "Steps" })
      .getByRole("listitem");
    await expect(step).toContainText("Find rain");
    await expect(step).toContainText("Allowed by the safety check.");
    await step.getByRole("button", { name: /Find rain/ }).click();
    await expect(step).toContainText("web_search rain");
    await expect(step).toContainText("Rain at noon");
  },
);

signedInTest(
  "settings are saved as they are changed",
  async ({ page, complaints }) => {
    await page.goto("/chats");
    await page
      .getByRole("link", { name: "Settings" })
      .filter({ visible: true })
      .click();
    await expect(page.getByRole("heading", { name: "Settings" })).toBeFocused();
    await expect(page).toHaveTitle("Settings · JamJar");
    const web = page.getByRole("switch", { name: /Web search/ });
    await expect(page.getByRole("radio", { name: /Balanced/ })).toBeChecked();
    await expect(web).toBeChecked();
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);

    await page.getByText("Strict", { exact: true }).click();
    await expect(page.getByRole("radio", { name: /Strict/ })).toBeChecked();
    await web.press("Space");
    await expect(web).not.toBeChecked();
    await expect(page.getByText("Saved.")).toBeAttached();
    await expectAccessible(page);

    await page.reload();
    await expect(page.getByRole("radio", { name: /Strict/ })).toBeChecked();
    await expect(web).not.toBeChecked();
    expect(complaints).toEqual([]);
  },
);

signedInTest.describe("with no model for the safety check", () => {
  signedInTest.use({ checked: false });

  signedInTest("the page says what is missing", async ({ page }) => {
    await page.goto("/");
    await expect(page.getByRole("main")).toContainText(
      "JamJar cannot use the web, because the safety check has no model.",
    );

    await page.goto("/settings");

    const web = page.getByRole("switch", { name: /Web search/ });
    await expect(web).not.toBeChecked();
    await expect(web).toHaveAttribute("aria-disabled", "true");
    await expect(page.getByRole("main")).toContainText(
      "This is off because the safety check has no model. Choose one above.",
    );
    await expectAccessible(page);
  });
});
