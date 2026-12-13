// Mutates only an isolated localhost test instance with a Team storage.
if (!process.env.PDF_TEST_STATE || !process.env.PDF_TEST_OUTPUT)
  throw Error("PDF_TEST_STATE and PDF_TEST_OUTPUT required");
import { chromium, expect } from "@playwright/test";
import fs from "node:fs";
import { randomBytes } from "node:crypto";
const root = process.env.PDF_TEST_OUTPUT + "/",
  base = "http://127.0.0.1:18085";
const browser = await chromium.launch({ headless: true });
try {
  const admin = await browser.newContext({
    storageState: process.env.PDF_TEST_STATE,
    baseURL: base,
  });
  const api = admin.request;
  async function json(r, label) {
    if (!r.ok())
      throw Error(
        label + " " + r.status() + " " + (await r.text()).slice(0, 300),
      );
    return r.json();
  }
  await json(
    await api.put("/api/me/open-with/pdf", {
      data: { handler: "app:filexnas-pdf-reader/reader" },
    }),
    "default",
  );
  await json(
    await api.patch("/api/auth/profile", { data: { locale: "en" } }),
    "reset",
  );
  await json(
    await api.put("/api/me/prefs?surface=web", {
      data: { prefs: { theme: "light", locale: "en" } },
    }),
    "reset",
  );
  const p = await admin.newPage();
  await p.goto("/drive/explore");
  await p.getByTestId("sidenav-storage-Team").click();
  const row = p.getByText("sample.pdf", { exact: true }).first();
  await row.click({ button: "right" });
  await p.getByRole("menuitem", { name: /^Preview/ }).click();
  let f = p.frameLocator("iframe").first();
  await expect(f.locator("#total")).toHaveText("/ 8");
  console.log("PASS list Preview uses app");
  await p.goto("/drive/explore");
  await p.getByTestId("sidenav-storage-Team").click();
  await p.getByText("sample.pdf", { exact: true }).first().dblclick();
  await expect(p.frameLocator("iframe").first().locator("#total")).toHaveText(
    "/ 8",
  );
  console.log("PASS double-click uses inline app");
  await p.goto("/drive/explore");
  await p.getByTestId("sidenav-storage-Team").click();
  await p
    .getByText("sample.pdf", { exact: true })
    .first()
    .click({ button: "right" });
  const popup = admin.waitForEvent("page");
  await p.getByRole("menuitem", { name: /^Open$/ }).click();
  const tab = await popup;
  await tab.waitForLoadState();
  await expect(tab.frameLocator("iframe").first().locator("#total")).toHaveText(
    "/ 8",
  );
  console.log("PASS Open menu opens standalone app tab");
  await tab.close();
  await p.goto("about:blank");
  await json(
    await api.patch("/api/auth/profile", { data: { locale: "zh" } }),
    "locale",
  );
  await json(
    await api.put("/api/me/prefs?surface=web", {
      data: { prefs: { theme: "dark", locale: "zh" } },
    }),
    "theme",
  );
  await p.goto(
    "/drive/files/edit?path=Team%3A%2F%2Fsample.pdf&type=pdf&mode=view",
  );
  f = p.frameLocator("iframe").first();
  await expect(
    f.getByRole("button", { name: "旋转", exact: true }),
  ).toBeVisible();
  await expect(f.locator("html")).toHaveAttribute("data-theme", "dark");
  await expect(f.locator("#total")).toHaveText("/ 8");
  await p.screenshot({ path: root + "official-zh-dark.png" });
  console.log("PASS Chinese and host dark theme");
  await p.goto("about:blank");
  await json(
    await api.put("/api/me/prefs?surface=web", {
      data: { prefs: { theme: "light", locale: "zh" } },
    }),
    "theme",
  );
  await p.goto(
    "/drive/files/edit?path=Team%3A%2F%2Fsample.pdf&type=pdf&mode=view",
  );
  await expect(f.locator("html")).toHaveAttribute("data-theme", "light");
  await p.setViewportSize({ width: 390, height: 844 });
  await expect(f.locator("#total")).toHaveText("/ 8");
  await p.screenshot({ path: root + "official-zh-mobile.png" });
  console.log("PASS Chinese light mobile");
  await p.goto("about:blank");
  await json(
    await api.patch("/api/auth/profile", { data: { locale: "en" } }),
    "locale",
  );
  await json(
    await api.put("/api/me/prefs?surface=web", {
      data: { prefs: { theme: "light", locale: "en" } },
    }),
    "theme",
  );
  const save = await api.put(
    "/api/files/plugins/ui/filexnas-pdf-reader/reader/save?path=Team%3A%2F%2Fsample.pdf",
    {
      data: Buffer.from("forbidden"),
      headers: { "content-type": "application/pdf" },
    },
  );
  expect(save.status()).toBe(403);
  console.log("PASS files:write absent: backend refuses save");
  const share = await json(
    await api.post("/api/files/share", {
      data: {
        path: "Team://sample.pdf",
        password: false,
        expires_at: null,
        max_downloads: null,
      },
    }),
    "share",
  );
  const anon = await browser.newContext();
  const publicPage = await anon.newPage();
  await publicPage.goto(base + "/s/" + share.share.token);
  await expect(publicPage.getByText("Loading…", { exact: true })).toHaveCount(
    0,
  );
  console.log(
    "SHARE BODY",
    (await publicPage.locator("body").innerText()).slice(0, 1400),
  );
  console.log(
    "SHARE APP FRAMES",
    await publicPage.locator('iframe[src*="_appui"]').count(),
  );
  await publicPage.screenshot({ path: root + "share.png" });
  await anon.close();
  const password = randomBytes(24).toString("hex"),
    email = "pdf-viewer-" + Date.now() + "@local.test";
  const user = await json(
    await api.post("/api/admin/users", {
      data: { email, password, role: "user", locale: "en" },
    }),
    "user",
  );
  const storages = await json(await api.get("/api/admin/storages"), "storages"),
    st = storages.find((x) => x.name === "Team");
  await json(
    await api.patch("/api/admin/storages/" + st.id, {
      data: { ...st, rbac_enabled: true },
    }),
    "rbac",
  );
  const grant = await json(
    await api.post("/api/files/permissions", {
      data: { path: "Team://", user_id: user.id, level: "viewer" },
    }),
    "grant",
  );
  const reader = await browser.newContext({ baseURL: base });
  await json(
    await reader.request.post("/api/auth/login", { data: { email, password } }),
    "reader login",
  );
  const r = await reader.newPage();
  await r.goto(
    "/drive/files/edit?path=Team%3A%2F%2Fsample.pdf&type=pdf&mode=view&app=filexnas-pdf-reader%2Freader",
  );
  await expect(r.frameLocator("iframe").first().locator("#total")).toHaveText(
    "/ 8",
  );
  console.log("PASS read-only viewer opens app");
  const removed = await api.delete("/api/files/permissions/" + grant.id);
  expect(removed.ok()).toBe(true);
  const denied = await reader.request.get(
    "/api/files/plugins/ui/filexnas-pdf-reader/reader/read?path=Team%3A%2F%2Fsample.pdf",
  );
  expect(denied.status()).toBe(404);
  await r.reload();
  await expect(r.frameLocator("iframe").locator("#message")).toContainText(
    "Unable to open",
  );
  await expect(r.frameLocator("iframe").locator("#viewer canvas")).toHaveCount(
    0,
  );
  console.log("PASS revoked read returns 404 and reopen does not load PDF");
  await reader.close();
  await api.patch("/api/admin/storages/" + st.id, {
    data: { ...st, rbac_enabled: false },
  });
  await admin.close();
} finally {
  await browser.close();
}
