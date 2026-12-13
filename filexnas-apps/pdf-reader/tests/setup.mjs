import { request } from "@playwright/test";
import fs from "node:fs";
const dir = process.env.PDF_TEST_OUTPUT + "/",
  runtime = process.env.PDF_TEST_RUNTIME;
if (!process.env.PDF_TEST_OUTPUT || !runtime || !process.env.PDF_TEST_STATE)
  throw Error("PDF_TEST_OUTPUT, PDF_TEST_RUNTIME, PDF_TEST_STATE required");
const c = JSON.parse(fs.readFileSync(runtime + "/credentials.json"));
const api = await request.newContext({ baseURL: "http://127.0.0.1:18085" });
async function ok(r, label) {
  if (!r.ok())
    throw Error(
      label + " " + r.status() + " " + (await r.text()).slice(0, 600),
    );
  return r;
}
await ok(
  await api.post("/api/auth/login", {
    data: { email: c.email, password: c.password },
  }),
  "login",
);
if (process.env.PDF_TEST_LANGUAGE_MANIFEST) {
  const lang = await api.post("/api/admin/app-plugins", {
    multipart: {
      manifest: {
        name: "filex-app.json",
        mimeType: "application/json",
        buffer: fs.readFileSync(process.env.PDF_TEST_LANGUAGE_MANIFEST),
      },
    },
  });
  if (lang.status() !== 409) await ok(lang, "language");
}
await ok(
  await api.patch("/api/auth/profile", { data: { locale: "en" } }),
  "reset locale",
);
await ok(
  await api.put("/api/me/prefs?surface=web", {
    data: { prefs: { theme: "light", locale: "en" } },
  }),
  "reset prefs",
);
const release = new URL("../release/", import.meta.url).pathname;
const existing = (
  await (await api.get("/api/admin/app-plugins")).json()
).plugins.find((x) => x.name === "filexnas-pdf-reader");
const multipart = {
  manifest: {
    name: "filex-app.json",
    mimeType: "application/json",
    buffer: fs.readFileSync(release + "filex-app.json"),
  },
  ui: {
    name: "ui.zip",
    mimeType: "application/zip",
    buffer: fs.readFileSync(release + "ui.zip"),
  },
  grant: JSON.stringify({
    permissions: [
      "files:read",
      "ui",
      "ui-viewer:.pdf",
      "ui:package-fetch",
      "ui:wasm-eval",
    ],
  }),
};
await ok(
  await api.post(
    "/api/admin/app-plugins" + (existing ? "/" + existing.id + "/upgrade" : ""),
    { multipart },
  ),
  "install",
);
for (const name of [
  "sample.pdf",
  "encrypted.pdf",
  "damaged.pdf",
  "long.pdf",
  "jpx.pdf",
])
  await ok(
    await api.post("/api/files/manager?action=upload", {
      multipart: {
        path: "Team://",
        "file[]": {
          name,
          mimeType: "application/pdf",
          buffer: fs.readFileSync(dir + name),
        },
      },
    }),
    "upload " + name,
  );
fs.copyFileSync(dir + "oversize.pdf", runtime + "/storage/oversize.pdf");
await api.storageState({ path: process.env.PDF_TEST_STATE });
await api.dispose();
console.log("Installed PDF Reader and isolated PDF fixtures.");
