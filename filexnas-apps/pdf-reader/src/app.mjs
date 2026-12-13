import { connect } from "@brftech/filex-app-ui";
import {
  getDocument,
  PDFWorker,
  PasswordResponses,
} from "pdfjs-dist/build/pdf.mjs";
import {
  EventBus,
  PDFViewer,
  PDFLinkService,
  PDFFindController,
  ScrollMode,
} from "pdfjs-dist/web/pdf_viewer.mjs";
import { readBounded, MAX_BYTES } from "./reader.mjs";
const $ = (id) => document.getElementById(id);
const words = {
  en: {
    readonly: "Read only",
    sidebar: "Contents",
    prev: "Previous",
    next: "Next",
    fit: "Fit width",
    fitPage: "Fit page",
    rotate: "Rotate",
    single: "Single page",
    continuous: "Continuous",
    search: "Search document",
    find: "Find next",
    prevMatch: "Previous match",
    cancel: "Cancel",
    outline: "Outline",
    thumbs: "Thumbnails",
    unlock: "Unlock",
    password: "Enter the PDF password",
    wrongPassword: "Incorrect password. Try again.",
    loading: "Opening PDF…",
    cancelled: "Opening cancelled. Reopen the file to try again.",
    failed:
      "Unable to open this PDF. It may be damaged, unavailable, or access was revoked.",
    too_large: "This reader supports files up to 128 MiB.",
    empty: "This PDF has no outline.",
    changed: "This file changed. Reopen it to read the latest version.",
    updated: "An app update is available. Reopen the file to use it.",
    page: "Page",
    zoom: "Zoom",
    document: "PDF document",
  },
  zh: {
    readonly: "只读",
    sidebar: "文档导航",
    prev: "上一页",
    next: "下一页",
    fit: "适应宽度",
    fitPage: "适应页面",
    rotate: "旋转",
    single: "单页模式",
    continuous: "连续滚动",
    search: "搜索文档",
    find: "下一处",
    prevMatch: "上一处",
    cancel: "取消",
    outline: "目录",
    thumbs: "缩略图",
    unlock: "解锁",
    password: "请输入 PDF 密码",
    wrongPassword: "密码错误，请重试",
    loading: "正在打开 PDF…",
    cancelled: "已取消打开。重新打开文件可重试。",
    failed: "无法打开此 PDF。文件可能已损坏、不可用或访问权限已撤销。",
    too_large: "此阅读器支持最大 128 MiB 的文件。",
    empty: "此 PDF 没有目录。",
    changed: "文件已更改，请重新打开以读取最新版本。",
    updated: "应用已有更新，重新打开文件后生效。",
    page: "页码",
    zoom: "缩放",
    document: "PDF 文档",
  },
};
let lang = "en",
  fx,
  viewer,
  link,
  finder,
  task,
  pdf,
  nativeWorker,
  workerURL,
  thumbObserver;
let thumbnailTasks = new Set(),
  thumbsReady = false,
  stopped = false,
  passwordCallback;
const aborter = new AbortController(),
  events = new EventBus();
