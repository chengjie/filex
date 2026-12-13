// Browser regression: shared .fe styles must not clip this app's document.
// Run with node scripts/test-team-activity-scroll.mjs [webkit].
import fs from 'node:fs';
import { chromium, webkit, expect } from '../e2e/node_modules/@playwright/test/index.mjs';
const engine = process.argv.includes('webkit') ? webkit : chromium;
const css = ['packages/core/src/styles/variables.css', 'packages/core/src/styles/base.css', 'backend/filexnas-apps/team-activity/ui/style.css']
  .map(path => fs.readFileSync(new URL('../' + path, import.meta.url), 'utf8')).join('\n');
const browser = await engine.launch();
try {
  const page = await browser.newPage({ viewport: { width: 1100, height: 800 } });
  await page.setContent('<iframe title="Activity" sandbox="allow-scripts" style="width:100%;height:600px"></iframe>');
  const iframe = page.locator('iframe');
  await iframe.evaluate((el, css) => {
    el.srcdoc = `<html class="fe"><head><style>${css}</style></head><body><main id="app">${Array.from({length: 8}, (_, i) => `<article class="fx-activity" style="min-height:300px">Activity ${i + 1}</article>`).join('')}<div id="end">End</div></main></body></html>`;
  }, css);
  const frame = await (await iframe.elementHandle()).contentFrame();
  await expect(frame.locator('.fx-activity')).toHaveCount(8);
  await iframe.hover();
  await page.mouse.wheel(0, 650);
  await expect.poll(() => frame.evaluate(() => scrollY)).toBeGreaterThan(100);
  await expect(frame.locator('.fx-activity').nth(2)).toBeInViewport();
  await page.mouse.wheel(0, 10000);
  await expect(frame.locator('#end')).toBeInViewport();
  console.log(`${engine.name()}: real wheel reaches content below the fold and the end`);
} finally { await browser.close(); }
