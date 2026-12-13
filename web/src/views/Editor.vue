<script setup lang="ts">
/**
 * Editor.vue — standalone fullscreen viewer/editor route.
 *
 * The FileExplorer SFC's "Open" / double-click contract opens
 *
 *   /files/edit?path=<adapter>://<rel>&type=<ext>&mode=edit
 *
 * in a new tab. We mount the SFC's PreviewModal fullscreen against the
 * supplied target so OnlyOffice / Monaco / drawio / image / pdf viewers
 * each pick the right backend (capabilities probe + onlyOfficeBase +
 * drawioUrl all flow from ExplorerConfig). Save-on-change is wired via
 * `saveText: '/api/files/save-text'`.
 */

import { computed, nextTick, onBeforeUnmount, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useI18n } from 'vue-i18n';
import { resolveLocale } from '@brftech/filex-core';

import {
  PreviewModal,
  previewModeForExt,
  sameRowPath,
  followOpenWithChoices,
  isExternalUsable,
  isOfficeHandler,
  openHandlersFor,
  openKindOf,
  openWithChoice,
  pickOpenHandler,
  takeServerRules,
  useFileApi,
  visibleName,
  type EditKinds,
  type ExplorerConfig,
  type FileNode,
  type ExternalServiceStatus,
  type OpenRule,
  type OutsideAnswer,
  type OutsideChange,
  type PluginViewRow,
  type ServerLimits,
} from '@brftech/filex-core';
import '@brftech/filex-core/style.css';
import { liveTheme } from '@/lib/theme';
import { getServerRoot } from '@/api/runtimeConfig';
import { appUserName, explorerAuth } from '@/lib/explorerConfig';
import { useAuthStore } from '@/stores/auth';

// A host may reuse the same viewer as an overlay without changing its route.
const props = defineProps<{ overlayPath?: string }>();
const emit = defineEmits<{ (e: 'close'): void }>();
const overlay = computed(() => props.overlayPath !== undefined);
const savedOverlayPath = ref('');
const { locale } = useI18n();
const route = useRoute();
const router = useRouter();

function readBearerToken(): string | null {
  return sessionStorage.getItem('filex.bearer');
}

// Every address below is under the server root — '' at the root, `/filex`
// under a sub-path (FILEX_BASE_PATH; runtimeConfig.getServerRoot).
const api = (path: string) => `${getServerRoot()}${path}`;
const downloadUrl = (p: string) =>
  api(`/api/files/manager?action=download&path=${encodeURIComponent(p)}`);

function authHeaders(): Record<string, string> {
  const token = readBearerToken();
  if (token) return { Authorization: `Bearer ${token}` };
  return {};
}

// Capability probe — drives drawio + onlyoffice prop wiring. Without
// this fetch the standalone editor route would mount PreviewModal with
// drawioUrl=undefined and the "viewer.drawio.disabled" fallback would
// fire on every diagram open even when the operator has configured
// FILEX_DRAWIO_URL. The FileExplorer SFC already does this dance; the
// standalone editor route needs its own copy because it doesn't host
// the explorer's capability store.
const onlyOfficeBase = ref<string | null>(null);
const drawioUrl = ref<string | null>(null);
/* Could this person set up a missing service? Only picks which sentence a
 * missing document server gets (PreviewModal `canConfigure`). */
const callerAdmin = ref(false);
// Who is looking, for an app's own interface (`session.user.name`).
const auth = useAuthStore();
const userName = computed(() => appUserName(auth.user));
/**
 * ⚠ The viewer waits for the probe. PreviewModal decides "no document server"
 * from `onlyOfficeBase`, and it decides at mount — so mounting it before the
 * capabilities answer arrived would tell every person opening a .docx that
 * ONLYOFFICE is missing, on the install where it is not. (It used to decide
 * from the config ENDPOINT alone, which this route always passes, and that is
 * how the raw 503 reached the screen on an install where it really was.)
 */
const capsLoaded = ref(false);
async function loadCapabilities(): Promise<void> {
  try {
    const res = await fetch(api('/api/files/capabilities'), {
      credentials: 'same-origin',
      headers: authHeaders(),
    });
    if (!res.ok) return;
    const caps = (await res.json()) as {
      onlyoffice_url?: string;
      drawio_url?: string;
      caller_admin?: boolean;
      edit_kinds?: EditKinds;
      limits?: ServerLimits;
      external?: {
        onlyoffice?: ExternalServiceStatus;
        drawio?: ExternalServiceStatus;
      };
    };
    callerAdmin.value = caps.caller_admin === true;
    // How a file is edited is the server's answer (lib/serverRules, #211):
    // the viewer this route mounts reads it.
    takeServerRules(caps);
    if (caps.external?.onlyoffice && isExternalUsable(caps.external.onlyoffice)) {
      onlyOfficeBase.value = caps.onlyoffice_url || null;
    }
    if (caps.external?.drawio && isExternalUsable(caps.external.drawio)) {
      drawioUrl.value = caps.drawio_url || null;
    }
  } catch {
    /* keep both null — viewers will surface a "not configured" fallback */
  } finally {
    capsLoaded.value = true;
  }
}

