import { defineConfig, devices } from "@playwright/test";

// `make docker-test` (scripts/docker-test.sh) runs this against the image it built: a container started on an empty
// /data, its address in CASSETTA_DOCKER_URL. No fake ListenBrainz: the smoke never syncs.
const baseURL = process.env["CASSETTA_DOCKER_URL"];
if (!baseURL) throw new Error("CASSETTA_DOCKER_URL is not set: run make docker-test");

export default defineConfig({
  testDir: "docker",
  forbidOnly: true,
  retries: 0,
  workers: 1,
  reporter: [["list"]],
  use: { ...devices["Desktop Chrome"], baseURL, trace: "retain-on-failure" },
});
