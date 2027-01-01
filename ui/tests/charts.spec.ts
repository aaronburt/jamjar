import {
  expect,
  expectAccessible,
  expectNoSidewaysScroll,
  signedInTest,
  startChat,
} from "./core";
import { gate } from "./stand-in";

const block = (chart: object) =>
  `\`\`\`chart\n${JSON.stringify(chart)}\n\`\`\``;

const dryers = block({
  type: "bar",
  title: "Running cost a year",
  unit: "£",
  labels: [
    "Bosch WQG24",
    "Beko B5T",
    "Hoover H-Dry 500 with a much longer name than the others",
  ],
  series: [{ name: "Cost", values: [57, 71, 110] }],
});
const noise = block({
  type: "bar",
  title: "Noise",
  unit: "dB",
  labels: ["Bosch WQG24", "Beko B5T"],
  series: [
    { name: "Drying", values: [62, 64] },
    { name: "Cooling", values: [55, null] },
  ],
});
const months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug"];
const use = block({
  type: "line",
  title: "Electricity used",
  unit: "kWh",
  labels: months.map((month) => `${month} 2026`),
  series: ["Flat", "House", "Office", "Shed", "Garage"].map((name, place) => ({
    name,
    values: months.map(
      (_, month) => 260 - place * 45 + ((month * (place + 3) * 17) % 60),
    ),
  })),
});
const shares = block({
  type: "pie",
  title: "Where the power goes",
  unit: "kWh",
  labels: ["Heating", "Hot water", "Kitchen", "Washing", "Everything else"],
  series: [{ name: "Use", values: [410, 220, 160, 90, 60] }],
});

signedInTest(
  "a reply draws its charts, and a half-written one shows no code",
  async ({ page, standIn, complaints }) => {
    const middle = gate();
    standIn.replies.push({
      pieces: [`The **Bosch** is cheapest.\n\n${dryers.slice(0, 60)}`],
      beforeEnd: middle.closed,
    });
    await page.goto(await startChat(page, "Compare dryers"));
    const chat = page.getByRole("region", { name: "Conversation" });
    await expect(chat.getByText("Drawing a chart.")).toBeVisible();
    await expect(chat).not.toContainText("labels");
    middle.open();
    await expect(chat).toContainText("could not draw this chart");

    standIn.replies.push({
      pieces: [
        `The **Bosch** is cheapest.\n\n${dryers}\n\n${noise}\n\n${use}\n\n${shares}\n\nThat is all.`,
      ],
    });
    await page.getByRole("textbox", { name: "Add to this chat" }).fill("Again");
    await page.keyboard.press("Enter");
    const bars = chat.getByRole("figure", { name: "Running cost a year" });
    await expect(bars.getByRole("cell", { name: "£57" })).toBeVisible();
    await expect(
      chat.getByRole("cell", { name: "Cooling: None given" }),
    ).toBeVisible();
    await expect(
      chat.getByRole("row", { name: "Heating 44% 410 kWh" }),
    ).toBeVisible();

    const line = chat.getByRole("figure", { name: "Electricity used" });
    await line.getByRole("button", { name: "Numbers" }).click();
    await expect(
      line.getByRole("rowheader", { name: "Mar 2026" }),
    ).toBeVisible();
    await expectAccessible(page);
    await expectNoSidewaysScroll(page);
    await page.setViewportSize({ width: 320, height: 700 });
    await expect(() => expectNoSidewaysScroll(page)).toPass();
    expect(complaints).toEqual([]);
  },
);

signedInTest(
  "pointing at a line chart shows the values there",
  async ({ page, standIn }) => {
    standIn.replies.push({ pieces: [use] });
    await page.goto(await startChat(page, "How much power?"));
    const line = page.getByRole("figure", { name: "Electricity used" });
    await expect(line).toContainText("Aug 2026");
    const plot = line.locator("[data-plot]");
    await plot.scrollIntoViewIfNeeded();
    const box = await plot.boundingBox();
    if (!box) {
      throw new Error("The plot is not on the page.");
    }
    await page.mouse.move(box.x + 2, box.y + box.height / 2);
    await expect(line.locator("[data-pointed]")).toHaveText("Jan 2026");
  },
);

signedInTest(
  "replies are Visual until the owner picks Text",
  async ({ page, standIn }) => {
    await page.goto("/settings/instructions");
    const visual = page.getByRole("radio", { name: "Visual" });
    const text = page.getByRole("radio", { name: "Text" });
    await expect(visual).toBeChecked();
    await expectAccessible(page);
    await page.getByText("Text", { exact: true }).click();
    await expect(page.getByText("Saved.")).toBeAttached();
    await page.reload();
    await expect(text).toBeChecked();

    standIn.replies.push({ pieces: ["Two."] });
    await page.goto(await startChat(page, "One or two?"));
    await expect(page.getByText("Two.").first()).toBeVisible();
    expect(JSON.stringify(standIn.asked)).toContain(
      "The owner prefers answers in words.",
    );
  },
);
