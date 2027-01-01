import { expect, expectAccessible, expectNoSidewaysScroll, test } from "./core";

const password = "a few words in a row";

test("the first visitor sets the password and is signed in", async ({
  page,
  complaints,
}) => {
  await page.goto("/");
  await expect(page).toHaveTitle("Set your password · JamJar");
  await expectAccessible(page);

  const field = page.getByLabel("Password", { exact: true });
  await field.fill("nine char");
  await page.getByRole("button", { name: "Set password and sign in" }).click();

  await expect(field).toHaveAccessibleDescription(
    /That password has 9 characters\. It needs at least 15\./,
  );
  await expect(field).toBeFocused();
  await expectAccessible(page);

  await field.fill(password);
  await field.press("Enter");

  await expect(
    page.getByRole("heading", { name: "Start a chat" }),
  ).toBeFocused();
  await page.reload();
  await expect(
    page.getByRole("heading", { name: "Start a chat" }),
  ).toBeVisible();
  expect(complaints).toEqual([]);
});

test("a later visitor signs in, and a wrong password is refused", async ({
  page,
  request,
}) => {
  await request.put("/api/password", { data: { new_password: password } });
  await page.goto("/");
  await expect(page).toHaveTitle("Sign in · JamJar");
  const field = page.getByLabel("Password", { exact: true });

  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(field).toHaveAccessibleDescription(
    "Type your password, then sign in.",
  );

  await field.fill("not the password at all");
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(field).toHaveAccessibleDescription(
    "That is not the password. Check it and try again.",
  );
  await expect(field).toBeFocused();
  await expectAccessible(page);

  await field.fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(
    page.getByRole("heading", { name: "Start a chat" }),
  ).toBeVisible();
});

test("the password can be shown and hidden again", async ({ page }) => {
  await page.goto("/");
  const field = page.getByLabel("Password", { exact: true });
  const show = page.getByRole("button", { name: "Show" });
  await expect(field).toHaveAttribute("type", "password");

  await show.click();
  await expect(field).toHaveAttribute("type", "text");
  await expect(show).toHaveAttribute("aria-pressed", "true");

  await show.click();
  await expect(field).toHaveAttribute("type", "password");
});

test("ten wrong passwords pause sign-in and the page says for how long", async ({
  page,
  request,
}) => {
  await request.put("/api/password", { data: { new_password: password } });
  for (let guess = 0; guess < 10; guess++) {
    await page.request.post("/api/session", {
      data: { password: `wrong guess number ${guess}` },
    });
  }
  await page.goto("/");

  const field = page.getByLabel("Password", { exact: true });
  await field.fill(password);
  await page.getByRole("button", { name: "Sign in" }).click();

  await expect(page.getByRole("alert")).toContainText(
    /Password sign-in is paused for (5 minutes|4 minutes \d+ seconds?)/,
  );
  await expect(field).toBeDisabled();
  await expect(page.getByRole("button", { name: "Sign in" })).toHaveAttribute(
    "aria-disabled",
    "true",
  );
  await expectAccessible(page);
});

test("a server that cannot be reached is said so, and trying again works", async ({
  page,
}) => {
  await page.route("/api/session", (route) => route.abort());
  await page.goto("/");
  await expect(
    page.getByRole("heading", { name: "JamJar could not be reached" }),
  ).toBeVisible();
  await expectAccessible(page);

  await page.unroute("/api/session");
  await page.getByRole("button", { name: "Try again" }).click();

  await expect(
    page.getByRole("heading", { name: "Set your password" }),
  ).toBeFocused();
});

test("the screen fits 320 pixels and every control is at least 44 pixels high", async ({
  page,
}) => {
  await page.setViewportSize({ width: 320, height: 640 });
  await page.goto("/");
  await expect(
    page.getByRole("heading", { name: "Set your password" }),
  ).toBeVisible();

  await expectNoSidewaysScroll(page);
  for (const control of await page.locator("button, input").all()) {
    const box = await control.boundingBox();
    expect(box?.height).toBeGreaterThanOrEqual(44);
    expect(box?.width).toBeGreaterThanOrEqual(44);
  }
});
