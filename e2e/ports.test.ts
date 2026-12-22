import assert from "node:assert/strict";
import { createServer, type Server } from "node:net";
import { test } from "node:test";

import { e2ePorts } from "./ports.ts";

function listen(port: number): Promise<Server> {
  return new Promise((resolve, reject) => {
    const s = createServer();
    s.once("error", reject);
    s.listen(port, "127.0.0.1", () => resolve(s));
  });
}

// hold listens on a port unless another process already holds it.
async function hold(port: number): Promise<Server | null> {
  try {
    return await listen(port);
  } catch (err) {
    if ((err as NodeJS.ErrnoException).code === "EADDRINUSE") return null;
    throw err;
  }
}

function close(s: Server): Promise<void> {
  return new Promise((resolve) => s.close(() => resolve()));
}

// Another gate run (or anything else) holds the old fixed ports: a run picks two other ports, both free.
test("without E2E_PORT and E2E_LB_PORT, two free ports are picked and kept in the environment", async () => {
  const held = await Promise.all([hold(18080), hold(18081)]);
  try {
    const env: NodeJS.ProcessEnv = {};
    const { port, lbPort } = e2ePorts(env);
    assert.notEqual(port, lbPort);
    for (const p of [port, lbPort]) {
      assert.match(p, /^[1-9][0-9]*$/);
      assert.ok(!["18080", "18081"].includes(p), `picked a held port: ${p}`);
      await close(await listen(Number(p))); // free
    }
    // Playwright's workers load the config again with the environment they inherit: they get the same ports.
    assert.deepEqual([env["E2E_PORT"], env["E2E_LB_PORT"]], [port, lbPort]);
    assert.deepEqual(e2ePorts(env), { port, lbPort });
  } finally {
    await Promise.all(held.map((s) => s && close(s)));
  }
});

test("set ports are kept", () => {
  const env: NodeJS.ProcessEnv = { E2E_PORT: "18090", E2E_LB_PORT: "18091" };
  assert.deepEqual(e2ePorts(env), { port: "18090", lbPort: "18091" });
  assert.deepEqual(env, { E2E_PORT: "18090", E2E_LB_PORT: "18091" });
});

test("one set port is kept, the other picked and different", () => {
  for (const name of ["E2E_PORT", "E2E_LB_PORT"]) {
    const env: NodeJS.ProcessEnv = { [name]: "18090" };
    const { port, lbPort } = e2ePorts(env);
    assert.equal(name === "E2E_PORT" ? port : lbPort, "18090");
    assert.notEqual(port, lbPort);
  }
});

test("an empty value counts as unset", () => {
  const { port, lbPort } = e2ePorts({ E2E_PORT: "", E2E_LB_PORT: "" });
  assert.match(port, /^[1-9][0-9]*$/);
  assert.match(lbPort, /^[1-9][0-9]*$/);
});
