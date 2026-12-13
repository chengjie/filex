import { computed, onBeforeUnmount, ref, shallowRef, triggerRef } from 'vue';
import { createFolderUpload, runFolderUpload, type ConflictChoice, type FolderUploadApi, type FolderUploadBatch, type UploadConflict } from '../lib/folderUpload';
import type { SelectedUpload } from '../lib/folderSelection';

export function useFolderUpload(api: Omit<FolderUploadApi, 'conflict' | 'changed'>, refreshed: () => Promise<unknown>) {
  const batch = ref<FolderUploadBatch | null>(null);
  const open = ref(false);
  const scanning = ref(false);
  const scanError = shallowRef<unknown>();
  const conflict = shallowRef<UploadConflict | null>(null);
  const attempt = ref(0);
  let scanController: AbortController | undefined;
  let answer: ((value: { choice: ConflictChoice; all: boolean }) => void) | undefined;
  const remaining = computed(() => batch.value?.entries.some(e => e.status === 'pending' || e.status === 'error' || e.status === 'running') ?? false);

  function decide(choice: ConflictChoice, all = false) {
    const resolve = answer;
    answer = undefined;
    conflict.value = null;
    resolve?.({ choice, all });
  }
  function stop() {
    scanController?.abort();
    if (batch.value) { batch.value.cancelled = true; triggerRef(batch); }
    decide('cancel');
  }
  async function run() {
    const current = batch.value;
    if (!current || current.running) return;
    open.value = true;
    attempt.value++;
    await runFolderUpload(current, {
      ...api,
      changed: () => triggerRef(batch),
      conflict: value => {
        conflict.value = value;
        open.value = true;
        return new Promise(resolve => { answer = resolve; });
      },
    });
    await refreshed();
  }
  /** Reopen unfinished work rather than silently discard failed File objects. */
  function resumeExisting(): boolean {
    if (scanning.value || remaining.value) { open.value = true; return true; }
    return false;
  }
  async function start(read: (signal: AbortSignal) => Promise<SelectedUpload[]>, target: string) {
    if (resumeExisting()) return;
    batch.value = null; scanError.value = undefined;
    open.value = true; scanning.value = true;
    const controller = new AbortController();
    scanController = controller;
    try {
      const selection = await read(controller.signal);
      controller.signal.throwIfAborted();
      batch.value = createFolderUpload(selection, target);
    } catch (error) {
      if (!controller.signal.aborted && (error as Error)?.name !== 'AbortError') scanError.value = error;
      else open.value = false;
    } finally { scanning.value = false; scanController = undefined; }
    if (batch.value) await run();
  }
  function close() {
    if (conflict.value) return;
    open.value = false;
  }
  function forget() {
    if (scanning.value || batch.value?.running) return;
    batch.value = null; scanError.value = undefined; open.value = false;
  }
  onBeforeUnmount(stop);
  return { batch, open, scanning, scanError, conflict, attempt, remaining, decide, stop, run, start, resumeExisting, close, forget };
}
