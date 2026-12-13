import { build } from "esbuild";
import { zipSync } from "fflate";
import { mkdir, rm, readFile, writeFile, cp, readdir } from "node:fs/promises";
import { createHash } from "node:crypto";
import { fileURLToPath } from "node:url";
import path from "node:path";
process.chdir(fileURLToPath(new URL("..", import.meta.url)));
await rm("dist", { recursive: true, force: true });
await mkdir("dist", { recursive: true });
await mkdir("release", { recursive: true });
await build({
  entryPoints: ["src/app.mjs"],
  outfile: "dist/app.js",
  bundle: true,
  format: "esm",
  target: ["chrome120", "safari17"],
  minify: true,
  legalComments: "eof",
});
await cp("src/index.html", "dist/index.html");
const base = "node_modules/pdfjs-dist";
await writeFile(
  "dist/app.css",
  (await readFile(`${base}/web/pdf_viewer.css`, "utf8")) +
    "\n" +
    (await readFile("src/style.css", "utf8")),
);
await build({
  entryPoints: [`${base}/build/pdf.worker.mjs`],
  outfile: "dist/pdf.worker.js",
  bundle: true,
  format: "iife",
  target: ["chrome120", "safari17"],
  minify: true,
  legalComments: "eof",
});
await cp(`${base}/web/images`, "dist/images", { recursive: true });
await cp(`${base}/wasm`, "dist/wasm", { recursive: true });
for (const dir of ["cmaps", "standard_fonts"]) {
  await mkdir(`dist/${dir}`, { recursive: true });
  for (const name of await readdir(`${base}/${dir}`)) {
    await cp(
      `${base}/${dir}/${name}`,
      `dist/${dir}/${name.replace(/\.(bcmap|pfb|ttf)$/, "")}`,
    );
  }
}
await cp(`${base}/LICENSE`, "dist/PDFJS-LICENSE");
await cp("LICENSE", "dist/LICENSE");
await cp(
  "node_modules/@brftech/filex-app-ui/LICENSE",
  "dist/FILEX-SDK-LICENSE",
);
await cp("THIRD-PARTY-NOTICES.md", "dist/THIRD-PARTY-NOTICES.md");
const files = {};
async function walk(dir, prefix = "") {
  for (const entry of (await readdir(dir, { withFileTypes: true })).sort(
    (a, b) => a.name.localeCompare(b.name, "en"),
  )) {
    const name = prefix + entry.name;
    if (entry.isDirectory()) await walk(path.join(dir, entry.name), name + "/");
    else
      files[name] = [
        new Uint8Array(await readFile(path.join(dir, entry.name))),
        { mtime: new Date(2020, 0, 1, 0, 0, 0) },
      ];
  }
}
await walk("dist");
const zip = zipSync(files, { level: 9 }),
  hash = createHash("sha256").update(zip).digest("hex");
await writeFile("release/ui.zip", zip);
const manifest = JSON.parse(await readFile("filex-app.template.json", "utf8"));
manifest.ui.bundle.sha256 = hash;
await writeFile(
  "release/filex-app.json",
  JSON.stringify(manifest, null, 2) + "\n",
);
await writeFile("release/SHA256SUMS", `${hash}  ui.zip\n`);
console.log(`UI: ${zip.length} bytes, SHA-256 ${hash}`);
