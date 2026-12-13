// Mutates only an isolated localhost test instance with a Team storage.
if (!process.env.PDF_TEST_STATE || !process.env.PDF_TEST_OUTPUT)
  throw Error("PDF_TEST_STATE and PDF_TEST_OUTPUT required");
import { chromium, expect } from "@playwright/test";
import fs from "node:fs";
const b = await chromium.launch({ headless: true });
try {
  const c = await b.newContext({
    storageState: process.env.PDF_TEST_STATE,
    baseURL: "http://127.0.0.1:18085",
  });
  const up = await c.request.post("/api/files/manager?action=upload", {
    multipart: {
      path: "Team://",
      "file[]": {
        name: "long.pdf",
        mimeType: "application/pdf",
        buffer: fs.readFileSync(process.env.PDF_TEST_OUTPUT + "/long.pdf"),
      },
    },
  });
  expect(up.ok()).toBe(true);
  const p = await c.newPage();
  await p.goto(
    "/drive/files/edit?path=Team%3A%2F%2Flong.pdf&type=pdf&mode=view&app=filexnas-pdf-reader%2Freader",
  );
  const f = p.frameLocator("iframe").first();
  await expect(f.locator("#total")).toHaveText("/ 256");
  await f.locator("#sidebarToggle").click();
  await f.locator("#thumbTab").click();
  await expect(f.locator("#thumbs canvas").first()).toBeVisible();
  await f
    .getByRole("button", { name: "Page 256", exact: true })
    .scrollIntoViewIfNeeded();
  await expect(
    f.getByRole("button", { name: "Page 256", exact: true }).locator("canvas"),
  ).toBeVisible();
  expect(await f.locator("#thumbs canvas").count()).toBeLessThan(12);
  await f.getByRole("button", { name: "Page 256", exact: true }).click();
  await expect(f.locator("#page")).toHaveValue("256");
  await expect(f.locator('.page[data-page-number="256"] canvas')).toBeVisible();
  expect(await f.locator("#viewer canvas").count()).toBeLessThan(12);
  await p.goto("about:blank");
  await expect.poll(() => p.workers().length).toBe(0);
  console.log(
    "PASS 256 pages, last thumbnail/page, fewer than 12 retained canvases per viewer/sidebar, worker released.",
  );
} finally {
  await b.close();
}
