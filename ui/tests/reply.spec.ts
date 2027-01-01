import {
  expect,
  expectAccessible,
  expectNoSidewaysScroll,
  signedInTest,
  startChat,
} from "./core";
import { gate } from "./stand-in";

const reply = `## Best dryer

The **Bosch WQG24** is the best of the eleven: cheapest to run and quietest.

| Dryer | Price | Running cost a year | Noise | Drum | Depth |
| --- | ---: | ---: | ---: | ---: | ---: |
| Bosch WQG24 | £499 | £57 | 62 dB | 8 kg | 61.3 cm |
| Beko B5T | £389 | £71 | 64 dB | 8 kg | 60.5 cm |

### Before you buy

1. Measure the space.
2. Check the [Bosch page](https://example.com/wqg24).
   - It needs \`230 V\`.

- [x] Compared prices
- [ ] Ordered

> Prices were checked today.

\`\`\`sh
curl --silent https://example.com/prices.csv | sort --field-separator=, --key=2 --numeric-sort
\`\`\``;

signedInTest(
  "a reply shows its formatting, while it is written and after",
  async ({ page, standIn }) => {
    const ending = gate();
    standIn.replies.push({ pieces: [reply], beforeEnd: ending.closed });
    await page.goto(await startChat(page, "Compare **dryers**"));
    const chat = page.getByRole("region", { name: "Conversation" });

    await expect(
      chat.getByRole("heading", { name: "Best dryer" }),
    ).toBeVisible();
    ending.open();
    await expect(
      chat.getByRole("heading", { name: "Jammy said" }),
    ).toBeVisible();
    await expect(chat.getByRole("cell", { name: "£499" })).toBeVisible();
    await expect(
      chat.getByRole("link", { name: "Bosch page" }),
    ).toHaveAttribute("target", "_blank");
    await expect(chat).toContainText("Compare **dryers**");
    await expect(chat).not.toContainText("**Bosch");
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);
  },
);

signedInTest(
  "a reply's text is as wide as the column",
  async ({ page, standIn }) => {
    const long = "The heat pump model costs least to run. ".repeat(12).trim();
    standIn.replies.push({
      pieces: [`${long}\n\n- ${long}\n\n> ${long}\n\n---`],
    });
    await page.goto(await startChat(page, "Compare dryers"));
    const said = page
      .getByRole("article")
      .filter({ has: page.getByRole("heading", { name: "Jammy said" }) });
    await expect(said).toBeVisible();

    const column = (await said.boundingBox())?.width ?? 0;
    expect(column).toBeGreaterThan(0);
    for (const block of [
      said.getByRole("paragraph").first(),
      said.getByRole("list"),
      said.getByRole("blockquote"),
    ]) {
      expect((await block.boundingBox())?.width).toBeCloseTo(column, 0);
    }
    await expectNoSidewaysScroll(page);
  },
);
