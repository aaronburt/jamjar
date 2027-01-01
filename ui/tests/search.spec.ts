import {
  expect,
  expectAccessible,
  expectNoSidewaysScroll,
  expectPageStaysPut,
  signedInTest,
  startChat,
} from "./core";

const filler = Array.from({ length: 40 }, (_, line) => `Line ${line}.`);

signedInTest(
  "searching finds a chat by its words and opens it at that message",
  async ({ page, standIn, isMobile, complaints }) => {
    standIn.replies.push(
      {
        pieces: ["The Bosch is the best **dryer**."],
        steps: [{ command: "ls", description: "Look" }],
      },
      { pieces: [filler.join("\n\n")] },
      { pieces: ["Take the 08:12."] },
    );
    standIn.commands.push({ pieces: ["teapot"] });
    const chat = await startChat(page, "Compare them for me");
    await page.goto(chat);
    await expect(page.getByRole("main")).toContainText("Line 39.");
    await page.goto(await startChat(page, "Find a train"));
    await expect(page.getByRole("main")).toContainText("Take the 08:12.");
    if (isMobile) {
      await page.getByRole("link", { name: "All chats" }).click();
    }

    const list = page.locator(isMobile ? "main" : "nav[aria-label=Chats]");
    await list.getByRole("button", { name: "Search your chats" }).click();
    const box = list.getByRole("textbox", { name: "Search your chats" });
    await expect(box).toBeFocused();
    await expect(
      list.getByRole("link", { name: /Compare them/ }),
    ).toBeVisible();
    await box.fill("DRYER best");
    const found = list.getByRole("list", { name: "Chats found" });
    await expect(found.getByRole("link")).toHaveCount(1);
    await expect(found.locator("mark")).toHaveText(["best", "dryer"]);
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);
    await expectPageStaysPut(page);

    await found.getByRole("link").click();
    await expect(page).toHaveURL(new RegExp(`${chat}/\\d+$`));
    await expect(
      page.getByRole("main").getByText("The Bosch is the best"),
    ).toBeInViewport();
    await expect(
      page.getByRole("region", { name: "Conversation" }).getByText("Line 39."),
    ).not.toBeInViewport();
    await page.reload();
    await expect(
      page.getByRole("main").getByText("The Bosch is the best"),
    ).toBeInViewport();
    expect(complaints).toEqual([]);
  },
);

signedInTest(
  "a search that finds nothing says so, and closing it brings the chats back",
  async ({ page, standIn, isMobile }) => {
    standIn.replies.push({ pieces: ["Hello."] });
    await page.goto(await startChat(page, "Say hello"));
    await expect(page.getByRole("main")).toContainText("Hello.");
    await page.goto(isMobile ? "/chats" : "/");
    const list = page.locator(isMobile ? "main" : "nav[aria-label=Chats]");
    await list.getByRole("button", { name: "Search your chats" }).click();
    const box = list.getByRole("textbox", { name: "Search your chats" });
    await box.fill("kettle");
    await expect(list.getByText("No chats found")).toBeVisible();
    await expect(list.getByRole("link", { name: /Say hello/ })).toBeHidden();
    await expectAccessible(page);

    await box.press("Escape");
    await expect(box).toBeHidden();
    await expect(list.getByRole("link", { name: /Say hello/ })).toBeVisible();
  },
);

signedInTest(
  "a text field shows focus as one line on its own edge",
  async ({ page, isMobile }) => {
    await page.goto("/chats");
    await page
      .locator(isMobile ? "main" : "nav[aria-label=Chats]")
      .getByRole("button", { name: "Search your chats" })
      .click();
    const search = page.getByRole("textbox", { name: "Search your chats" });
    await expect(search).toBeFocused();
    await expect(search).toHaveCSS("outline-width", "2px");
    await expect(search).toHaveCSS("outline-offset", "-2px");
    await expect(search).toHaveCSS("border-top-width", "0px");
    await page.goto("/settings/instructions");
    const box = page.getByLabel("For every chat");
    await box.focus();
    await expect(box).toHaveCSS("outline-offset", "-2px");
  },
);
