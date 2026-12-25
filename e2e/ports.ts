import { execFileSync } from "node:child_process";

// A child process listens on port 0 of the loopback n times at once, so the ports differ, prints them and closes
// them. It runs synchronously because the Playwright config is loaded synchronously.
const pickScript = `
const net = require("node:net");
const n = Number(process.argv[1]);
const servers = [];
let ready = 0;
for (let i = 0; i < n; i++) {
  const s = net.createServer();
  servers.push(s);
  s.listen(0, "127.0.0.1", () => {
    if (++ready < n) return;
    console.log(servers.map((t) => t.address().port).join(" "));
    for (const t of servers) t.close();
  });
}
`;

function freePorts(n: number): string[] {
  const out = execFileSync(process.execPath, ["-e", pickScript, String(n)], { encoding: "utf8" });
  return out.trim().split(" ");
}

// e2ePorts gives the ports of the app, the fake ListenBrainz, the fake Cover Art Archive and the app that stays empty until
// a backup is restored into it: E2E_PORT, E2E_LB_PORT, E2E_CAA_PORT and E2E_EMPTY_PORT when set, else free ports picked once and written back into env, so that Playwright's workers, which load the config again with the
// environment they inherit, use the same ones. Two gate runs on one machine (a `make check` next to the pre-push
// hook's) then don't collide. A port picked here could be taken by another process before the server binds it; the
// run then fails loudly, never passes wrongly.
export function e2ePorts(env: NodeJS.ProcessEnv): {
  port: string;
  lbPort: string;
  caaPort: string;
  emptyPort: string;
} {
  const names = ["E2E_PORT", "E2E_LB_PORT", "E2E_CAA_PORT", "E2E_EMPTY_PORT"] as const;
  const missing = names.filter((name) => !env[name]);
  if (missing.length > 0) {
    // As many more than needed as are set, so a picked port can always differ from a set one.
    const taken = names.map((name) => env[name]).filter(Boolean);
    const free = freePorts(names.length).filter((p) => !taken.includes(p));
    for (const [i, name] of missing.entries()) {
      env[name] = free[i];
    }
  }
  return {
    port: env["E2E_PORT"] ?? "",
    lbPort: env["E2E_LB_PORT"] ?? "",
    caaPort: env["E2E_CAA_PORT"] ?? "",
    emptyPort: env["E2E_EMPTY_PORT"] ?? "",
  };
}
