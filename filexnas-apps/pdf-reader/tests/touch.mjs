if (!process.env.PDF_TEST_STATE) throw Error("PDF_TEST_STATE required");
import { chromium, webkit, expect } from "@playwright/test";
const kind = process.argv[2] || "chromium",
  b = await { chromium, webkit }[kind].launch({ headless: true });
try {
  const c = await b.newContext({
    storageState: process.env.PDF_TEST_STATE,
    viewport: { width: 390, height: 844 },
    isMobile: true,
    hasTouch: true,
  });
  const p = await c.newPage();
  await p.goto(
    "http://127.0.0.1:18085/drive/files/edit?path=Team%3A%2F%2Fsample.pdf&type=pdf&mode=view&app=filexnas-pdf-reader%2Freader",
  );
  const f = p.frameLocator("iframe").first();
  await expect(f.locator("#total")).toHaveText("/ 8");
  await f.getByRole("button", { name: "Next", exact: true }).tap();
  await expect(f.locator("#page")).toHaveValue("2");
  await f.getByRole("button", { name: "Contents", exact: true }).tap();
  await f.getByRole("button", { name: "Chapter 7", exact: true }).tap();
  await expect(f.locator("#page")).toHaveValue("7");
  await expect(f.locator("#sidebar")).toBeHidden();
  await expect
    .poll(() => f.locator("body").evaluate((el) => el.scrollWidth))
    .toBeLessThanOrEqual(390);
  console.log(
    kind +
      ": mobile touch emulation pagination/outline and sidebar close passed.",
  );
} finally {
  await b.close();
}
