import type { Page } from "@playwright/test";
import {
  expect,
  expectAccessible,
  expectNoSidewaysScroll,
  signedInTest,
} from "./core";

async function picture(page: Page, kind: string): Promise<Buffer> {
  const drawn = await page.evaluate((type) => {
    const canvas = document.createElement("canvas");
    canvas.width = 600;
    canvas.height = 300;
    const pen = canvas.getContext("2d");
    if (pen) {
      pen.fillStyle = "#56700f";
      pen.fillRect(0, 0, 600, 300);
    }
    return canvas.toDataURL(type);
  }, kind);
  return Buffer.from(drawn.split(",")[1] ?? "", "base64");
}

const tabIcon = (page: Page) =>
  page
    .locator('link[rel="icon"]')
    .evaluate((link: HTMLLinkElement) => link.getAttribute("href"));

signedInTest(
  "the owner can use a logo of their own, and go back to the jar",
  async ({ page, isMobile, complaints }) => {
    await page.goto("/settings/appearance");
    const choose = page.getByRole("button", { name: "Choose a logo" });
    const file = page.locator('input[type="file"]');
    const shown = page.getByRole("main").locator("img");
    await expect(choose).toBeVisible();
    await expect(shown).toHaveAttribute("src", /^\/assets\/logo-/);
    const jar = await tabIcon(page);

    await file.setInputFiles({
      name: "logo.svg",
      mimeType: "image/svg+xml",
      buffer: Buffer.from('<svg xmlns="http://www.w3.org/2000/svg"/>'),
    });
    await expect(choose).toHaveAccessibleDescription(
      "That file could not be read as a picture. Choose a PNG, JPEG or WebP.",
    );
    await expectAccessible(page);

    for (const kind of ["image/jpeg", "image/png"]) {
      await file.setInputFiles({
        name: "logo",
        mimeType: kind,
        buffer: await picture(page, kind),
      });
      await expect(shown).toHaveAttribute("src", /^\/api\/logo\?v=/);
    }
    await expect(page.getByText("Saved.")).toBeAttached();
    await expect(page.getByText("could not be read")).toHaveCount(0);
    await expect
      .poll(() =>
        shown.evaluate((image: HTMLImageElement) => [
          image.naturalWidth,
          image.naturalHeight,
        ]),
      )
      .toEqual([256, 128]);
    const own = await shown.getAttribute("src");
    await expect.poll(() => tabIcon(page)).toBe(own);
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);

    await page.goto(isMobile ? "/chats" : "/");
    await expect(page.locator("img").filter({ visible: true })).toHaveAttribute(
      "src",
      own ?? "",
    );

    await page.goto("/settings/appearance");
    await page.getByRole("button", { name: "Back to the jar" }).click();
    await expect(shown).toHaveAttribute("src", /^\/assets\/logo-/);
    await expect(choose).toBeFocused();
    await expect.poll(() => tabIcon(page)).toBe(jar);
    expect(complaints).toEqual([]);
  },
);