const t = (key) => words[lang][key] || key;
function localize(locale) {
  lang = locale?.toLowerCase().startsWith("zh") ? "zh" : "en";
  document.documentElement.lang = lang;
  document
    .querySelectorAll("[data-i]")
    .forEach((el) => (el.textContent = t(el.dataset.i)));
  $("query").placeholder = t("search");
  for (const [id, key] of [
    ["page", "page"],
    ["zoom", "zoom"],
    ["query", "search"],
    ["viewerContainer", "document"],
  ])
    $(id).setAttribute("aria-label", t(key));
  if (viewer)
    $("mode").textContent = t(
      viewer.scrollMode === ScrollMode.PAGE ? "continuous" : "single",
    );
}
function status(key, canCancel = false) {
  $("status").hidden = false;
  $("message").textContent = t(key);
  $("cancel").hidden = !canCancel;
}
function controls(enabled) {
  document
    .querySelectorAll("nav button,nav input,nav select")
    .forEach((el) => (el.disabled = !enabled));
}
async function dispose() {
  if (stopped) return;
  stopped = true;
  aborter.abort();
  thumbObserver?.disconnect({ saveShortcut: false });
  for (const r of thumbnailTasks) r.cancel();
  thumbnailTasks.clear();
  if ($("passwordDialog").open) $("passwordDialog").close();
  $("password").value = "";
  viewer?.setDocument(null);
  link?.setDocument(null);
  finder?.setDocument(null);
  try {
    await Promise.race([
      task?.destroy(),
      new Promise((resolve) => setTimeout(resolve, 1500)),
    ]);
  } catch {}
  nativeWorker?.terminate();
  if (workerURL) URL.revokeObjectURL(workerURL);
  $("thumbs").replaceChildren();
  $("outline").replaceChildren();
  pdf = null;
  controls(false);
}
$("cancel").onclick = () => {
  void dispose();
  status("cancelled");
};
$("passwordCancel").onclick = $("cancel").onclick;
$("passwordDialog").addEventListener("cancel", (e) => {
  e.preventDefault();
  $("cancel").click();
});
$("unlock").onclick = () => {
  const password = $("password").value;
  $("password").value = "";
  $("passwordDialog").close();
  passwordCallback?.(password);
};
$("prev").onclick = () => viewer.previousPage();
$("next").onclick = () => viewer.nextPage();
$("page").onchange = () => {
  viewer.currentPageNumber = Math.min(
    pdf.numPages,
    Math.max(1, Number($("page").value) || 1),
  );
  $("page").value = viewer.currentPageNumber;
};
$("zoom").onchange = () => {
  viewer.currentScaleValue = $("zoom").value;
};
$("rotate").onclick = () => {
  viewer.pagesRotation = (viewer.pagesRotation + 90) % 360;
};
$("mode").onclick = () => {
  viewer.scrollMode =
    viewer.scrollMode === ScrollMode.PAGE
      ? ScrollMode.VERTICAL
      : ScrollMode.PAGE;
  $("mode").textContent = t(
    viewer.scrollMode === ScrollMode.PAGE ? "continuous" : "single",
  );
  $("mode").setAttribute(
    "aria-pressed",
    String(viewer.scrollMode === ScrollMode.PAGE),
  );
};
$("sidebarToggle").onclick = () => {
  $("sidebar").hidden = !$("sidebar").hidden;
  $("sidebarToggle").setAttribute(
    "aria-expanded",
    String(!$("sidebar").hidden),
  );
  if (!$("sidebar").hidden && !$("thumbs").hidden) void thumbnails();
  requestAnimationFrame(() => {
    if ($("zoom").value.startsWith("page-"))
      viewer.currentScaleValue = $("zoom").value;
  });
};
$("outlineTab").onclick = () => {
  $("outline").hidden = false;
  $("thumbs").hidden = true;
};
$("thumbTab").onclick = () => {
  $("outline").hidden = true;
  $("thumbs").hidden = false;
  void thumbnails();
};
let lastQuery = "";
function find(previous = false) {
  const query = $("query").value;
  events.dispatch("find", {
    source: window,
    type: query === lastQuery ? "again" : "",
    query,
    phraseSearch: true,
    caseSensitive: false,
    entireWord: false,
    highlightAll: true,
    findPrevious: previous,
    matchDiacritics: false,
  });
  lastQuery = query;
}
$("findNext").onclick = () => find();
$("query").onkeydown = (e) => {
  if (e.key === "Enter") {
    e.preventDefault();
    find(e.shiftKey);
  }
};
$("password").onkeydown = (e) => {
  if (e.key === "Enter") {
    e.preventDefault();
    $("unlock").click();
  }
};
$("findPrev").onclick = () => find(true);
$("query").oninput = () => {
  if (!$("query").value) find();
};
document.addEventListener("keydown", (e) => {
  if ((e.ctrlKey || e.metaKey) && e.key === "f") {
    e.preventDefault();
    $("query").focus();
  }
});
events.on("pagechanging", ({ pageNumber }) => {
  $("page").value = pageNumber;
  $("prev").disabled = pageNumber === 1;
  $("next").disabled = pageNumber === pdf?.numPages;
});
events.on("updatefindmatchescount", ({ matchesCount }) => {
  $("matches").textContent = `${matchesCount.current} / ${matchesCount.total}`;
});
events.on("updatefindcontrolstate", ({ matchesCount }) => {
  if (matchesCount)
    $("matches").textContent =
      `${matchesCount.current} / ${matchesCount.total}`;
});
events.on("pagesinit", () => {
  viewer.currentScaleValue = "page-width";
});
events.on("pagerendered", ({ error }) => {
  if (error) status("failed");
});
async function outline() {
  const items = await pdf.getOutline();
  if (stopped) return;
  if (!items?.length) {
    $("outline").textContent = t("empty");
    return;
  }
  function append(items, parent, depth = 0) {
    for (const item of items) {
      const button = document.createElement("button");
      button.textContent = item.title;
      button.style.paddingInlineStart = `${8 + Math.min(depth, 8) * 12}px`;
      button.disabled = !item.dest;
      button.onclick = () => {
        void link.goToDestination(item.dest);
        if (innerWidth <= 600) $("sidebarToggle").click();
      };
      parent.append(button);
      if (item.items) append(item.items, parent, depth + 1);
    }
  }
  append(items, $("outline"));
}
async function thumbnails() {
  if (thumbsReady || !pdf || stopped) return;
  thumbsReady = true;
  let chain = Promise.resolve();
  thumbObserver = new IntersectionObserver(
    (entries) => {
      for (const entry of entries) {
        entry.target.dataset.visible = String(entry.isIntersecting);
        if (!entry.isIntersecting) {
          for (const canvas of entry.target.querySelectorAll("canvas")) {
            canvas.width = 0;
            canvas.height = 0;
            canvas.remove();
          }
          continue;
        }
        chain = chain
          .then(async () => {
            if (
              stopped ||
              entry.target.dataset.visible !== "true" ||
              entry.target.querySelector("canvas")
            )
              return;
            const button = entry.target,
              page = await pdf.getPage(Number(button.dataset.page));
            if (stopped) return;
            const viewport = page.getViewport({
              scale: 140 / page.getViewport({ scale: 1 }).width,
            });
            const canvas = document.createElement("canvas");
            canvas.width = Math.ceil(viewport.width);
            canvas.height = Math.ceil(viewport.height);
            const render = page.render({
              canvasContext: canvas.getContext("2d"),
              viewport,
            });
            thumbnailTasks.add(render);
            try {
              await render.promise;
              if (!stopped && button.dataset.visible === "true")
                button.prepend(canvas);
              else {
                canvas.width = 0;
                canvas.height = 0;
              }
            } finally {
              thumbnailTasks.delete(render);
            }
          })
          .catch(() => {});
      }
    },
    { root: $("sidebar"), rootMargin: "150px" },
  );
  // Both thumbnail and main viewer canvases are evicted offscreen.
  for (let n = 1; n <= pdf.numPages; n++) {
    const button = document.createElement("button");
    button.textContent = String(n);
    button.dataset.page = n;
    button.style.height = "230px";
    button.setAttribute("aria-label", `${t("page")} ${n}`);
    button.onclick = () => {
      viewer.currentPageNumber = n;
      if (innerWidth <= 600) $("sidebarToggle").click();
    };
    $("thumbs").append(button);
    thumbObserver.observe(button);
  }
}
// Filex serves no .bcmap/.pfb extension; ship these unchanged without their extension
// (extensionless files are supported), using the pinned BinaryDataFactory API.
class PackageData {
  async fetch({ kind, filename }) {
    const dir = {
      cMapUrl: "cmaps",
      standardFontDataUrl: "standard_fonts",
      wasmUrl: "wasm",
    }[kind];
    if (!dir || !/^[a-zA-Z0-9_.-]+$/.test(filename)) throw Error("resource");
    const name =
      kind === "wasmUrl"
        ? filename
        : filename.replace(/\.(bcmap|pfb|ttf)$/, "");
    const response = await fetch(new URL(`${dir}/${name}`, location.href), {
      signal: aborter.signal,
    });
    if (!response.ok) throw Error("resource");
    return new Uint8Array(await response.arrayBuffer());
  }
}
window.addEventListener(
  "pagehide",
  () => {
    void dispose();
  },
  { once: true },
);

