import type { Locator } from "@playwright/test";
import {
  expect,
  expectNoSidewaysScroll,
  internetPicker,
  signedInTest,
  startChat,
} from "./core";

const place = async (part: Locator) => {
  const box = await part.boundingBox();
  if (!box) {
    throw new Error("This part is not on the screen.");
  }
  return { ...box, right: box.x + box.width, bottom: box.y + box.height };
};

signedInTest(
  "at 200% text a phone still shows a chat's title and its switches",
  async ({ page, standIn, isMobile }) => {
    signedInTest.skip(!isMobile, "A computer has the room.");
    standIn.replies.push({ pieces: ["Done."] });
    await page.goto(await startChat(page, "Compare energy use"));
    await expect(page.getByRole("main")).toContainText("Done.");
    const title = page.getByRole("heading", { level: 1 });
    const more = page.getByRole("button", { name: "More for this chat" });
    const beside = [await place(title), await place(more)] as const;
    expect(beside[1].x).toBeGreaterThanOrEqual(beside[0].right);

    await page.evaluate(() => {
      document.documentElement.style.fontSize = "200%";
    });
    const words = await place(title);
    expect(words.width).toBeGreaterThan(200);
    expect((await place(more)).y).toBeGreaterThanOrEqual(words.bottom);
    await expectNoSidewaysScroll(page);

    await more.click();
    const web = page
      .getByRole("switch", { name: "Web" })
      .locator("xpath=../..");
    const name = await place(web.getByText("Web", { exact: true }));
    const state = await place(web.getByText("On", { exact: true }));
    expect(state.y).toBeGreaterThanOrEqual(name.bottom);
    const level = internetPicker(page).getByText("Limited");
    await level.scrollIntoViewIfNeeded();
    expect(
      await level.evaluate((word) => word.scrollWidth <= word.clientWidth),
    ).toBe(true);
    const remove = page.getByRole("button", { name: "Delete this chat" });
    await remove.scrollIntoViewIfNeeded();
    await expect(remove).toBeInViewport({ ratio: 1 });
    await expectNoSidewaysScroll(page);
  },
);

signedInTest(
  "the words of a choice always fit, also at 200% text on a phone",
  async ({ page, isMobile }) => {
    const cut = () =>
      page
        .getByRole("group", { name: "Theme" })
        .locator("label")
        .evaluateAll((words) =>
          words.map(
            ({ scrollWidth, clientWidth }) => scrollWidth > clientWidth,
          ),
        );
    await page.goto("/settings/appearance");
    await expect.poll(cut).toEqual([false, false, false]);
    if (isMobile) {
      await page.evaluate(() => {
        document.documentElement.style.fontSize = "200%";
      });
      await expect.poll(cut).toEqual([false, false, false]);
      await expectNoSidewaysScroll(page);
    }
  },
);
