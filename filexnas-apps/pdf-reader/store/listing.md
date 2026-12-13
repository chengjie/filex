# Store submission draft — not submitted

App ID: `filexnas-pdf-reader`
Version: `0.1.0`
Category: Documents
License: MIT (bundled PDF.js: Apache-2.0)
Compatibility: Filex >=0.57.3; verified on official v0.57.3.

English title: **PDF Reader**
Chinese title: **PDF 阅读器**

English summary: Read PDFs with search, selectable text, outlines and thumbnails, right inside Filex.

Chinese summary: 在 Filex 内只读浏览 PDF，支持搜索、文字选择、目录与缩略图。

English description: Open your PDFs in a focused, read-only viewer. Switch between continuous scrolling and single-page reading, jump to a page or outline entry, zoom, fit and rotate. Find words across the document and navigate matches. The interface follows Filex's light or dark theme and offers English and Simplified Chinese controls. PDF processing stays in the app sandbox, using bundled resources and Filex's authorized file bridge.

Limits to include in the public listing: 128 MiB input cap; full-file buffering, not random Range loading. Public share pages, editing, annotations, printing, signing, PDF scripts, XFA-only forms and Filex E2EE folders are outside v0.1.0. Previously delivered bytes cannot be retracted after access is revoked.

Permissions: read the selected PDF; show the app interface for `.pdf`; fetch its own bundled resources; execute bundled WASM image decoders. No file writing or external network access.

Privacy: no analytics, external service, document upload to a third party, password storage, or persistent document cache.

Prepared assets: `icon.svg`, `icon.png` (512 × 512), `screenshots/desktop.png`, `screenshots/mobile.png`. Screenshots show synthetic test data.

Before external publication (requires explicit authorization):

1. Confirm the public GitHub repository, publisher/support details and final version.
2. Run the pinned build and test commands; preserve the UI zip SHA-256.
3. Set `ui.bundle.url` to the chosen repository's `releases/download/{tag}/ui.zip`, copy the generated manifest to the public repository root and tag that source.
4. Publish `ui.zip` as the matching release asset; verify the downloaded bytes against the manifest.
5. Submit the repository/tag and this listing to the store; review derived permissions and automated checks. Do not claim approval until human review is complete.
6. Install or upgrade NAS only under a separate explicit deployment instruction.

Current state: local source, install bundle and submission materials only. No public repository, release, store submission or NAS change was made for this app.
