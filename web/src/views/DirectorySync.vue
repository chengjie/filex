<script setup lang="ts">
import { onMounted, reactive, ref, computed, watch } from 'vue';
import { useI18n } from 'vue-i18n';
import { api } from '@/api/client';
import Button from '@/components/ui/Button.vue';
import Input from '@/components/ui/Input.vue';
import Select from '@/components/ui/Select.vue';
import Toggle from '@/components/ui/Toggle.vue';
import OrgSyncPanel from '@/components/OrgSyncPanel.vue';

interface Configuration {
  issuer: string; client_id: string; organization: string; provider_id: number;
  interval_seconds: number; enabled: boolean; read_only: boolean; source_locked: boolean;
  secret_configured: boolean; encryption_ready: boolean; targets: { id: number; name: string }[];
}
const { t } = useI18n();
const config = ref<Configuration | null>(null);
const draft = reactive({ issuer: '', client_id: '', client_secret: '', organization: '', provider_id: 0, interval_seconds: 300, enabled: false });
const busy = ref(false);
const loading = ref(true);
const error = ref('');
const message = ref('');
const forbidden = ref(false);
const preview = ref<{ users: number; groups: number } | null>(null);
const statusVersion = ref(0);
const dirty = computed(() => {
  const c = config.value;
  return !!c && (draft.client_secret !== '' || draft.issuer !== c.issuer || draft.client_id !== c.client_id ||
    draft.organization !== c.organization || Number(draft.provider_id) !== c.provider_id ||
    Number(draft.interval_seconds) !== c.interval_seconds || draft.enabled !== c.enabled);
});
const targets = computed(() => config.value?.targets.map(p => ({ value: p.id, label: p.name })) ?? []);
watch(draft, () => { preview.value = null; message.value = ''; });
function report(e: unknown) {
  const response = (e as { response?: { status?: number; data?: { error?: string } } }).response;
  if (response?.status === 403) forbidden.value = true;
  const code = response?.data?.error ?? 'configuration_unavailable';
  const key = `directorySync.errors.${code}`;
  error.value = t(key) === key ? t('directorySync.errors.configuration_unavailable') : t(key);
}
async function load() {
  try {
    const c = (await api.get<Configuration>('/admin/org-sync/config')).data;
    config.value = c;
    Object.assign(draft, { issuer: c.issuer, client_id: c.client_id, client_secret: '', organization: c.organization,
      provider_id: c.provider_id || (c.targets.length === 1 ? c.targets[0].id : 0),
      interval_seconds: c.interval_seconds || 300, enabled: c.enabled });
    return true;
  } catch (e) { report(e); return false; }
  finally { loading.value = false; }
}
function payload() {
  return { ...draft, issuer: draft.issuer.trim().replace(/\/$/, ''), client_id: draft.client_id.trim(),
    organization: draft.organization.trim(), interval_seconds: Number(draft.interval_seconds), provider_id: Number(draft.provider_id) };
}
async function save() {
  busy.value = true; error.value = ''; message.value = ''; preview.value = null;
  try {
    await api.put('/admin/org-sync/config', payload());
    const loaded = await load();
    statusVersion.value++;
    if (loaded) message.value = t('directorySync.saved');
  } catch (e) { report(e); }
  finally { busy.value = false; }
}
async function testConnection() {
  busy.value = true; error.value = ''; message.value = ''; preview.value = null;
  try { preview.value = (await api.post('/admin/org-sync/test', payload(), { timeout: 130000 })).data; }
  catch (e) { report(e); }
  finally { busy.value = false; }
}
onMounted(load);
</script>

<template>
  <div class="max-w-3xl space-y-4">
    <header>
      <h1 class="text-xl font-semibold">{{ t('directorySync.title') }}</h1>
      <p class="text-sm text-zinc-500 mt-1">{{ t('directorySync.subtitle') }}</p>
    </header>
    <p v-if="forbidden" role="alert">{{ t('directorySync.platformOnly') }}</p>
    <template v-else>
      <p v-if="loading">{{ t('common.loading') }}</p>
      <p v-if="error" role="alert" class="text-sm text-rose-600">{{ error }}</p>
      <form v-if="config" class="card card-body space-y-4" :aria-busy="busy" @submit.prevent="save">
        <p v-if="config.read_only" class="text-sm text-amber-700">{{ t('directorySync.fileManaged') }}</p>
        <p v-else-if="!config.encryption_ready" class="text-sm text-amber-700">{{ t('directorySync.encryptionRequired') }}</p>
        <fieldset :disabled="busy || config.read_only" class="space-y-4">
          <div class="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <Input v-model="draft.issuer" :label="t('directorySync.issuer')" placeholder="https://casdoor.example.com"
              :hint="t('directorySync.issuerHint')" :readonly="config.source_locked" :required="draft.enabled" />
            <Input v-model="draft.organization" :label="t('directorySync.organization')" :hint="t('directorySync.organizationHint')"
              :readonly="config.source_locked" required />
            <Input v-model="draft.client_id" :label="t('directorySync.clientId')" :required="draft.enabled" autocomplete="off" />
            <Input v-model="draft.client_secret" type="password" :label="t('directorySync.clientSecret')" autocomplete="new-password"
              :placeholder="config.secret_configured ? '••••••••' : ''"
              :hint="config.secret_configured ? t('directorySync.secretSet') : t('directorySync.secretHint')" />
            <Select v-model="draft.provider_id" :options="targets" :label="t('directorySync.target')" :placeholder="t('directorySync.chooseTarget')"
              :hint="t('directorySync.targetHint')" :disabled="config.source_locked" required />
            <Input v-model="draft.interval_seconds" type="number" min="60" max="86400" step="1"
              :label="t('directorySync.interval')" :hint="t('directorySync.intervalHint')" required />
          </div>
          <p v-if="config.source_locked" class="text-sm text-zinc-500">{{ t('directorySync.sourceLocked') }}</p>
          <Toggle v-model="draft.enabled" :label="t('directorySync.enabled')" />
          <p class="text-sm text-zinc-500">{{ t('directorySync.enableHint') }}</p>
          <div v-if="!config.read_only" class="flex flex-wrap justify-between gap-3">
            <Button type="button" variant="outline" :disabled="busy" @click="testConnection">{{ t('directorySync.test') }}</Button>
            <Button type="submit" :loading="busy" :disabled="busy || !config.encryption_ready">{{ t('directorySync.save') }}</Button>
          </div>
        </fieldset>
        <p v-if="preview" role="status" class="text-sm text-emerald-700">{{ t('directorySync.preview', preview) }}</p>
        <p v-if="message" role="status" class="text-sm text-emerald-700">{{ message }}</p>
      </form>
      <OrgSyncPanel :key="statusVersion" :blocked="busy || dirty" @synced="load" />
    </template>
  </div>
</template>