/**
 * An app's own interface for this file (the maintainer, 2026-09-27 — one surface):
 * the explorer's rule (lib/appViewer `pickAppViewer`) over the server's list
 * of views, and "Open with"'s choice when the tab was opened from one
 * (`app=plugin/view`, or `builtin`). The same default plugin endpoints the
 * explorer derives its own from.
 */
const fileApi = useFileApi({ apiBase: getServerRoot(), pdfPreview: api('/api/files/pdf'), auth: explorerAuth() } as ExplorerConfig);
// The package's rule, so a PDF previews from its own path - the one API path
// this page may frame (GitHub #124) - like it does in the explorer.
const previewUrl = (p: string) => fileApi.previewUrl(p);
const appViews = ref<PluginViewRow[]>([]);
/** 0.50 - the administrator's open rules (Default apps), by kind. */
const appRules = ref<Record<string, OpenRule>>({});
/** The viewer waits for the list too: an app's file must not flash in
 *  filex's own viewer first. */
const appsLoaded = ref(false);
async function loadAppViews(): Promise<void> {
  try {
    const list = await fileApi.pluginActions();
    appViews.value = list.views ?? [];
    appRules.value = list.open_rules ?? {};
  } catch {
    /* apps off, or not reachable: filex's own viewer */
  } finally {
    appsLoaded.value = true;
  }
}
const appChoice = computed(() => (!overlay.value && typeof route.query.app === 'string' && route.query.app ? route.query.app : null));
// The explorer's rule (lib/appViewer): the tab's `app=` when that handler is
// on for the kind, else the person's "always open with" choice, else the
// first the administrator left on. 0.51 - ONLYOFFICE is one of them for a
// .csv while the capabilities say it is there (`app=onlyoffice` from a tab
// opened out of it).
const openHandler = computed(() =>
  pickOpenHandler(appViews.value, node.value, appChoice.value, appRules.value, openWithChoice(openKindOf(node.value)), {
    onlyOffice: !!onlyOfficeBase.value,
  }),
);
const appViewer = computed(() => openHandler.value?.view ?? null);
/** #145 - the handlers that open this file, for the viewer's own offer when it
 *  cannot show it (a video this browser cannot play): the explorer's list. */
const openHandlers = computed(() =>
  openHandlersFor(appViews.value, node.value, appRules.value, { onlyOffice: !!onlyOfficeBase.value }).on,
);
/** The viewer's "Open with <app>": this tab opens the file with it (`app=`),
 *  the way a tab opened from the explorer's Open with does. */
function openWith(id: string): void {
  void router.replace({ query: { ...route.query, app: id } });
}
const inOffice = computed(() => isOfficeHandler(openHandler.value));
const stopFollowingOpenWith = followOpenWithChoices();
onBeforeUnmount(stopFollowingOpenWith);

const node = computed<FileNode | null>(() => {
  const rawPath = overlay.value ? savedOverlayPath.value || props.overlayPath : route.query.path;
  if (typeof rawPath !== 'string' || !rawPath) return null;
  const idx = rawPath.indexOf('://');
  const adapter = idx >= 0 ? rawPath.slice(0, idx) : '';
  const rel = idx >= 0 ? rawPath.slice(idx + 3) : rawPath;
  const basename = rel.split('/').filter(Boolean).pop() || rel;
  const dot = basename.lastIndexOf('.');
  const ext = dot > 0 ? basename.slice(dot + 1).toLowerCase() : '';
  return {
    type: 'file',
    path: rawPath,
    basename,
    extension: ext,
    storage: adapter,
    visibility: 'private',
    file_size: 0,
    mime_type: '',
    extra_metadata: {},
  } as unknown as FileNode;
});

const mode = computed<'edit' | 'view'>(() => {
  if (!overlay.value) return route.query.mode === 'view' ? 'view' : 'edit';
  const file = overlayNode.value;
  // A listed ungated row keeps the original RBAC-off semantics. If the
  // parent could not be listed, a direct file grant still permits preview.
  if (!file || file.read_only || file.perm === 'viewer' || file.perm === 'none') return 'view';
  if (appViewer.value) return 'edit';
  if (inOffice.value) return 'view';
  return previewModeForExt(file.extension ?? '');
});

