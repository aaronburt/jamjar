import type { Page } from "@playwright/test";
import {
  chatAddress,
  expect,
  expectAccessible,
  signedInTest,
  startChat,
} from "./core";

const home = (page: Page) =>
  page.getByRole("textbox", { name: "Say what you want done" });
const chat = (page: Page) => page.getByRole("textbox", { name: /this chat/ });

signedInTest(
  "a half-written message waits in its own chat until it is sent",
  async ({ page, standIn, isMobile, complaints }) => {
    standIn.replies.push(
      { pieces: ["First here."] },
      { pieces: ["Second here."] },
      { pieces: ["Thanks."] },
    );
    const first = await startChat(page, "Plan a trip");
    await page.goto(first);
    await expect(page.getByRole("main")).toContainText("First here.");
    const second = await startChat(page, "Bake bread");

    await chat(page).fill("By train, and");
    await page.locator("input[type=file]").setInputFiles({
      name: "dates.txt",
      mimeType: "text/plain",
      buffer: Buffer.from("June"),
    });
    const files = page.getByRole("list", { name: "Files to send" });
    await expect(files).toContainText("dates.txt 4 bytes");

    await (isMobile
      ? page.goto(second)
      : page.getByRole("link", { name: /Bake bread/ }).click());
    await expect(page.getByRole("main")).toContainText("Second here.");
    await expect(chat(page)).toHaveValue("");
    await expect(files).toBeHidden();
    await page.goto("/");
    await expect(home(page)).toHaveValue("");
    await home(page).fill("Something new");

    await page.goto(first);
    await expect(chat(page)).toHaveValue("By train, and");
    await expect(files).toContainText("dates.txt 4 bytes");
    await expectAccessible(page);
    await page.getByRole("button", { name: "Send" }).click();
    await expect(page.getByRole("main")).toContainText("Thanks.");
    expect(standIn.files).toEqual([{ name: "dates.txt", text: "June" }]);
    await page.reload();
    await expect(chat(page)).toHaveValue("");

    await page.goto("/");
    await expect(home(page)).toHaveValue("Something new");
    standIn.replies.push({ pieces: ["Started."] });
    await home(page).press("Enter");
    await expect(page).toHaveURL(chatAddress);
    await page.goto("/");
    await expect(home(page)).toHaveValue("");
    expect(complaints).toEqual([]);
  },
);

signedInTest(
  "deleting a chat drops what was being written in it",
  async ({ page, standIn }) => {
    standIn.replies.push({ pieces: ["Here."] });
    await page.goto(await startChat(page, "Plan a trip"));
    await expect(page.getByRole("main")).toContainText("Here.");
    await chat(page).fill("Never mind");
    const drafts = () =>
      page.evaluate(() =>
        Object.keys(localStorage).filter((key) => key.includes("draft")),
      );
    expect(await drafts()).toHaveLength(1);
    await page.getByRole("button", { name: "More for this chat" }).click();
    await page.getByRole("button", { name: "Delete this chat" }).click();
    await page
      .getByRole("alertdialog")
      .or(page.getByRole("dialog"))
      .getByRole("button", { name: "Delete this chat" })
      .click();
    await expect.poll(drafts).toEqual([]);
  },
);
