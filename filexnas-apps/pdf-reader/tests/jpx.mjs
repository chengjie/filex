if (!process.env.PDF_TEST_STATE || !process.env.PDF_TEST_OUTPUT)
  throw Error("PDF_TEST_STATE and PDF_TEST_OUTPUT required");
import { chromium, webkit, expect } from "@playwright/test";
import fs from "node:fs";
const engine = process.argv[2] || "chromium",
  b = await { chromium, webkit }[engine].launch({ headless: true });
try {
  const c = await b.newContext({
    storageState: process.env.PDF_TEST_STATE,
    baseURL: "http://127.0.0.1:18085",
  });
  const up = await c.request.post("/api/files/manager?action=upload", {
    multipart: {
      path: "Team://",
      "file[]": {
        name: "jpx.pdf",
        mimeType: "application/pdf",
        buffer: fs.readFileSync(process.env.PDF_TEST_OUTPUT + "/jpx.pdf"),
      },
    },
  });
  expect(up.ok()).toBe(true);
  const p = await c.newPage(),
    errors = [],
    wasm = [];
  p.on("console", (m) => {
    if (m.type() === "error") errors.push(m.text());
  });
  p.on("response", (r) => {
    if (r.url().endsWith("openjpeg.wasm")) wasm.push(r.status());
  });
  await p.goto(
    "/drive/files/edit?path=Team%3A%2F%2Fjpx.pdf&type=pdf&mode=view&app=filexnas-pdf-reader%2Freader",
  );
  const f = p.frameLocator("iframe").first();
  await expect(f.locator("#total")).toHaveText("/ 1");
  await expect
    .poll(() =>
      f
        .locator("#viewer canvas")
        .first()
        .evaluate((c) => {
          const d = c
            .getContext("2d")
            .getImageData(0, 0, c.width, c.height).data;
          let n = 0;
          for (let i = 0; i < d.length; i += 4)
            if (d[i] > 150 && d[i + 1] < 120 && d[i + 2] < 150) n++;
          return n;
        }),
    )
    .toBeGreaterThan(10000);
  expect(wasm).toEqual([200]);
  expect(errors).toEqual([]);
  await p.screenshot({
    path: process.env.PDF_TEST_OUTPUT + "/" + engine + "-jpx.png",
  });
  console.log(
    engine +
      ": JPEG2000 decoded through bundled OpenJPEG WASM; rendered colored pixels and zero errors.",
  );
} finally {
  await b.close();
}