/**
 * `type=` when it says something the name does not (#56). The viewer builds
 * this link with the type it OPENED the file as, so `LICENSE` created as Plain
 * text arrives as `type=txt` and opens in the text editor here too; a link
 * whose type is just the name's own extension (every other caller) changes
 * nothing.
 */
const openAs = computed<string | null>(() => {
  const ty = overlay.value ? null : route.query.type;
  if (typeof ty !== 'string' || !ty || !node.value) return null;
  const want = ty.toLowerCase();
  return want === node.value.extension ? null : want;
});

const open = ref(true);
const overlayNode = ref<FileNode | null>(null);
const overlayReady = ref(!overlay.value);
let overlayGeneration = 0;
async function loadOverlayNode() {
  const generation = ++overlayGeneration;
  if (!overlay.value || !node.value) return;
  const path = node.value.path;
  try {
    const at = path.indexOf('://');
    const cut = path.lastIndexOf('/');
    const parent = cut > at + 2 ? path.slice(0, cut) : path.slice(0, at + 3);
    const res = await fileApi.index(parent);
    const found = res.files.find(f => sameRowPath(f.path, path));
    if (generation !== overlayGeneration) return;
    if (found) overlayNode.value = { ...found, read_only: found.read_only || res.read_only, perm: found.perm ?? res.perm };
  } catch { /* A single-file grant need not allow listing its parent. Preview stays read-only. */ }
  finally { if (generation === overlayGeneration) overlayReady.value = true; }
}

// Keep the overlay host mounted like FileExplorer: capabilities and app rules
// are prepared on page entry. File permissions are still read on EVERY open;
// stale directory responses may never replace the current file's permissions.
watch(() => props.overlayPath, () => {
  if (!overlay.value) return;
  ++overlayGeneration;
  savedOverlayPath.value = '';
  overlayNode.value = null;
  overlayReady.value = false;
  open.value = !!props.overlayPath;
  void loadOverlayNode();
});

/**
 * Drafts (issue #71): the draft this tab was editing was saved — it is a file
 * where it belongs now. The address and the tab's name follow it, so a reload
 * opens the saved document rather than a draft that is gone. `replaceState`,
 * not the router: a route change would remount the viewer and close the
 * editor that is still open on the document.
 */
function onDraftSaved(saved: { path: string; name: string }) {
  if (overlay.value) {
    savedOverlayPath.value = saved.path;
    overlayNode.value = null;
    void loadOverlayNode();
    return;
  }
  try {
    const url = new URL(window.location.href);
    url.searchParams.set('path', saved.path);
    window.history.replaceState(window.history.state, '', url.toString());
  } catch {
    /* an address the browser would not take — the reload is the only loss */
  }
  document.title = visibleName(saved.name);
}

/* === #184 — the desktop app's "Open with filex" window ====================
 *
 * The page in that window is THIS route, served by the server. The app watches
 * the document on the person's computer and, when something else rewrites it,
 * says so through its editor preload (`window.filexOutside`, desktop/src/
 * preload-editor.cts). The viewer (PreviewModal `outsideChange`) decides -
 * reload, or the three-way question - and its answer goes back the same way.
 * In a browser there is no bridge and nothing here runs: the viewer hears the
 * server's own changes itself.
 */
interface OutsideBridge {
  hello(version: number): void;
  report(state: { edited: boolean }): void;
  answer(a: { seq: number; choice: string; path: string }): void;
  on(cb: (c: OutsideChange) => void): void;
}
const outsideBridge = overlay.value ? null : (window as unknown as { filexOutside?: OutsideBridge }).filexOutside ?? null;
const outsideChange = ref<OutsideChange | null>(null);
if (outsideBridge) {
  outsideBridge.on((c) => {
    outsideChange.value = { seq: c.seq, path: c.path ?? null, pending: c.pending === true };
  });
}
/* Hello once the viewer is on the page: a change that arrived before it would
 * be a prop it was mounted with, not a change it saw happen.
 *
 * ⚠ Only from a page whose viewer takes the change: filex's own (ONLYOFFICE's
 * editor reloads or asks, PreviewModal takeChange). An app's interface owns
 * its document and follows no outside change - a page that said hello with
 * one on it would leave the change unanswered and every save held. Without
 * the hello the desktop asks the person itself and loads the version they
 * chose into the same app (desktop/src/main.ts askNatively). */
