import {
  chatAddress,
  expect,
  expectAccessible,
  expectNoSidewaysScroll,
  signedInTest,
  startChat,
} from "./core";
import { gate } from "./stand-in";

signedInTest(
  "deleting a chat asks first, then keeps only its notes",
  async ({ page, standIn, isMobile, complaints }) => {
    standIn.replies.push(
      {
        pieces: [],
        webCalls: ["Prefers trains.", "Likes the coast."].map((text) => ({
          tool: "suggest_note",
          arguments: { action: "add", text },
        })),
      },
      { pieces: ["Take the 08:12."] },
      { pieces: ["Hello."] },
    );
    const chat = await startChat(page, "Find a train");
    await page.goto(chat);
    await expect(page.getByRole("main")).toContainText("Take the 08:12.");
    await page
      .getByRole("button", { name: "Remember this note", exact: true })
      .first()
      .click();
    const other = await startChat(page, "Another chat");
    await expect(page.getByText("Prefers trains.")).toHaveCount(0);

    const more = page.getByRole("button", { name: "More for this chat" });
    await more.click();
    await expectNoSidewaysScroll(page);
    await page.getByRole("button", { name: "Delete this chat" }).click();
    const question = page.getByRole("alertdialog", {
      name: "Delete this chat?",
    });
    await expect(question).toBeVisible();
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);
    await question.getByRole("button", { name: "Keep it" }).click();
    await expect(question).toBeHidden();
    await expect(page.getByRole("main")).toContainText("Take the 08:12.");

    await more.click();
    await page.getByRole("button", { name: "Delete this chat" }).click();
    await question.getByRole("button", { name: "Delete this chat" }).click();

    await expect(page).toHaveURL(isMobile ? /\/chats$/ : /\/$/);
    await expect(page.getByRole("heading", { level: 1 })).toBeFocused();
    const list = page.locator(`a[href="${other}"]`).filter({ visible: true });
    await expect(list).toBeVisible();
    await expect(page.locator(`a[href="${chat}"]`)).toHaveCount(0);
    expect(
      (await page.request.get(`/api/jobs/${chat.slice(7)}`)).status(),
    ).toBe(404);
    await expect.poll(() => standIn.removedFolders).toEqual(["/folders/1"]);

    await page.goto("/settings/memory");
    const notes = page.getByRole("list", { name: "Notes" });
    await expect(notes).toContainText("Prefers trains.");
    await expect(notes).toContainText("a deleted chat");
    await expect(
      page.getByRole("list", { name: "Waiting for you" }),
    ).toContainText("Likes the coast.");
    await expectAccessible(page);

    await page.goto(chat);
    await expect(
      page.getByRole("heading", { name: "There is no such chat" }),
    ).toBeVisible();
    expect(
      complaints.filter((complaint) => !complaint.includes("404")),
    ).toEqual([]);
  },
);

signedInTest(
  "a working chat can be deleted, and another open page sees it go",
  async ({ page, standIn, context }) => {
    const never = gate();
    standIn.replies.push({ pieces: ["Busy."], beforeEnd: never.closed });
    const chat = await startChat(page, "Stay busy");
    await page.goto(chat);
    expect(page.url()).toMatch(chatAddress);
    await expect(page.getByRole("main")).toContainText("Busy.");
    const second = await context.newPage();
    await second.goto(chat);
    await expect(second.getByRole("main")).toContainText("Busy.");

    await page.getByRole("button", { name: "More for this chat" }).click();
    await page.getByRole("button", { name: "Delete this chat" }).click();
    await page
      .getByRole("alertdialog")
      .getByRole("button", { name: "Delete this chat" })
      .click();

    await expect(page).not.toHaveURL(chatAddress);
    await expect(
      second.getByRole("heading", { name: "There is no such chat" }),
    ).toBeVisible();
    await expect(second.locator(`a[href="${chat}"]`)).toHaveCount(0);
    never.open();
  },
);

signedInTest(
  "a deleted chat leaves the search results too",
  async ({ page, standIn, isMobile }) => {
    signedInTest.skip(isMobile, "On a phone the results are on another page.");
    standIn.replies.push({ pieces: ["Found one."] });
    const chat = await startChat(page, "Find a train");
    await page.goto(chat);
    await expect(page.getByRole("main")).toContainText("Found one.");
    await page.getByRole("button", { name: "Search your chats" }).click();
    await page
      .getByRole("textbox", { name: "Search your chats" })
      .fill("train");
    const results = page.getByRole("list", { name: "Chats found" });
    await expect(results.getByRole("listitem")).toHaveCount(1);

    await page.getByRole("button", { name: "More for this chat" }).click();
    await page.getByRole("button", { name: "Delete this chat" }).click();
    await page
      .getByRole("alertdialog")
      .getByRole("button", { name: "Delete this chat" })
      .click();

    await expect(page.getByText("No chats found")).toBeVisible();
  },
);
