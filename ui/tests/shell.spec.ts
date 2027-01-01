import { expect, expectAccessible, test } from "./core";

test("the page loads from the core with nothing refused by its content rule", async ({
  page,
  complaints,
}) => {
  const answer = await page.goto("/");

  expect(answer?.headers()["content-security-policy"]).toContain(
    "default-src 'self'",
  );
  await expect(
    page.getByRole("heading", { name: "Set your password" }),
  ).toBeVisible();
  const logo = page.locator("img");
  await expect(logo).toBeVisible();
  const drawn = await logo.evaluate((image: HTMLImageElement) =>
    image.decode().then(() => image.src),
  );
  const tabIcon = await page
    .locator('link[rel="icon"]')
    .evaluate((link: HTMLLinkElement) => link.href);
  expect(tabIcon).toBe(drawn);
  await expect
    .poll(() =>
      page.evaluate(() =>
        document.fonts.check('700 20px "Gabarito Variable"', "JamJar"),
      ),
    )
    .toBe(true);
  expect(complaints).toEqual([]);
});

test("moving between addresses keeps the browser's history, title and focus", async ({
  page,
}) => {
  await page.request.put("/api/password", {
    data: { new_password: "a few words in a row" },
  });
  await page.goto("/nowhere");
  const lost = page.getByRole("heading", { name: "Nothing at this address" });
  await expect(lost).toBeVisible();
  await expect(page).toHaveTitle("Nothing at this address · JamJar");
  await expectAccessible(page);

  await page.getByRole("link", { name: "Go to Start a chat" }).click();

  const start = page.getByRole("heading", { name: "Start a chat" });
  await expect(start).toBeFocused();
  await expect(page).toHaveURL("/");
  await expect(page).toHaveTitle("Start a chat · JamJar");
  await expectAccessible(page);

  await page.goBack();

  await expect(lost).toBeFocused();
});
