// Run only against an isolated Filex instance populated with tests/fixtures.py.
import { chromium, webkit, expect } from "@playwright/test";
import { mkdir } from "node:fs/promises";
const engine = process.argv[2] || "chromium",
  base = process.env.PDF_TEST_URL || "http://127.0.0.1:18085";
if (new URL(base).hostname !== "127.0.0.1")
  throw Error("Local isolated host required");
const state = process.env.PDF_TEST_STATE;
if (!state) throw Error("PDF_TEST_STATE required");
const out = process.env.PDF_TEST_OUTPUT;
if (!out) throw Error("PDF_TEST_OUTPUT required");
await mkdir(out, { recursive: true });
const browser = await { chromium, webkit }[engine].launch({ headless: true });
const errors = [],
  blocked = [];
try {
  const context = await browser.newContext({
    storageState: state,
    viewport: { width: 1280, height: 900 },
  });
  await context.addInitScript(() => {
    if (window === top)
      localStorage.setItem("filex.installPrompt.dismissed", "1");
  });
  const page = await context.newPage();
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("console", (m) => {
    if (m.type() === "error") errors.push(m.text());
  });
  page.on("requestfailed", (r) => {
    if (r.url().includes("_appui")) blocked.push(r.url());
  });
  async function open(name) {
    await page.goto(
      `${base}/drive/files/edit?path=${encodeURIComponent("Team://" + name)}&type=pdf&mode=view&app=filexnas-pdf-reader%2Freader`,
    );
    return page.frameLocator("iframe").first();
  }
  let f = await open("sample.pdf");
  await expect(f.locator("#total")).toHaveText("/ 8");
  await expect(f.locator(".page").first().locator("canvas")).toBeVisible();
  await expect(f.locator(".textLayer").first()).toContainText("中文阅读验证");
  await f.getByRole("button", { name: "Next", exact: true }).click();
  await expect(f.locator("#page")).toHaveValue("2");
  await f.locator("#page").fill("5");
  await f.locator("#page").press("Enter");
  await f.locator("#zoom").focus();
  await expect(f.locator("#page")).toHaveValue("5");
  await f.locator("#zoom").selectOption("1");
  await f.getByRole("button", { name: "Rotate", exact: true }).click();
  await expect
    .poll(() =>
      f
        .locator(".page")
        .first()
        .evaluate(
          (el) =>
            el.getBoundingClientRect().width >
            el.getBoundingClientRect().height,
        ),
    )
    .toBe(true);
  await f.getByRole("button", { name: "Rotate", exact: true }).click();
  await f.getByRole("button", { name: "Rotate", exact: true }).click();
  await f.getByRole("button", { name: "Rotate", exact: true }).click();
  await f.locator("#page").fill("1");
  await f.locator("#page").press("Tab");
  await f.getByRole("button", { name: "Single page", exact: true }).click();
  await expect(
    f.getByRole("button", { name: "Continuous", exact: true }),
  ).toBeVisible();
  await f.getByRole("button", { name: "Continuous", exact: true }).click();
  await f.locator("#query").fill("中文");
  await f.locator("#query").press("Enter");
  await expect(f.locator("#matches")).toHaveText("1 / 8");
  await f.getByRole("button", { name: "Find next", exact: true }).click();
  await expect(f.locator("#matches")).toHaveText("2 / 8");
  await f.getByRole("button", { name: "Previous match", exact: true }).click();
  await expect(f.locator("#matches")).toHaveText("1 / 8");
  await f.locator("#query").fill("nonexistent-string");
  await f.locator("#query").press("Enter");
  await expect(f.locator("#matches")).toHaveText("0 / 0");
  await f.locator("#query").fill("");
  await f.getByRole("button", { name: "Contents", exact: true }).click();
  await f.getByRole("button", { name: "Chapter 7", exact: true }).click();
  await expect(f.locator("#page")).toHaveValue("7");
  await f.getByRole("button", { name: "Thumbnails", exact: true }).click();
  await expect(f.locator("#thumbs canvas").first()).toBeVisible();
  await f.getByRole("button", { name: "Page 1", exact: true }).click();
  await expect(f.locator("#page")).toHaveValue("1");
  await f.getByRole("button", { name: "Contents", exact: true }).click();
  await f.locator("#zoom").selectOption("page-width");
  await page.screenshot({ path: `${out}/${engine}-desktop.png` });
  const first = f
    .locator(".textLayer")
    .first()
    .locator("span")
    .filter({ hasText: "Independent PDF reader acceptance document." })
    .first();
  await expect(first).toBeVisible();
  const box = await first.boundingBox();
  await page.mouse.move(box.x + 2, box.y + box.height / 2);
  await page.mouse.down();
  await page.mouse.move(box.x + box.width - 2, box.y + box.height / 2, {
    steps: 12,
  });
  await page.mouse.up();
  const selection = await first.evaluate(() => getSelection().toString());
  expect(selection.length).toBeGreaterThan(10);
  await f.locator("#viewerContainer").hover();
  await page.mouse.wheel(0, 1800);
  await expect.poll(() => f.locator("#page").inputValue()).not.toBe("1");
  await page.setViewportSize({ width: 390, height: 844 });
  await f.locator("#zoom").selectOption("page-width");
  await expect
    .poll(() => f.locator("body").evaluate((el) => el.scrollWidth))
    .toBeLessThanOrEqual(390);
  await page.screenshot({ path: `${out}/${engine}-mobile.png` });
  f = await open("encrypted.pdf");
  await expect(f.locator("#passwordDialog")).toBeVisible();
  await f.locator("#password").fill("incorrect");
  await f.getByRole("button", { name: "Unlock", exact: true }).click();
  await expect(f.locator("#passwordLabel")).toHaveText(
    "Incorrect password. Try again.",
  );
  await f.locator("#password").fill("test-password");
  await f.getByRole("button", { name: "Unlock", exact: true }).click();
  await expect(f.locator("#total")).toHaveText("/ 8");
  f = await open("encrypted.pdf");
  await expect(f.locator("#passwordDialog")).toBeVisible();
  await f.locator("#passwordCancel").click();
  await expect(f.locator("#message")).toHaveText(
    "Opening cancelled. Reopen the file to try again.",
  );
  await expect(f.locator("#passwordDialog")).not.toBeVisible();
  f = await open("damaged.pdf");
  await expect(f.locator("#message")).toContainText("Unable to open this PDF");
  await expect(f.locator("#cancel")).not.toBeVisible();
  expect(errors).toEqual([]);
  expect(blocked).toEqual([]);
  console.log(
    `${engine}: render, CJK text, pagination, zoom, rotation, modes, search next/previous/none, outline, thumbnails, real selection, wheel, mobile, encrypted wrong/correct/cancel, damaged PDF passed; no page errors or blocked resources`,
  );
} finally {
  await browser.close();
}
