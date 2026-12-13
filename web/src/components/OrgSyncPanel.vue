<script setup lang="ts">
import { onMounted, ref } from 'vue';
import { useI18n } from 'vue-i18n';
import { api } from '@/api/client';
import Button from '@/components/ui/Button.vue';
import { formatDate } from '@/lib/format';

interface Status {
  configured: boolean; running: boolean; state: string; finished_at?: string;
  last_success_at?: string; error?: string; users: number; groups: number;
  created: number; disabled: number; missing: number; protected: number; interval_seconds: number;
}
defineProps<{ blocked?: boolean }>();
const emit = defineEmits<{ synced: [] }>();
const { t, locale } = useI18n();
const status = ref<Status | null>(null);
const busy = ref(false);
const error = ref(false);
const forbidden = ref(false);
async function refresh() {
  error.value = false;
  try { status.value = (await api.get<Status>('/admin/org-sync')).data; }
  catch (e: unknown) {
    if ((e as { response?: { status: number } }).response?.status === 403) forbidden.value = true;
    else error.value = true;
  }
}
async function run() {
  busy.value = true;
  let failed = false;
  try {
    await api.post('/admin/org-sync/run', undefined, { timeout: 130000 });
    emit('synced');
  } catch { failed = true; }
  finally { await refresh(); error.value ||= failed; busy.value = false; }
}
onMounted(refresh);
</script>

<template>
  <section
    v-if="!forbidden"
    class="card card-body space-y-2"
    :aria-busy="busy"
  >
    <div class="flex flex-wrap items-center justify-between gap-3">
      <h2 class="font-semibold">
        {{ t('orgSync.title') }}
      </h2>
      <div class="flex gap-2">
        <Button
          variant="outline"
          :disabled="busy || blocked"
          @click="refresh"
        >
          {{ t('common.refresh') }}
        </Button>
        <Button
          :disabled="busy || blocked || !status?.configured || status.running"
          :loading="busy"
          @click="run"
        >
          {{ t('orgSync.run') }}
        </Button>
      </div>
    </div>
    <p
      v-if="error"
      role="alert"
    >
      {{ t('orgSync.unavailable') }}
    </p>
    <template v-if="status">
      <p role="status">
        {{ t(`orgSync.states.${busy || status.running ? 'running' : status.state || 'idle'}`) }}
      </p>
      <template v-if="status.configured || status.last_success_at">
        <p class="text-sm text-zinc-500">
          {{ t('orgSync.interval', { seconds: status.interval_seconds }) }}
        </p>
        <p
          v-if="status.last_success_at"
          class="text-sm"
        >
          {{ t('orgSync.lastSuccess', { time: formatDate(status.last_success_at, locale) }) }}
        </p>
        <p
          v-if="status.finished_at"
          class="text-sm"
        >
          {{ t('orgSync.lastAttempt', { time: formatDate(status.finished_at, locale) }) }}
        </p>
        <p
          v-if="status.error"
          role="alert"
        >
          {{ t(`orgSync.errors.${status.error}`) }}
        </p>
        <p
          v-if="status.last_success_at"
          class="text-sm"
        >
          {{ t('orgSync.counts', { users: status.users, groups: status.groups, created: status.created, disabled: status.disabled }) }}
        </p>
        <p
          v-if="status.missing || status.protected"
          class="text-sm text-amber-600"
        >
          {{ t('orgSync.review', { missing: status.missing, protected: status.protected }) }}
        </p>
      </template>
    </template>
    <p class="text-sm text-zinc-500">
      {{ t('orgSync.policy') }}
    </p>
  </section>
</template>
