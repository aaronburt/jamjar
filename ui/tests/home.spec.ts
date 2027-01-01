import {
  expect,
  expectAccessible,
  expectNoSidewaysScroll,
  signedInTest,
  startChat,
} from "./core";

function middleOf(shown: { x: number; width: number } | null) {
  return shown ? shown.x + shown.width / 2 : Number.NaN;
}

signedInTest(
  "the home page's question sits in the middle, with a message box of one line under it or at the foot of a phone",
  async ({ page, isMobile, complaints }) => {
    await page.goto("/");
    const main = page.getByRole("main");
    const box = page.getByLabel("Say what you want done");
    await expect(box).toBeVisible();

    const words = await page
      .getByRole("heading", { name: "What should Jammy do?" })
      .evaluate((heading) => {
        const range = document.createRange();
        range.selectNodeContents(heading);
        const { x, width } = range.getBoundingClientRect();
        return { x, width };
      });
    const middle = middleOf(await main.boundingBox());
    expect(Math.abs(middleOf(words) - middle)).toBeLessThan(2);
    const form = page.locator("form");
    expect(Math.abs(middleOf(await form.boundingBox()) - middle)).toBeLessThan(
      2,
    );
    const before = await box.boundingBox();
    expect(before?.height).toBeLessThan(50);
    const gapBelow = async () => {
      const shown = await form.boundingBox();
      const height = page.viewportSize()?.height ?? Number.NaN;
      return shown ? height - shown.y - shown.height : Number.NaN;
    };
    if (isMobile) {
      expect(await gapBelow()).toBeLessThan(20);
    } else {
      expect(await gapBelow()).toBeGreaterThan(200);
    }

    await box.fill("One\nTwo\nThree");
    expect((await box.boundingBox())?.height).toBeGreaterThan(80);
    if (isMobile) {
      expect(await gapBelow()).toBeLessThan(20);
    }
    await expectNoSidewaysScroll(page);
    expect(complaints).toEqual([]);
  },
);

signedInTest(
  "the owner's name stands beside Settings and can be changed there",
  async ({ page, isMobile, complaints }) => {
    await page.goto(isMobile ? "/chats" : "/");
    const owner = (name: string) =>
      page
        .getByRole("button", { name: `Your name: ${name}`, exact: true })
        .filter({ visible: true });
    await expect(owner("Sam")).toContainText(/^S/);

    await owner("Sam").click();
    const name = page.getByLabel("Your name", { exact: true }).last();
    await expect(name).toHaveValue("Sam");
    await expectAccessible(page);
    await name.fill("n".repeat(51));
    await name.press("Enter");
    await expect(name).toHaveAccessibleDescription(
      "That name has 51 characters. It can have at most 50.",
    );
    await name.fill("zoë O’Neil");
    await name.press("Enter");

    await expect(owner("zoë O’Neil")).toContainText(/^Z/);
    await expect(owner("zoë O’Neil")).toBeFocused();
    await page.reload();
    await expect(owner("zoë O’Neil")).toBeVisible();
    await owner("zoë O’Neil").click();
    await name.fill("n".repeat(50));
    await name.press("Enter");
    await expect(owner("n".repeat(50))).toBeVisible();
    await expectNoSidewaysScroll(page);
    expect(complaints).toEqual([]);
  },
);

signedInTest(
  "the message box shows focus as one line around the whole box",
  async ({ page, standIn }) => {
    standIn.replies.push({ pieces: ["Hello."] });
    const chat = await startChat(page, "Say hello");
    for (const [address, label] of [
      ["/", "Say what you want done"],
      [chat, "Add to this chat"],
    ] as const) {
      await page.goto(address);
      const text = page.getByLabel(label);
      const whole = page.locator("[data-message-box]");
      await expect(whole).toHaveCSS("outline-style", "none");
      await text.focus();
      await expect(text).toHaveCSS("outline-style", "none");
      await expect(whole).toHaveCSS("outline-style", "solid");
      await expect(whole).toHaveCSS("outline-width", "3px");

      await page.keyboard.press("Tab");
      await expect(page.locator(":focus")).toHaveCSS("outline-style", "solid");
      await expect(whole).toHaveCSS("outline-style", "none");
    }
  },
);

signedInTest(
  "the owner can give JamJar a name of its own, and take it back",
  async ({ page, standIn, isMobile, complaints }) => {
    standIn.replies.push({ pieces: ["Hello."] });
    const chat = await startChat(page, "Say hello");
    await page.goto("/settings/appearance");
    const name = page.getByLabel("JamJar’s name");
    await expect(name).toHaveAttribute("placeholder", "JamJar");
    await name.fill("n".repeat(31));
    await name.press("Enter");
    await expect(name).toHaveAccessibleDescription(
      "That has 31 characters. It can have at most 30.",
    );
    await expectAccessible(page);
    await name.fill("Aunt Marmalade");
    await name.press("Enter");
    await expect(page.getByText("Saved.")).toBeAttached();
    await expect(page).toHaveTitle("Appearance settings · Aunt Marmalade");
    const agent = page.getByLabel("Agent’s name");
    await expect(agent).toHaveAttribute("placeholder", "Jammy");
    await agent.fill("Paddington");
    await agent.press("Enter");
    await expect(agent).toHaveValue("Paddington");
    await expect
      .poll(
        async () =>
          (await (await page.request.get("/api/settings")).json()).settings
            .agent_name,
      )
      .toBe("Paddington");

    await page.goto(chat);
    await expect(
      page.getByRole("heading", { name: "Paddington said" }),
    ).toBeAttached();
    await page.goto("/");
    await expect(
      page.getByRole("heading", { name: "What should Paddington do?" }),
    ).toBeVisible();
    await page.goto(isMobile ? "/chats" : "/");
    await expect(
      page.getByText("Aunt Marmalade", { exact: true }).filter({
        visible: true,
      }),
    ).toBeVisible();
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);

    await page.goto("/settings/appearance");
    await name.fill("");
    await name.press("Tab");
    await expect(page).toHaveTitle("Appearance settings · JamJar");
    expect(complaints).toEqual([]);
  },
);

signedInTest(
  "a picked model writes the heading, which shows at once and in Settings can be switched off",
  async ({ page, standIn, complaints }) => {
    const chat = await startChat(page, "Plan my garden");
    standIn.replies.push({ pieces: ["Raised beds would suit it."] });
    await page.goto(chat);
    await expect(page.getByRole("main")).toContainText("Raised beds");
    await page.goto("/");
    const heading = page.getByRole("main").getByRole("heading");
    await expect(heading).toHaveText("What should Jammy do?");

    const suggested = "Hello, Sam. <b>Back</b> to the garden?";
    standIn.replies.push({ pieces: [JSON.stringify({ heading: suggested })] });
    await page.request.put("/api/settings", {
      data: { heading_model: "vllm/other" },
    });
    await expect(heading).toHaveText(suggested);
    expect(JSON.stringify(standIn.asked.at(-1))).toContain("Plan my garden");
    await page.reload();
    await expect(heading).toHaveText(suggested);
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);

    await page.goto("/settings/appearance");
    const on = page.getByRole("switch", { name: /Suggested heading/ });
    await on.press("Space");
    await expect(on).not.toBeChecked();
    await expect(page.getByText("Saved.")).toBeAttached();
    await page.goto("/");
    await expect(heading).toHaveText("What should Jammy do?");
    expect(complaints).toEqual([]);
  },
);
