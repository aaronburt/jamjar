import type { Page } from "@playwright/test";
import {
  expect,
  expectAccessible,
  expectNoSidewaysScroll,
  expectPageStaysPut,
  signedInTest,
} from "./core";

const password = "a few words in a row";

async function withSecurityKey(page: Page) {
  const browser = await page.context().newCDPSession(page);
  await browser.send("WebAuthn.enable");
  const { authenticatorId } = await browser.send(
    "WebAuthn.addVirtualAuthenticator",
    {
      options: {
        protocol: "ctap2",
        transport: "internal",
        hasResidentKey: true,
        hasUserVerification: true,
        isUserVerified: true,
        automaticPresenceSimulation: true,
      },
    },
  );
  return {
    unlocked: (isUserVerified: boolean) =>
      browser.send("WebAuthn.setUserVerified", {
        authenticatorId,
        isUserVerified,
      }),
  };
}

async function addPasskey(page: Page, name: string) {
  await page.goto("/settings/sign-in");
  await page.getByRole("button", { name: "Add a passkey" }).click();
  await page.getByLabel("Name of this passkey").fill(name);
  await page.getByLabel("Current password").fill(password);
  await page.getByRole("button", { name: "Add this passkey" }).click();
  await expect(
    page.getByRole("list", { name: "Passkeys" }).getByText(name).first(),
  ).toBeVisible();
}

signedInTest.describe("at localhost", () => {
  signedInTest.use({ coreHost: "localhost" });
  signedInTest.skip(
    ({ browserName }) => browserName !== "chromium",
    "Only Chromium has a security key for tests.",
  );

  signedInTest(
    "a passkey is added, signs in by itself, and ends another device's session",
    async ({ page, browser, coreAddress, complaints }) => {
      await withSecurityKey(page);
      await page.goto("/settings");
      await page.getByRole("link", { name: "Sign-in" }).click();
      await expect(
        page.getByRole("heading", { name: "Sign-in", exact: true }),
      ).toBeFocused();
      await page.getByRole("button", { name: "Add a passkey" }).click();
      await expect(page.getByLabel("Name of this passkey")).toBeFocused();
      await expect(page.getByLabel("Name of this passkey")).toHaveValue(
        /^Chrome on /,
      );
      await expectAccessible(page);
      await page.getByLabel("Name of this passkey").fill("My laptop");
      await page.getByLabel("Current password").fill(password);
      await page.getByRole("button", { name: "Add this passkey" }).click();
      const passkeys = page.getByRole("list", { name: "Passkeys" });
      await expect(passkeys.getByRole("listitem")).toContainText("My laptop");
      await expect(passkeys).toBeFocused();

      const other = await browser.newContext({
        baseURL: coreAddress,
        userAgent: "Mozilla/5.0 (Windows NT 10.0; rv:146.0) Firefox/146.0",
      });
      await other.request.post("/api/session", { data: { password } });
      expect((await other.request.get("/api/jobs")).status()).toBe(200);

      await page
        .getByRole("listitem")
        .filter({ hasText: "This device" })
        .getByRole("button", { name: "Sign out", exact: true })
        .click();
      await expect(
        page.getByRole("heading", { name: "Sign in" }),
      ).toBeFocused();
      await expectAccessible(page);
      await page
        .getByRole("button", { name: "Sign in with a passkey" })
        .click();
      const devices = page.getByRole("list", { name: "Signed-in devices" });
      await expect(devices.getByRole("listitem")).toHaveCount(2);
      await expectAccessible(page);
      await expectNoSidewaysScroll(page);
      await expectPageStaysPut(page);

      await devices
        .getByRole("button", {
          name: "Sign out Firefox on Windows",
        })
        .click();
      await expect(devices.getByRole("listitem")).toHaveCount(1);
      await expect(devices).toBeFocused();
      expect((await other.request.get("/api/jobs")).status()).toBe(401);
      await other.close();
      expect(complaints).toEqual([]);
    },
  );

  signedInTest(
    "a removed passkey no longer signs in, and the password still does",
    async ({ page }) => {
      await withSecurityKey(page);
      await addPasskey(page, "Old laptop");
      const passkeys = page.getByRole("list", { name: "Passkeys" });

      await page
        .getByRole("button", { name: "Remove the passkey Old laptop" })
        .click();
      await expect(
        page.getByRole("alertdialog", { name: "Remove Old laptop?" }),
      ).toBeVisible();
      await expectAccessible(page);
      await page.getByRole("button", { name: "Remove this passkey" }).click();
      await expect(passkeys.getByRole("listitem")).toHaveCount(0);
      await expect(passkeys).toBeFocused();

      await page.getByRole("button", { name: "Sign out", exact: true }).click();
      await expect(
        page.getByRole("heading", { name: "Sign in" }),
      ).toBeVisible();
      await expect(
        page.getByRole("button", { name: "Sign in with a passkey" }),
      ).toBeHidden();
      await page.getByLabel("Password", { exact: true }).fill(password);
      await page.getByRole("button", { name: "Sign in" }).click();
      await expect(
        page.getByRole("heading", { name: "Sign-in", exact: true }),
      ).toBeVisible();
    },
  );

  signedInTest(
    "a wrong password adds no passkey, and a device that stays locked does not sign in",
    async ({ page }) => {
      const key = await withSecurityKey(page);
      await page.goto("/settings/sign-in");
      await page.getByRole("button", { name: "Add a passkey" }).click();
      await page.getByRole("button", { name: "Add this passkey" }).click();
      const field = page.getByLabel("Current password");
      await expect(field).toHaveAccessibleDescription(
        "Type your password first.",
      );
      await expect(field).toBeFocused();
      await field.fill("not the password");
      await field.press("Enter");
      await expect(field).toHaveAccessibleDescription(
        "That is not the password. Check it and try again.",
      );
      await addPasskey(page, "Laptop");

      await key.unlocked(false);
      await page.getByRole("button", { name: "Sign out", exact: true }).click();
      await page
        .getByRole("button", { name: "Sign in with a passkey" })
        .click();
      await expect(page.getByRole("alert")).toContainText(
        "The passkey did not sign you in.",
      );
      await expectAccessible(page);
      await key.unlocked(true);
      await page
        .getByRole("button", { name: "Sign in with a passkey" })
        .click();
      await expect(
        page.getByRole("heading", { name: "Sign-in", exact: true }),
      ).toBeFocused();
    },
  );
});

signedInTest(
  "at a bare IP address the page says why there are no passkeys",
  async ({ page }) => {
    await page.goto("/settings/sign-in");

    await expect(
      page.getByText(/Passkeys need JamJar to be at an https address/),
    ).toBeVisible();
    await expect(
      page.getByRole("button", { name: "Add a passkey" }),
    ).toBeHidden();
  },
);
