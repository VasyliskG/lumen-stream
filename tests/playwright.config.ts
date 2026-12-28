import { defineConfig, devices } from '@playwright/test';

/** The stack of scripts/stack.sh. */
const site = 'http://localhost:3100';
const browserPort = 3190;
// The version is the same as in package.json.
const browserImage = 'mcr.microsoft.com/playwright:v1.66.1-noble';

export default defineConfig({
  outputDir: 'test-results',
  // A conversion on a busy machine takes most of it.
  timeout: 240_000,
  expect: { timeout: 15_000 },
  forbidOnly: Boolean(process.env.CI),
  // A repeated test would hide a random failure.
  retries: 0,
  workers: 2,
  fullyParallel: true,
  reporter: process.env.CI ? [['list'], ['github']] : 'list',
  // The browser comes from Docker with all its libraries, the same one everywhere.
  webServer: {
    command:
      `docker run --rm --init --name lumen-tests-browser --network host --ipc host --user ${process.getuid?.()}` +
      ` -e HOME=/tmp -v "${import.meta.dirname}:/tests:ro" -w /tests ${browserImage}` +
      ` node_modules/.bin/playwright run-server --host 127.0.0.1 --port ${browserPort}`,
    port: browserPort,
    timeout: 300_000, // the first start downloads the image
    gracefulShutdown: { signal: 'SIGINT', timeout: 10_000 },
  },
  use: {
    connectOptions: { wsEndpoint: `ws://127.0.0.1:${browserPort}/` },
    ...devices['Desktop Chrome'],
    baseURL: site,
    locale: 'uk-UA',
    trace: 'retain-on-failure',
  },
  projects: [
    { name: 'e2e', testDir: 'e2e', testIgnore: 'models.spec.ts' },
    { name: 'models', testDir: 'e2e', testMatch: 'models.spec.ts' },
    { name: 'pages-data', testDir: 'pages', testMatch: 'data.setup.ts' },
    { name: 'pages', testDir: 'pages', dependencies: ['pages-data'] },
    { name: 'load', testDir: 'load', workers: 1 },
  ],
});
