<script setup lang="ts">
import { computed, ref, watch } from 'vue';
import Modal from './Modal.vue';
import { useLocale } from '../composables/useLocale';
import type { LocaleCode } from '../types/ExplorerConfig';
import type { ConflictChoice, FolderUploadBatch, UploadConflict } from '../lib/folderUpload';
const props = defineProps<{
  open: boolean;
  locale: LocaleCode;
  batch: FolderUploadBatch | null;
  scanning: boolean;
  scanError?: unknown;
  conflict: UploadConflict | null;
  errorText: (error: unknown) => string;
}>();
const emit = defineEmits<{
  close: []; stop: []; retry: []; forget: [];
  decide: [choice: ConflictChoice, all: boolean];
}>();
const { t } = useLocale(() => props.locale);
const all = ref(false);
watch(() => props.conflict, () => { all.value = false; });
const counts = computed(() => {
  const entries = props.batch?.entries ?? [];
  return { total: entries.length, done: entries.filter(e => e.status === 'done').length,
    skipped: entries.filter(e => e.status === 'skipped').length, failed: entries.filter(e => e.status === 'error').length,
    pending: entries.filter(e => e.status === 'pending').length };
});
// Bound the rendered list for large trees; counters always cover the whole batch.
const rows = computed(() => (props.batch?.entries ?? []).filter(e => e.status === 'running' || e.status === 'error').slice(0, 100));
</script>
<template>
  <Modal :open="open" :locale="locale" :title="t('upload.folder')" size="lg" :close-on-backdrop="!conflict" @close="emit('close')">
    <p v-if="scanning" role="status">{{ t('upload.folder_scanning') }}</p>
    <p v-if="scanError" class="fe-form__error" role="alert">{{ errorText(scanError) }}</p>
    <template v-if="batch">
      <p class="fe-folder-upload-path">{{ batch.target }}</p>
      <p role="status" data-testid="fe-folder-upload-summary">{{ t('upload.folder_summary', counts) }}</p>
      <p v-if="batch.cancelled">{{ t('upload.folder_stopped') }}</p>
      <section v-if="conflict" class="fe-folder-upload-conflict" role="group" :aria-label="t('upload.folder_conflict')">
        <p>{{ t('upload.folder_conflict') }}</p>
        <p class="fe-folder-upload-path">{{ conflict.path }}</p>
        <p v-if="conflict.incoming !== conflict.existing">{{ t('upload.folder_kind_conflict') }}</p>
        <label><input v-model="all" type="checkbox" /> {{ t('upload.folder_apply_all') }}</label>
        <div class="fe-folder-upload-actions">
          <button v-if="conflict.incoming === conflict.existing" type="button" class="fe-btn" @click="emit('decide', 'replace', all)">{{ t(conflict.incoming === 'dir' ? 'upload.folder_merge' : 'upload.folder_replace') }}</button>
          <button type="button" class="fe-btn fe-btn--primary" @click="emit('decide', 'keep-both', all)">{{ t('upload.folder_keep_both') }}</button>
          <button type="button" class="fe-btn" @click="emit('decide', 'skip', all)">{{ t('upload.folder_skip') }}</button>
        </div>
      </section>
      <ul class="fe-folder-upload-rows">
        <li v-for="entry in rows" :key="entry.path">
          <span class="fe-folder-upload-path">{{ entry.path }}</span>
          <span v-if="entry.status === 'running'">{{ Math.round(entry.percent) }}%</span>
          <p v-if="entry.error" class="fe-form__error">{{ errorText(entry.error) }}</p>
        </li>
      </ul>
      <p v-if="counts.failed > 100">{{ t('upload.folder_error_limit') }}</p>
    </template>
    <template #actions>
      <button v-if="scanning || batch?.running" class="fe-btn" type="button" @click="emit('stop')">{{ t('upload.folder_stop') }}</button>
      <button v-if="!scanning && batch && !batch.running && (counts.failed || counts.pending)" class="fe-btn fe-btn--primary" type="button" @click="emit('retry')">{{ t('upload.folder_retry') }}</button>
      <button v-if="!scanning && !batch?.running" class="fe-btn" type="button" @click="emit('forget')">{{ t('upload.folder_finish') }}</button>
      <button v-if="!conflict" class="fe-btn" type="button" @click="emit('close')">{{ t('upload.folder_hide') }}</button>
    </template>
  </Modal>
</template>
<style>
.fe-folder-upload-path { overflow-wrap: anywhere; }
.fe-folder-upload-conflict { border: 1px solid var(--fe-border); border-radius: 8px; padding: 12px; }
.fe-folder-upload-actions { display: flex; gap: 8px; flex-wrap: wrap; margin-top: 12px; }
.fe-folder-upload-rows { list-style: none; padding: 0; max-height: 280px; overflow: auto; }
.fe-folder-upload-rows li { padding: 8px 0; }
</style>
