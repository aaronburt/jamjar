import {
  expect,
  expectAccessible,
  expectNoSidewaysScroll,
  signedInTest,
  startChat,
} from "./core";
import { gate } from "./stand-in";

signedInTest(
  "finished steps stay unfolded when the owner switches folding off",
  async ({ page, standIn }) => {
    await page.goto("/settings/appearance");
    const folding = page.getByRole("switch", {
      name: "Fold steps when a chat finishes",
    });
    await expect(folding).toBeChecked();
    await folding.press("Space");
    await expect(folding).not.toBeChecked();
    standIn.replies.push(
      { pieces: ["Looking."], steps: [{ command: "ls" }] },
      { pieces: ["All done."] },
    );
    standIn.commands.push({ pieces: ["a.jpg\n"] });
    const chat = await startChat(page, "Look around");
    await page.goto(chat);

    await expect(page.getByRole("main")).toContainText("All done.");
    await expect(page.getByRole("list", { name: "Steps" })).toContainText(
      "Done: ls",
    );
  },
);

signedInTest(
  "only the last steps of a working chat show on a phone",
  async ({ page, standIn, isMobile }) => {
    const never = gate();
    const steps = Array.from({ length: 6 }, (_, place) => ({
      command: `echo ${place}`,
      description: `Step number ${place}`,
    }));
    standIn.replies.push({ pieces: [], steps });
    standIn.commands.push(
      ...steps.slice(1).map(() => ({ pieces: ["fine\n"] })),
      { pieces: ["half"], beforeEnd: never.closed },
    );
    const chat = await startChat(page, "Work on");
    await page.goto(chat);
    await expect(page.getByText("Working: Step number 5")).toBeVisible();
    const first = page.getByText("Done: Step number 0");

    if (!isMobile) {
      await expect(first).toBeVisible();
      never.open();
      return;
    }
    await expect(first).toBeHidden();
    await expectAccessible(page);
    await page.getByRole("button", { name: "2 steps" }).click();
    await expect(first).toBeVisible();
    await expectNoSidewaysScroll(page);
    never.open();
  },
);

signedInTest(
  "every icon on the chat screens says its name on hover",
  async ({ page, standIn }) => {
    const never = gate();
    standIn.replies.push({ pieces: ["Busy."], beforeEnd: never.closed });
    const chat = await startChat(page, "Stay busy");
    for (const address of ["/", "/chats", chat]) {
      await page.goto(address);
      await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
      const nameless = await page
        .locator(":is(a, button):has(svg)")
        .evaluateAll((controls) =>
          controls
            .filter(
              (control) =>
                control.checkVisibility() &&
                !control.textContent?.trim() &&
                !control.getAttribute("title"),
            )
            .map((control) => control.outerHTML),
        );
      expect(nameless).toEqual([]);
    }
    await expect(page.getByRole("button", { name: "Stop" })).toHaveAttribute(
      "title",
      "Stop",
    );
    never.open();
  },
);
