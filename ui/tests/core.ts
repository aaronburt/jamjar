import { AxeBuilder } from "@axe-core/playwright";
import {
  test as base,
  expect,
  type Locator,
  type Page,
} from "@playwright/test";
import { spawn } from "node:child_process";
import { randomBytes } from "node:crypto";
import { once } from "node:events";
import { mkdtempSync, rmSync } from "node:fs";
import { createServer, type AddressInfo } from "node:net";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { checkerModel, startStandIn, type StandIn } from "./stand-in";

async function freePort(): Promise<number> {
  const server = createServer().listen(0, "127.0.0.1");
  await once(server, "listening");
  const { port } = server.address() as AddressInfo;
  server.close();
  await once(server, "close");
  return port;
}

async function startCore(standIn: StandIn, host: string) {
  const program = process.env.JAMJAR_TEST_CORE;
  if (!program) {
    throw new Error("The core was not built for these tests.");
  }
  const folder = mkdtempSync(join(tmpdir(), "jamjar-page-test-"));
  const port = await freePort();
  const address = `http://${host}:${port}`;
  const core = spawn(program, [], {
    env: {
      JAMJAR_LISTEN_ADDRESS: `127.0.0.1:${port}`,
      JAMJAR_PUBLIC_URL: address,
      JAMJAR_SANDBOX_KEY: randomBytes(32).toString("hex"),
      JAMJAR_FILTER_KEY: randomBytes(32).toString("hex"),
      JAMJAR_TEST_DATABASE: join(folder, "jamjar.db"),
      JAMJAR_TEST_SANDBOX: standIn.address,
      JAMJAR_TEST_WEB: standIn.address,
      JAMJAR_MASTER_KEY: randomBytes(32).toString("hex"),
    },
  });
  let log = "";
  const listening = new Promise<void>((resolve, reject) => {
    const hear = (piece: Buffer) => {
      log += piece.toString();
      if (log.includes("jamjar-core listening")) {
        resolve();
      }
    };
    core.stdout.on("data", hear);
    core.stderr.on("data", hear);
    core.on("error", reject);
    core.on("exit", () =>
      reject(new Error(`The core stopped while starting.\n${log}`)),
    );
  });
  await listening;
  return {
    address,
    async stop() {
      if (core.exitCode === null) {
        const exited = once(core, "exit");
        core.kill("SIGTERM");
        await exited;
      }
      rmSync(folder, { recursive: true });
    },
  };
}

export const test = base.extend<{
  standIn: StandIn;
  checked: boolean;
  twoProviders: boolean;
  coreHost: string;
  coreAddress: string;
  complaints: string[];
}>({
  // oxlint-disable-next-line no-empty-pattern
  standIn: async ({}, provide) => {
    const standIn = await startStandIn();
    await provide(standIn);
    await standIn.stop();
  },
  checked: [true, { option: true }],
  twoProviders: [false, { option: true }],
  coreHost: ["127.0.0.1", { option: true }],
  coreAddress: async ({ standIn, coreHost }, provide) => {
    const core = await startCore(standIn, coreHost);
    await provide(core.address);
    await core.stop();
  },
  baseURL: async ({ coreAddress }, provide) => provide(coreAddress),
  complaints: async ({ page }, provide) => {
    const complaints: string[] = [];
    page.on("console", (message) => {
      if (message.type() === "error" || message.type() === "warning") {
        complaints.push(message.text());
      }
    });
    page.on("pageerror", (error) => complaints.push(error.message));
    await provide(complaints);
  },
});

export const signedInTest = test.extend({
  page: async ({ page, standIn, checked, twoProviders }, provide) => {
    await page.request.put("/api/password", {
      data: { new_password: "a few words in a row" },
    });
    for (const provider of twoProviders ? ["vllm", "ollama"] : ["vllm"]) {
      await page.request.put(`/api/providers/${provider}`, {
        data: { value: standIn.address },
      });
    }
    await page.request.put("/api/settings", {
      data: {
        default_model: "vllm/test-model",
        owner_name: "Sam",
        ...(checked ? { classifier_model: `vllm/${checkerModel}` } : {}),
      },
    });
    await provide(page);
  },
});

export const chatAddress =
  /\/chats\/[\da-f]{8}-[\da-f]{4}-7[\da-f]{3}-[89ab][\da-f]{3}-[\da-f]{12}$/;

export async function startChat(page: Page, message: string): Promise<string> {
  const answer = await page.request.post("/api/jobs", { data: { message } });
  const { job } = (await answer.json()) as { job: { id: string } };
  return `/chats/${job.id}`;
}

export async function openModel(page: Page, use: string) {
  await page
    .getByRole("main")
    .getByRole("button", { name: new RegExp(`^${use}: `) })
    .click();
  return page.getByRole("dialog", { name: use });
}

export const internetPicker = (page: Page) =>
  page.getByRole("button", { name: /Internet for commands/ });

export async function pickInternet(page: Page, level: string) {
  await internetPicker(page).click();
  await page.getByRole("option", { name: level }).click();
  await expect(internetPicker(page)).toContainText(level);
}

export async function openSteps(page: Page) {
  await page
    .getByRole("button", { name: /\d steps?/, expanded: false })
    .click();
}

export async function expectAccessible(
  page: Page,
  { searching = false }: { searching?: boolean } = {},
) {
  const found = await new AxeBuilder({ page })
    .disableRules(searching ? ["aria-hidden-focus"] : [])
    .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa", "wcag22aa"])
    .analyze();
  expect(found.violations).toEqual([]);
}

export async function expectReadyToType(field: Locator) {
  await expect(field).toBeEnabled();
  await field.click();
  await expect(field).toBeFocused();
  await field.evaluate(
    () =>
      new Promise((resolve) =>
        requestAnimationFrame(() => requestAnimationFrame(resolve)),
      ),
  );
}

export async function expectNoSidewaysScroll(page: Page) {
  const overflow = await page.evaluate(
    () =>
      document.documentElement.scrollWidth -
      document.documentElement.clientWidth,
  );
  expect(overflow).toBeLessThanOrEqual(0);
}

export async function expectPageStaysPut(page: Page) {
  const overflow = await page.evaluate(
    () =>
      document.documentElement.scrollHeight -
      document.documentElement.clientHeight,
  );
  expect(overflow).toBeLessThanOrEqual(0);
}

export { expect };
