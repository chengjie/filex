import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { createHash } from "node:crypto";
import { unzipSync, strFromU8 } from "fflate";
const release = new URL("../release/", import.meta.url);
test("install artifact pins the exact UI and has only read access", () => {
  const manifest = JSON.parse(readFileSync(new URL("filex-app.json", release))),
    zip = readFileSync(new URL("ui.zip", release));
  assert.equal(
    createHash("sha256").update(zip).digest("hex"),
    manifest.ui.bundle.sha256,
  );
  assert.deepEqual(manifest.permissions, ["files:read"]);
  assert.deepEqual(manifest.views[0].applies.ext, ["pdf"]);
  assert.equal(manifest.views[0].placement, "viewer");
  assert.equal(manifest.wasm, undefined);
  assert.equal(manifest.ui.external, undefined);
  assert.equal(manifest.ui.download, undefined);
  assert.equal(manifest.ui.package_fetch, true);
  assert.deepEqual(manifest.ui.csp, ["wasm-unsafe-eval"]);
  const files = unzipSync(zip);
  for (const name of [
    "index.html",
    "app.js",
    "app.css",
    "pdf.worker.js",
    "LICENSE",
    "FILEX-SDK-LICENSE",
    "PDFJS-LICENSE",
    "THIRD-PARTY-NOTICES.md",
    "cmaps/UniGB-UCS2-H",
    "standard_fonts/LiberationSans-Regular",
    "wasm/openjpeg.wasm",
  ])
    assert.ok(files[name], name);
  assert.ok(strFromU8(files["index.html"]).includes('src="app.js"'));
  assert.ok(!strFromU8(files["index.html"]).includes("<form"));
  for (const name of Object.keys(files)) {
    assert.ok(!name.startsWith("/") && !name.includes(".."));
    assert.ok(!/\.(bcmap|pfb)$/.test(name));
  }
});
