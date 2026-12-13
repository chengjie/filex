# PDF Reader for Filex

A standalone, read-only PDF viewer for Filex. It runs in the app sandbox and can be upgraded independently of the host. No host patches, external PDF service, CDN, or server-side module are required.

## Features

- Continuous scrolling and single-page navigation, page number entry, zoom, fit width/page, and rotation.
- Document outline and lazy thumbnails with offscreen canvas eviction.
- Selectable text and document search, including Chinese, with next/previous matches.
- English and Simplified Chinese controls; Filex light/dark theme tokens.
- Password-protected PDF opening and cancellation. Passwords stay in the reader.
- Responsive desktop/mobile layout; bundled PDF.js, CMaps, standard fonts and image decoders.

## Compatibility and boundaries

The minimum manifest version is **Filex 0.57.3**. Acceptance used the official, unmodified v0.57.3 macOS arm64 binary, Chromium and Playwright WebKit 26.4. Later Filex versions should be retested before deployment.

Filex's normal **Open with** and per-user default-app selection apply. On v0.57.3, double-click and Preview use the inline app; the Open menu can open a separate tab. A read-only account may be kept in the inline preview by the host. The public `/s/` share page does **not** load this app. Native Electron, real iOS/Android devices and third-party embeds have not been verified.

This is not an editor: no annotation/form changes, saving, signing, printing, attachments, embedded PDF scripts or external-link navigation. XFA-only forms and end-to-end encrypted Filex folders/vaults are not supported. Ordinary password-protected PDFs are supported.

The Filex bridge provides a sequential stream, **not random Range reads**. The reader buffers the whole file, with a **128 MiB input limit**, checking both reported size and actual bytes. This is not a total memory guarantee: decoded pages, search text and images also consume memory. Canvases are bounded per page and evicted offscreen; thumbnails keep fixed layout while being evicted. Pathological or unsupported PDFs may still fail. The reader disables dynamic font faces and renders embedded glyph outlines under Filex's font CSP; unembedded fonts can use browser substitution. Do not treat this as archival or print-fidelity validation.

Filex checks access on each read. Revocation blocks a new read/reopen; it cannot retract bytes already delivered to an open tab. Close the viewer to release its document and Worker. No document content, password or reading state is persisted by this app.

## Build

Requires Node.js >=22.13 (Node 24 was used for acceptance). Dependencies and integrity hashes are pinned in `package-lock.json`. This directory is an independent npm project, outside the host pnpm workspace.

```sh
npm ci --ignore-scripts --registry=https://registry.npmmirror.com
npm run build
npm test
```

Outputs (ignored by Git): `release/ui.zip`, `release/filex-app.json`, `release/SHA256SUMS`. The zip has fixed timestamps and ordering. Repeated clean-lockfile builds across UTC/Asia-Shanghai produced identical bytes. This is not a claim of reproducibility on every OS/toolchain.

Install locally using Filex's app upload flow with the generated manifest and UI zip. Approve `files:read` plus the derived `ui`, `ui-viewer:.pdf`, `ui:package-fetch`, `ui:wasm-eval` capabilities. Package fetch only reads this approved bundle; WASM is used for bundled image decoders. There is no `files:write`, external network, download or print grant.

The build manifest uses a relative `ui.zip` for upload preparation. Before a GitHub/store release, choose the public repository, set the bundle URL to its real release asset URL using `{tag}`, and put the generated manifest at that repository's root. Preserve the generated SHA-256. See [store/listing.md](store/listing.md). Nothing here publishes or deploys automatically.

## Verification

See [tests/README.md](tests/README.md) for fixture generation and isolated-host tests. Tests cover file reading bounds, cancellation, manifest/package integrity, actual host entry points and permissions, browser interaction, password failures, damaged files, 256 pages, canvas/Worker disposal and packaged JPEG2000 WASM decoding.

The screenshots show synthetic documents.

## Implementation

`src/app.mjs` composes PDF.js's maintained PDFViewer, PDFLinkService and PDFFindController; `src/reader.mjs` bounds bridge reads. The official `@brftech/filex-app-ui` SDK owns the host handshake and themes. A self-contained classic Blob Worker is used because the tested opaque-origin sandbox refused a module Blob Worker. No native `<object>` fallback or custom `/api/files/pdf/` endpoint is used.

CMap and standard-font bytes are unchanged but their unsupported `.bcmap`/`.pfb` extensions are removed in the bundle. A small `BinaryDataFactory` maps PDF.js's resource names to those package files. Changing PDF.js requires retesting this version-specific interface and browser sandbox behavior.

MIT license for the app. PDF.js is Apache-2.0; full runtime licenses and bundled font/decoder notices are retained. See [THIRD-PARTY-NOTICES.md](THIRD-PARTY-NOTICES.md).
