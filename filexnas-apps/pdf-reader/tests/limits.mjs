// Mutates only an isolated localhost test instance with a Team storage.
if (!process.env.PDF_TEST_STATE || !process.env.PDF_TEST_OUTPUT)
  throw Error("PDF_TEST_STATE and PDF_TEST_OUTPUT required");
import { chromium, expect } from "@playwright/test";
const browser = await chromium.launch({ headless: true });
try {
  const c = await browser.newContext({
    storageState: process.env.PDF_TEST_STATE,
  });
  const p = await c.newPage();
  const base = "http://127.0.0.1:18085",
    url =
      base +
      "/drive/files/edit?path=Team%3A%2F%2Fsample.pdf&type=pdf&mode=view&app=filexnas-pdf-reader%2Freader";
  let mode = "large",
    release;
  await p.route(
    "**/api/files/plugins/ui/filexnas-pdf-reader/reader/read?*",
    async (route) => {
      if (mode === "large") {
        const response = await route.fetch();
        const original = await response.body();
        await route.fulfill({
          response,
          body: Buffer.concat([original, Buffer.alloc(16 * 1024 * 1024, 32)]),
        });
      } else if (mode === "tooLarge") {
        await route.continue();
      } else if (mode === "denied") {
        await route.fulfill({
          status: 403,
          contentType: "application/json",
          body: '{"error":"forbidden"}',
        });
      } else {
        await new Promise((r) => (release = r));
        await route.abort();
      }
    },
  );
  await p.goto(url);
  let f = p.frameLocator("iframe").first();
  await expect(f.locator("#total")).toHaveText("/ 8", { timeout: 20000 });
  expect(p.workers().length).toBe(1);
  await p.goto("about:blank");
  await expect.poll(() => p.workers().length).toBe(0);
  console.log("PASS 16 MiB bridge response and worker disposal on close");
  mode = "tooLarge";
  await p.goto(url.replace("sample.pdf", "oversize.pdf"));
  await expect(f.locator("#message")).toContainText("128 MiB", {
    timeout: 20000,
  });
  expect(p.workers().length).toBe(0);
  console.log("PASS actual 129 MiB file refused before PDF parsing");
  mode = "denied";
  await p.goto(url);
  await expect(f.locator("#message")).toContainText("Unable to open");
  console.log("PASS bridge 403 error state");
  mode = "pending";
  await p.goto(url);
  await expect(f.locator("#cancel")).toBeVisible();
  await f.locator("#cancel").click();
  await expect(f.locator("#message")).toContainText("Opening cancelled");
  release?.();
  await expect.poll(() => p.workers().length).toBe(0);
  console.log("PASS cancellation while host read is pending");
} finally {
  await browser.close();
}
