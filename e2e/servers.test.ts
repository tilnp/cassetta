import assert from "node:assert/strict";
import { execFileSync, spawn } from "node:child_process";
import { once } from "node:events";
import { existsSync, mkdtempSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { setTimeout as sleep } from "node:timers/promises";

import { e2ePorts } from "./ports.ts";

// serverGroups gives the process groups of the servers a runner started: Playwright makes each server's shell the leader
// of its own.
function serverGroups(runner: number): number[] {
  return execFileSync("ps", ["-A", "-o", "pid=,ppid=,args="], { encoding: "utf8" })
    .split("\n")
    .map((line) => /^\s*(\d+)\s+(\d+)\s+(.*)$/.exec(line))
    .filter((m) => Number(m?.[2]) === runner && m?.[3]?.includes("cassetta-e2e "))
    .map((m) => Number(m?.[1]));
}

function groupExists(pgid: number): boolean {
  try {
    process.kill(-pgid, 0);
    return true;
  } catch (err) {
    if ((err as NodeJS.ErrnoException).code === "ESRCH") return false;
    throw err;
  }
}

async function ready(url: string): Promise<boolean> {
  try {
    return (await fetch(url, { signal: AbortSignal.timeout(1_000) })).ok;
  } catch {
    return false; // not listening yet
  }
}

// waitFor polls until the condition holds and gives false when it doesn't in time.
async function waitFor(ms: number, condition: () => boolean | Promise<boolean>): Promise<boolean> {
  for (const end = Date.now() + ms; !(await condition()); await sleep(50))
    if (Date.now() > end) return false;
  return true;
}

// #132: a runner ended from outside (`timeout`, the pre-push hook, a closed terminal) runs no teardown, and its servers
// have process groups of their own, so they ran on until the machine restarted. The real config and suite, killed as soon as
// the app's server, the last of the four, is ready.
for (const signal of ["SIGKILL", "SIGTERM"] as const) {
  test(`the servers end when the Playwright runner is ended by ${signal}`, async () => {
    assert.ok(existsSync(join(import.meta.dirname, "../bin/cassetta-e2e")), "run make e2e-bin");
    const dir = mkdtempSync(join(tmpdir(), "cassetta-e2e-killed-"));
    const env: NodeJS.ProcessEnv = { ...process.env, E2E_BROWSER: "chromium", E2E_DATA_DIR: dir };
    for (const name of ["E2E_PORT", "E2E_LB_PORT", "E2E_CAA_PORT", "E2E_EMPTY_PORT"])
      delete env[name];
    const { port } = e2ePorts(env);
    // The runner itself, not npx, which would be another process between.
    const cli = join(import.meta.dirname, "node_modules/@playwright/test/cli.js");
    const args = [cli, "test", "--reporter=line", `--output=${join(dir, "results")}`];
    const runner = spawn(process.execPath, args, {
      cwd: import.meta.dirname,
      env,
      stdio: ["ignore", "pipe", "pipe"],
    });
    let output = "";
    for (const stream of [runner.stdout, runner.stderr])
      stream.setEncoding("utf8").on("data", (data: string) => (output += data));
    const exited = once(runner, "exit");
    let groups: number[] = [];
    try {
      const up = await waitFor(30_000, () => ready(`http://127.0.0.1:${port}/readyz`));
      assert.ok(up, `the app's server didn't start:\n${output}`);
      groups = serverGroups(runner.pid ?? 0);
      assert.equal(groups.length, 4, `the runner's servers:\n${output}`);

      runner.kill(signal);
      assert.deepEqual(await exited, [null, signal]);
      await waitFor(5_000, () => !groups.some(groupExists));
      assert.deepEqual(groups.filter(groupExists), [], "servers left running");
    } finally {
      runner.kill("SIGKILL");
      await exited;
      for (const pgid of groups.filter(groupExists)) process.kill(-pgid, "SIGKILL");
      for (const d of [dir, `${dir}.log`, `${dir}-empty`, `${dir}-empty.log`])
        // each server's data and log
        rmSync(d, { recursive: true, force: true, maxRetries: 5, retryDelay: 100 });
    }
  });
}
