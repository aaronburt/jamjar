import { defineConfig, devices } from "@playwright/test";

export default defineConfig({
  testDir: "tests",
  globalSetup: "./tests/build-core.ts",
  forbidOnly: Boolean(process.env.CI),
  fullyParallel: true,
  reporter: "list",
  use: {
    launchOptions: { executablePath: process.env.JAMJAR_CHROMIUM },
  },
  projects: [
    {
      name: "desktop-light",
      use: { ...devices["Desktop Chrome"], colorScheme: "light" },
    },
    {
      name: "desktop-dark",
      use: { ...devices["Desktop Chrome"], colorScheme: "dark" },
    },
    {
      name: "phone-light",
      use: { ...devices["Pixel 7"], colorScheme: "light" },
    },
    {
      name: "phone-dark",
      use: { ...devices["Pixel 7"], colorScheme: "dark" },
    },
  ],
});
