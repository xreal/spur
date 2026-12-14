import { defineConfig, devices } from '@playwright/test'

export default defineConfig({
  testDir: 'tests',
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  reporter: 'list',
  // Playwright's Chromium reports navigator.webdriver, which spur.js treats
  // as a bot. Tests that want a bot set it back explicitly.
  use: { ...devices['Desktop Chrome'], launchOptions: { args: ['--disable-blink-features=AutomationControlled'] } },
})
