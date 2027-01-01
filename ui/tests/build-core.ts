import { spawnSync } from "node:child_process";
import { mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

const repository = join(import.meta.dirname, "..", "..");

function run(command: string, args: string[], folder: string) {
  const ran = spawnSync(command, args, { cwd: folder, stdio: "inherit" });
  if (ran.status !== 0) {
    throw new Error(`${command} ${args.join(" ")} failed.`);
  }
}

export default function buildCore() {
  const program = join(
    mkdtempSync(join(tmpdir(), "jamjar-core-")),
    "jamjar-core",
  );
  run("npm", ["run", "build"], join(repository, "ui"));
  run(
    "go",
    ["build", "-tags", "page pagetest", "-o", program, "./cmd/jamjar-core"],
    repository,
  );
  process.env.JAMJAR_TEST_CORE = program;
}
