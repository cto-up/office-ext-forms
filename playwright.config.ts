import { defineConfig, devices } from "@playwright/test";

const port = process.env.FORMS_TEST_PORT ?? "7119";

export default defineConfig({
  testDir: "test/browser",
  testMatch: "*.pw.ts",
  forbidOnly: !!process.env.CI,
  retries: process.env.CI ? 1 : 0,
  workers: 1,
  reporter: "list",
  use: {
    baseURL: `http://127.0.0.1:${port}`,
    contextOptions: { reducedMotion: "reduce" },
  },
  webServer: {
    command: "go test -count=1 -timeout=30m -run TestForTheBrowser .",
    url: `http://127.0.0.1:${port}/ready`,
    env: { FORMS_TEST_PORT: port },
    timeout: 120_000,
    gracefulShutdown: { signal: "SIGTERM", timeout: 5_000 },
  },
  projects: [
    { name: "chromium", use: { ...devices["Desktop Chrome"] } },
    { name: "webkit", use: { ...devices["Desktop Safari"] } },
  ],
});
