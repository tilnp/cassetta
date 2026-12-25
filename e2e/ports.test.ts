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

// Another gate run (or anything else) holds the old fixed ports: a run picks other ports, all free.
test("without the E2E_*PORT variables, free ports are picked and kept in the environment", async () => {
  const held = await Promise.all([hold(18080), hold(18081)]);
  try {
    const env: NodeJS.ProcessEnv = {};
    const { port, lbPort, caaPort, emptyPort } = e2ePorts(env);
    assert.equal(new Set([port, lbPort, caaPort, emptyPort]).size, 4);
    for (const p of [port, lbPort, caaPort, emptyPort]) {
      assert.match(p, /^[1-9][0-9]*$/);
      assert.ok(!["18080", "18081"].includes(p), `picked a held port: ${p}`);
      await close(await listen(Number(p))); // free
    }
    // Playwright's workers load the config again with the environment they inherit: they get the same ports.
    assert.deepEqual(
      [env["E2E_PORT"], env["E2E_LB_PORT"], env["E2E_CAA_PORT"], env["E2E_EMPTY_PORT"]],
      [port, lbPort, caaPort, emptyPort],
    );
    assert.deepEqual(e2ePorts(env), { port, lbPort, caaPort, emptyPort });
  } finally {
    await Promise.all(held.map((s) => s && close(s)));
  }
});

test("set ports are kept", () => {
  const set = {
    E2E_PORT: "18090",
    E2E_LB_PORT: "18091",
    E2E_CAA_PORT: "18092",
    E2E_EMPTY_PORT: "18093",
  };
  const env: NodeJS.ProcessEnv = { ...set };
  assert.deepEqual(e2ePorts(env), {
    port: "18090",
    lbPort: "18091",
    caaPort: "18092",
    emptyPort: "18093",
  });
  assert.deepEqual(env, set);
});

test("one set port is kept, the others picked and different", () => {
  for (const [name, key] of [
    ["E2E_PORT", "port"],
    ["E2E_LB_PORT", "lbPort"],
    ["E2E_CAA_PORT", "caaPort"],
    ["E2E_EMPTY_PORT", "emptyPort"],
  ] as const) {
    const ports = e2ePorts({ [name]: "18090" });
    assert.equal(ports[key], "18090");
    assert.equal(new Set(Object.values(ports)).size, 4);
  }
});

test("an empty value counts as unset", () => {
  const ports = e2ePorts({ E2E_PORT: "", E2E_LB_PORT: "", E2E_CAA_PORT: "", E2E_EMPTY_PORT: "" });
  for (const p of Object.values(ports)) assert.match(p, /^[1-9][0-9]*$/);
});
