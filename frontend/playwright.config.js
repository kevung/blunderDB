import { defineConfig } from '@playwright/test';

// 5173 is a busy default — gammonGo and other Vite projects squat it, and a
// squatted port silently runs the whole suite against somebody else's app.
// BLUNDERDB_E2E_PORT moves both the dev server and the baseURL together.
const PORT = process.env.BLUNDERDB_E2E_PORT || '5173';

export default defineConfig({
    testDir: 'tests/e2e',
    globalSetup: './tests/e2e/global-setup.js',
    timeout: 10000,
    expect: { timeout: 2000 },
    // No retry anywhere: a retry turns an unstable test into a green one, and the suite is
    // checked stable by repeated runs instead (--repeat-each).
    retries: 0,
    // Unbounded parallelism on a shared CI runner makes timing-sensitive tests fail:
    // cap at 2 workers there. A dev machine
    // keeps Playwright's own default (CPU count / 2).
    workers: process.env.CI ? 2 : undefined,
    use: {
        browserName: 'chromium',
        viewport: { width: 1280, height: 800 },
        // Specs navigate with page.goto('/'), so pointing the whole suite at
        // another port is a matter of setting BLUNDERDB_E2E_PORT.
        baseURL: `http://localhost:${PORT}`
    },
    webServer: {
        command: `npm run dev -- --port ${PORT} --strictPort`,
        url: `http://localhost:${PORT}`,
        reuseExistingServer: !process.env.CI,
        timeout: 30000
    },
    // The JSON report is what scripts/check-e2e-flaky.mjs reads: a spec that
    // failed and then passed on retry is a real instability signal, not a free pass just because the job went green overall.
    reporter: [['list'], ['html', { open: 'never' }], ['json', { outputFile: 'playwright-report/results.json' }]]
});