let saidHello = false;
watch(
  () => !!node.value && capsLoaded.value && appsLoaded.value,
  (ready) => {
    if (!ready || saidHello || !outsideBridge) return;
    if (appViewer.value) return;
    saidHello = true;
    void nextTick(() => outsideBridge?.hello(1));
  },
  { immediate: true },
);

function onOfficeEdited(edited: boolean) {
  outsideBridge?.report({ edited });
}

function onOutsideResolved(a: OutsideAnswer) {
  // The document is at a new working copy now: a reload of this page opens
  // that one, like a draft's Save (onDraftSaved).
  if (a.path && a.path !== node.value?.path) {
    try {
      const url = new URL(window.location.href);
      url.searchParams.set('path', a.path);
      window.history.replaceState(window.history.state, '', url.toString());
    } catch {
      /* an address the browser would not take — the reload is the only loss */
    }
  }
  // Only a change the app announced is the app's to act on.
  if (a.origin === 'host') outsideBridge?.answer({ seq: a.seq, choice: a.choice, path: a.path });
}

function closeWindow() {
  if (overlay.value) { open.value = false; emit('close'); return; }
  try {
    window.close();
  } catch {
    open.value = false;
  }
}

// Reactive theme passthrough — feeds the PreviewModal so the
// embedded viewer follows the host admin's dark/light state. Without
// this the SFC's `prefers-color-scheme` media-query fallback locks
// the standalone editor to OS-dark when the admin shell is light.
// ⚠ `liveTheme` (lib/theme): the settings switch, the OS in auto and another
// tab's choice all reach it there - this view no longer keeps a copy of its
// own with a MutationObserver and a `storage` listener (#74).
const currentTheme = liveTheme;

onMounted(() => {
  const n = node.value;
  // The tab is named after the document (same as the router's afterEach in
  // lib/documentTitle and the desktop's document windows) — just the file name,
  // no " — filex" suffix, so all three surfaces read the same.
  // Keep overlay titles unchanged and sanitize document names.
  if (n && !overlay.value) document.title = visibleName(n.basename);
  void loadOverlayNode();
  void loadCapabilities();
  void loadAppViews();
});
</script>

<template>
  <div class="editor-host" :class="{ 'editor-host--overlay': overlay }">
    <PreviewModal
      v-if="node && capsLoaded && appsLoaded && overlayReady"
      :open="open"
      :file="overlayNode ?? node"
      :open-mode="mode"
      :open-as="openAs"
      :theme="currentTheme"
      :preview-url="previewUrl"
      :download-url="downloadUrl"
      :only-office-base="onlyOfficeBase"
      :only-office-config-endpoint="api('/api/files/onlyoffice/config')"
      :can-configure="callerAdmin"
      :user-name="userName"
      :drawio-url="drawioUrl"
      :save-text-endpoint="api('/api/files/save-text')"
      :drafts-endpoint="api('/api/files/drafts')"
      :app-viewer="appViewer"
      :in-office="inOffice"
      :open-handlers="openHandlers"
      :api="fileApi"
      :auth-headers="authHeaders"
      :auth-credentials="'same-origin'"
      :locale="locale"
      :outside-change="outsideChange"
      :chromeless="!overlay"
      @draft-saved="onDraftSaved"
      @office-edited="onOfficeEdited"
      @outside-resolved="onOutsideResolved"
      @open-with="openWith"
      @close="closeWindow"
    />
    <div v-else-if="!node && !overlay" class="empty">
      <i18n-t keypath="editor.missingPath" tag="p"><template #param><code>?path=</code></template></i18n-t>
    </div>
  </div>
</template>

<style scoped>
.editor-host:not(.editor-host--overlay) {
  position: fixed;
  inset: 0;
  /* Use filex-core's CSS variables (`--fe-bg` + `--fe-text`) so the
   * surface follows the host shell's dark/light state. The previous
   * fallback referenced `--fe-fg` (which doesn't exist) and hard-
   * coded a dark colour — leaving every standalone editor tab dark
   * for a brief flash before the SFC stylesheet finished loading,
   * and permanently dark on the light theme because of a typo. */
  background: var(--fe-bg, #ffffff);
  color: var(--fe-text, #1a1e27);
}
:global(html.dark) .editor-host:not(.editor-host--overlay) {
  background: var(--fe-bg, #0f1419);
  color: var(--fe-text, #e5e9f0);
}
.empty {
  display: grid;
  place-items: center;
  height: 100%;
  font-family: system-ui;
  font-size: 0.9rem;
}
</style>
