import { AxeBuilder } from "@axe-core/playwright";
import { test as base, expect, type Page } from "@playwright/test";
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

async function startCore(
  standIn: StandIn,
  checked: boolean,
  twoProviders: boolean,
) {
  const program = process.env.JAMJAR_TEST_CORE;
  if (!program) {
    throw new Error("The core was not built for these tests.");
  }
  const folder = mkdtempSync(join(tmpdir(), "jamjar-page-test-"));
  const port = await freePort();
  const address = `http://127.0.0.1:${port}`;
  const core = spawn(program, [], {
    env: {
      JAMJAR_LISTEN_ADDRESS: `127.0.0.1:${port}`,
      JAMJAR_PUBLIC_URL: address,
      JAMJAR_SANDBOX_KEY: randomBytes(32).toString("hex"),
      JAMJAR_TEST_DATABASE: join(folder, "jamjar.db"),
      JAMJAR_TEST_SANDBOX: standIn.address,
      JAMJAR_TEST_WEB: standIn.address,
      JAMJAR_CLASSIFIER_MODEL: checked ? `vllm/${checkerModel}` : "",
      VLLM_URL: standIn.address,
      OLLAMA_URL: twoProviders ? standIn.address : "",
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
  coreAddress: async ({ standIn, checked, twoProviders }, provide) => {
    const core = await startCore(standIn, checked, twoProviders);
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
  page: async ({ page }, provide) => {
    await page.request.put("/api/password", {
      data: { new_password: "a few words in a row" },
    });
    await page.request.put("/api/settings", {
      data: { default_model: "vllm/test-model" },
    });
    await provide(page);
  },
});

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

export async function expectNoSidewaysScroll(page: Page) {
  const overflow = await page.evaluate(
    () =>
      document.documentElement.scrollWidth -
      document.documentElement.clientWidth,
  );
  expect(overflow).toBeLessThanOrEqual(0);
}

export { expect };
