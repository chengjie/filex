# Isolated acceptance tests

Never point these tests at a NAS or an existing user-data instance. The browser/API scripts target `127.0.0.1:18085`, create users/shares, alter fixture storage ACLs and install/upgrade the app. Use only the dedicated runtime created by `serve.mjs`. Runtime credentials and browser state belong outside the repository.

## Package tests

After `npm ci --ignore-scripts --registry=https://registry.npmmirror.com`:

```sh
npm run build
npm test
```

Seven tests cover byte ordering, declared/actual size limits, pending/already-aborted reads, stream failures, and installed bundle hash/permissions/resources.

## Fixtures and host

Use absolute paths. Keep the test runtime outside the checkout.

```sh
export PDF_TEST_OUTPUT=/absolute/workspace/.local/pdf-reader
export PDF_TEST_RUNTIME="$PDF_TEST_OUTPUT/official-runtime"
export PDF_TEST_STATE="$PDF_TEST_RUNTIME/admin-state.json"
export PDF_TEST_HOST_BINARY="$PDF_TEST_OUTPUT/filex-v0573"
export PDF_TEST_LANGUAGE_MANIFEST=/absolute/workspace/upstream/language-packs/zh/filex-app.json
```

`PDF_TEST_HOST_BINARY` should be an independently checked Filex v0.57.3 executable. Acceptance used the official `filex-darwin-arm64`, SHA-256 `0435657ca08e1db8f8214d57a896f93a6197f07989364128d8dd86d3bf84155e`, matched to the official release checksums.

Generate fixtures with Python plus `reportlab`, `pypdf`, `Pillow` (JPEG2000 support) and `cryptography`:

```sh
python3 tests/fixtures.py "$PDF_TEST_OUTPUT"
node tests/serve.mjs
```

The server launcher checks the port, clears inherited `FILEX_*` settings, creates its own credentials/state/storage and disables update checks and extra protocols. Its content-index-off setting applies only to this disposable test runtime; it is not a production deployment configuration. Keep this process running in one terminal. In another, with the same variables:

```sh
node tests/setup.mjs
node tests/browser.mjs chromium
node tests/host-tests.mjs
node tests/long.mjs
node tests/limits.mjs
node tests/jpx.mjs chromium
node tests/touch.mjs chromium
```

The `host-tests` Chinese checks require the independent language pack named by `PDF_TEST_LANGUAGE_MANIFEST`. Setup resets the test admin to English/light; don't run suites concurrently against the same preferences.

For WebKit, install its pinned browser to a project tool directory and export `PLAYWRIGHT_BROWSERS_PATH`:

```sh
PLAYWRIGHT_BROWSERS_PATH=/absolute/workspace/.tooling/pdf-playwright npx playwright install webkit
PLAYWRIGHT_BROWSERS_PATH=/absolute/workspace/.tooling/pdf-playwright node tests/browser.mjs webkit
PLAYWRIGHT_BROWSERS_PATH=/absolute/workspace/.tooling/pdf-playwright node tests/jpx.mjs webkit
PLAYWRIGHT_BROWSERS_PATH=/absolute/workspace/.tooling/pdf-playwright node tests/touch.mjs webkit
```

Run from this app directory, so `npx` resolves the pinned local Playwright. Use the existing Chromium installation or install its pinned build to the same tool directory.

## Evidence boundaries

- `browser.mjs`: real canvas/text rendering, page/zoom/rotation/mode controls, Chinese search, outline/thumbnails, mouse text selection, real wheel scrolling, mobile viewport, wrong/correct password, cancel and damaged PDF. Checks page errors and failed package requests.
- `host-tests.mjs`: real list Preview/double-click/Open tab/default app; Chinese and host light/dark; app write denied; viewer account read; revoked read returns 404, reopen shows error and no PDF canvas; anonymous share page inspected separately.
- `long.mjs`: a real 256-page file, last thumbnail/page, bounded retained canvases and Worker closure. Scrolling into view here tests lazy rendering, while the browser suite separately tests actual wheel input.
- `limits.mjs`: a controlled 16 MiB bridge response (Playwright interception, not a network throughput benchmark), actual 129 MiB local file refused before parsing, injected 403, pending-read cancellation and Worker disposal. Actual-byte overflow independent of metadata is also covered in the unit test.
- `jpx.mjs`: real JPXDecode PDF; checks successful bundled `openjpeg.wasm` response and colored canvas pixels in both engines.
- `touch.mjs`: mobile viewport with touch emulation; taps next page and outline destination, verifies sidebar closes. This is not physical phone certification.

Screenshots/logs stay in `PDF_TEST_OUTPUT`. Stop only the test server you started. Do not copy credentials, browser state or complete server logs into a release.