localize("en");
controls(false);
status("loading", true);
try {
  fx = await connect({ saveShortcut: false });
  if (stopped) throw new DOMException("Cancelled", "AbortError");
  localize(fx.session.locale);
  fx.on("locale", ({ locale }) => localize(locale));
  fx.on("file.changed", () => status("changed"));
  fx.on("app.updated", () => status("updated"));
  fx.on("close.request", () => {
    void dispose();
  });
  const file = await fx.open();
  if (stopped) throw new DOMException("Cancelled", "AbortError");
  $("filename").textContent = file.name;
  document.title = file.name;
  if (file.size > MAX_BYTES) throw Error("too_large");
  const result = await file.read("stream");
  const stream =
    result.stream || (result.bytes ? new Blob([result.bytes]).stream() : null);
  if (!stream) throw new Error("unavailable");
  const bytes = await readBounded(
    stream,
    result.size || file.size,
    aborter.signal,
    (n) => {
      $("message").textContent =
        `${t("loading")} ${Math.round(n / 1048576)} MiB`;
    },
  );
  if (stopped) throw new DOMException("Cancelled", "AbortError");
  const response = await fetch(new URL("pdf.worker.js", location.href), {
    signal: aborter.signal,
  });
  if (!response.ok) throw Error("worker");
  workerURL = URL.createObjectURL(
    new Blob([await response.text()], { type: "text/javascript" }),
  );
  nativeWorker = new Worker(workerURL);
  await new Promise((resolve, reject) => {
    const timer = setTimeout(() => done(new Error("worker_timeout")), 15000);
    const onMessage = (e) => {
      if (e.data?.action === "ready") done();
    };
    const onError = () => done(new Error("worker_failed"));
    const onAbort = () => done(new DOMException("Cancelled", "AbortError"));
    function done(error) {
      clearTimeout(timer);
      nativeWorker.removeEventListener("message", onMessage);
      nativeWorker.removeEventListener("error", onError);
      aborter.signal.removeEventListener("abort", onAbort);
      error ? reject(error) : resolve();
    }
    nativeWorker.addEventListener("message", onMessage);
    nativeWorker.addEventListener("error", onError);
    aborter.signal.addEventListener("abort", onAbort, { once: true });
  });
  const worker = new PDFWorker({ port: nativeWorker });
  link = new PDFLinkService({ eventBus: events });
  link.externalLinkEnabled = false;
  finder = new PDFFindController({ eventBus: events, linkService: link });
  viewer = new PDFViewer({
    container: $("viewerContainer"),
    viewer: $("viewer"),
    eventBus: events,
    linkService: link,
    findController: finder,
    annotationMode: 0,
    annotationEditorMode: -1,
    enableScripting: false,
    enableAutoLinking: false,
    textLayerMode: 1,
    maxCanvasPixels: 8_000_000,
    maxCanvasDim: 8192,
    abortSignal: aborter.signal,
  });
  link.setViewer(viewer);
  task = getDocument({
    data: bytes,
    worker,
    isEvalSupported: false,
    disableFontFace: true,
    useSystemFonts: false,
    useWorkerFetch: false,
    BinaryDataFactory: PackageData,
    cMapPacked: true,
    wasmUrl: new URL("wasm/", location.href).href,
    enableXfa: false,
    maxImageSize: 32_000_000,
    canvasMaxAreaInBytes: 32_000_000,
  });
  task.onPassword = (callback, reason) => {
    passwordCallback = callback;
    $("passwordLabel").textContent = t(
      reason === PasswordResponses.INCORRECT_PASSWORD
        ? "wrongPassword"
        : "password",
    );
    $("passwordDialog").showModal();
    $("password").focus();
  };
  pdf = await task.promise;
  if (stopped) {
    await pdf.destroy();
  } else {
    viewer.setDocument(pdf);
    link.setDocument(pdf);
    finder.setDocument(pdf);
    $("total").textContent = `/ ${pdf.numPages}`;
    $("page").max = pdf.numPages;
    controls(true);
    $("prev").disabled = true;
    $("next").disabled = pdf.numPages === 1;
    $("status").hidden = true;
    void outline().catch(() => status("failed"));
  }
} catch (error) {
  const cancelled = aborter.signal.aborted || error.name === "AbortError";
  await dispose();
  status(
    cancelled
      ? "cancelled"
      : error.message === "too_large"
        ? "too_large"
        : "failed",
  );
}
