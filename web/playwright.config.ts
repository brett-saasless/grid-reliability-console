import { defineConfig } from "@playwright/test";

// Runs against the real single binary (built by `make build`) on a fresh data dir.
export default defineConfig({
  testDir: "e2e",
  timeout: 60_000,
  workers: 2,
  use: { baseURL: "http://localhost:18181", viewport: { width: 1360, height: 900 } },
  webServer: {
    command: "cd .. && rm -rf /tmp/gridrc-e2e && GRIDRC_DATA_DIR=/tmp/gridrc-e2e PORT=18181 ./bin/gridrc",
    url: "http://localhost:18181/healthz",
    reuseExistingServer: false,
    timeout: 60_000,
  },
});
