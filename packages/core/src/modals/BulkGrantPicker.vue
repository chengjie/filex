<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue';
import type { FileApi, Grant, PermissionsResponse } from '../composables/useFileApi';
import { useLocale } from '../composables/useLocale';
import { personName } from '../lib/personName';
import { grantGroupTree } from '../lib/grantGroupTree';
import ChoiceButtons from '../components/ChoiceButtons.vue';

type Target = { key: string; id: number; kind: 'user' | 'group'; name: string; role?: string; parent_id?: number };
type Plan = Target & { level: Grant['level']; action: 'add' | 'keep' | 'edit' };
const props = defineProps<{ api: FileApi; path: string; locale: string; disabled: boolean; directAdd?: boolean }>();
const emit = defineEmits<{ busy: [value: boolean]; updated: [value: PermissionsResponse] }>();
const { t } = useLocale(() => props.locale);
const pickerOpen = ref(false);
const expanded = ref(new Set<number>());
const rows = computed(() => props.directAdd && tab.value === 'group'
  ? grantGroupTree(results.value, query.value, expanded.value)
  : results.value.map(t => ({ ...t, depth: 0, hasChildren: false, expanded: false })));
async function addDirect() {
  await preview();
  if (plan.value && !needsOwner.value) await submit();
}

const query = ref('');
const tab = ref<'group' | 'user'>('group');
const selected = ref<Target[]>([]);
const results = ref<Target[]>([]);
const searching = ref(false);
const searchError = ref('');
const error = ref('');
const busy = ref(false);
const level = ref<Grant['level']>('viewer');
const plan = ref<Plan[] | null>(null);
const outcome = ref<{ name: string; status: string }[]>([]);
const ownerConfirmed = ref(false);
let request = 0;
let timer: ReturnType<typeof setTimeout> | undefined;
const choices = computed(() => ['viewer', 'editor', 'owner'].map(value => ({ value, label: t(`access.ui.level_${value}`) })));
const needsOwner = computed(() => plan.value?.some(p => p.action === 'add' && p.kind === 'group' && p.level === 'owner'));
function invalidate() { plan.value = null; ownerConfirmed.value = false; error.value = ''; }
function toggle(target: Target) {
  if (busy.value) return;
  selected.value = selected.value.some(x => x.key === target.key) ? selected.value.filter(x => x.key !== target.key) : [...selected.value, target];
  invalidate();
}
function switchTab(value: 'group' | 'user') {
  if (tab.value === value) return;
  tab.value = value;
  query.value = '';
}
watch([query, tab], () => {
  const seq = ++request;
  clearTimeout(timer);
  results.value = []; searchError.value = ''; searching.value = true;
  timer = setTimeout(async () => {
    try {
      const targets: Target[] = tab.value === 'group'
        ? ((await props.api.searchGroups(props.directAdd ? '' : query.value.trim(), !!props.directAdd)).groups ?? []).map(g => ({ key: `group:${g.id}`, id: g.id, name: g.name, parent_id: g.parent_id, kind: 'group' }))
        : ((await props.api.searchUsers(query.value.trim())).users ?? []).map(u => ({ key: `user:${u.id}`, id: u.id, name: personName(u), role: u.role, kind: 'user' }));
      if (seq === request) results.value = targets;
    } catch (e) { if (seq === request) searchError.value = String(e instanceof Error ? e.message : e); }
    finally { if (seq === request) searching.value = false; }
  }, 180);
}, { immediate: true });
watch(level, invalidate);
watch(() => props.path, () => { selected.value = []; outcome.value = []; invalidate(); });
onBeforeUnmount(() => { ++request; clearTimeout(timer); });
const rank = { viewer: 1, editor: 2, owner: 3 };
function matches(g: Grant, target: Target) { return target.kind === 'group' ? g.kind === 'group' && g.group_id === target.id : g.kind !== 'group' && g.user_id === target.id; }
function buildPlan(snapshot: PermissionsResponse): Plan[] {
  if (!snapshot.storage_rbac) throw new Error(t('access.bulk.rbac'));
  return selected.value.map(target => {
    const wanted = target.role === 'viewer' ? 'viewer' : level.value;
    const direct = snapshot.direct.filter(g => matches(g, target));
    const inherited = snapshot.inherited.filter(g => matches(g, target));
    const highest = [...direct, ...inherited].sort((a, b) => rank[b.level] - rank[a.level])[0];
    const action = highest && rank[highest.level] >= rank[wanted] ? 'keep' : direct.length ? 'edit' : 'add';
    return { ...target, level: action === 'keep' ? highest.level : wanted, action };
  });
}
async function snapshot() { const data = await props.api.listPermissions(props.path); emit('updated', data); return data; }
function setBusy(value: boolean) { busy.value = value; emit('busy', value); }
async function preview() {
  if (busy.value || props.disabled || !selected.value.length) return;
  setBusy(true); error.value = ''; outcome.value = []; ownerConfirmed.value = false;
  try { plan.value = buildPlan(await snapshot()); pickerOpen.value = false; }
  catch (e) { plan.value = null; error.value = String(e instanceof Error ? e.message : e); }
  finally { setBusy(false); }
}
async function submit() {
  if (busy.value || props.disabled || !plan.value || (needsOwner.value && !ownerConfirmed.value)) return;
  setBusy(true); error.value = ''; outcome.value = [];
  try {
    const latest = buildPlan(await snapshot());
    if (JSON.stringify(latest) !== JSON.stringify(plan.value)) {
      plan.value = latest; ownerConfirmed.value = false; error.value = t('access.bulk.changed'); return;
    }
    const completed = new Set<string>();
    for (const item of latest) {
      try {
        // Refresh before each independent request. Never use add (an upsert)
        // to deliberately overwrite an existing direct grant.
        const current = buildPlan(await snapshot()).find(p => p.key === item.key)!;
        if (current.action !== item.action || current.level !== item.level) throw new Error(t('access.bulk.changed'));
        if (item.action === 'add') {
          await props.api.addPermission({ path: props.path, level: item.level, ...(item.kind === 'group' ? { group_id: item.id } : { user_id: item.id }) });
        }
        completed.add(item.key);
        outcome.value.push({ name: item.name, status: t(`access.bulk.${item.action === 'add' ? 'success' : item.action}`) });
      } catch (e) {
        outcome.value.push({ name: item.name, status: `${t('access.bulk.failed')}: ${e instanceof Error ? e.message : String(e)}` });
        // Stop on failure: later targets remain selected for explicit retry.
        break;
      }
    }
    selected.value = selected.value.filter(p => !completed.has(p.key));
    plan.value = null; ownerConfirmed.value = false;
    await snapshot();
  } catch (e) { error.value = String(e instanceof Error ? e.message : e); }
  finally { setBusy(false); }
}
</script>

<template>
  <div class="fe-share__bulk" :class="{ 'fe-share__bulk--direct': directAdd }" data-testid="share-bulk">
    <fieldset :disabled="busy || disabled" class="fe-share__bulk-fields">
      <button v-if="!directAdd" type="button" class="fe-share__btn fe-share__bulk-trigger" data-testid="bulk-picker-toggle" :aria-expanded="pickerOpen" @click="pickerOpen = !pickerOpen">{{ t('access.bulk.choose') }}<span aria-hidden="true">⌄</span></button>
      <div v-show="directAdd || pickerOpen" class="fe-share__bulk-picker" data-testid="bulk-picker">
        <div class="fe-share__bulk-tabs">
          <button type="button" class="fe-share__btn" :aria-pressed="tab === 'group'" data-testid="bulk-groups" @click="switchTab('group')">{{ t(directAdd ? 'access.ui.group' : 'access.bulk.groups') }}</button>
          <button type="button" class="fe-share__btn" :aria-pressed="tab === 'user'" data-testid="bulk-users" @click="switchTab('user')">{{ t('access.bulk.users') }}</button>
        </div>
        <input v-model="query" class="fe-share__input" type="search" :placeholder="t('access.bulk.search')" :aria-label="t('access.bulk.search')" data-testid="bulk-search" />
        <div class="fe-share__bulk-options">
          <p v-if="searching" role="status">{{ t('access.ui.loading') }}</p>
          <p v-else-if="searchError" role="alert">{{ searchError }}</p>
          <p v-else-if="!rows.length" class="fe-share__hint">{{ t('access.bulk.empty') }}</p>
          <div v-for="target in rows" :key="target.key" class="fe-share__bulk-tree-row" :style="{ paddingInlineStart: `${target.depth * 16}px` }">
            <button v-if="target.hasChildren" type="button" class="fe-share__bulk-arrow" :aria-label="target.name" :aria-expanded="target.expanded" @click="expanded.has(target.id) ? expanded.delete(target.id) : expanded.add(target.id)">{{ target.expanded ? '⌄' : '›' }}</button>
            <span v-else-if="directAdd && tab === 'group'" class="fe-share__bulk-arrow"></span>
            <label class="fe-share__bulk-option" :class="{ 'is-selected': selected.some(p => p.key === target.key) }">
              <input type="checkbox" :data-testid="`bulk-target-${target.key}`" :checked="selected.some(p => p.key === target.key)" @change="toggle(target)" />
              <span>{{ target.name }}</span>
            </label>
          </div>
        </div>
        <p v-if="!directAdd || tab === 'user'" class="fe-share__hint">{{ t('access.bulk.limit') }}</p>
        <div v-if="!directAdd" class="fe-share__bulk-footer"><span class="fe-share__hint">{{ t('access.bulk.selected') }} {{ selected.length }}</span><button type="button" class="fe-share__btn" data-testid="bulk-picker-done" @click="pickerOpen = false">{{ t('access.bulk.done') }}</button></div>
      </div>
      <div v-if="directAdd || selected.length" class="fe-share__bulk-selection">
        <p v-if="directAdd" class="fe-share__hint" role="status" data-testid="bulk-selected-count">{{ t('access.bulk.selected') }} {{ selected.length }}</p>
        <div v-if="selected.length" class="fe-share__bulk-chips">
          <button v-for="target in selected" :key="target.key" type="button" class="fe-share__bulk-chip" :aria-label="`${t('access.ui.remove')} ${target.name}`" @click="toggle(target)">{{ target.name }} <span class="fe-share__kind">{{ t(target.kind === 'group' ? 'access.ui.group' : 'access.bulk.users') }}</span><span aria-hidden="true">×</span></button>
        </div>
      </div>
      <div class="fe-share__bulk-add">
        <div class="fe-share__bulk-level">
          <ChoiceButtons :options="choices" :model-value="level" segmented :disabled="busy || disabled" testid="bulk-level" testid-prefix="bulk-level" @update:model-value="v => level = v as Grant['level']" />
          <p v-if="directAdd" class="fe-share__hint">{{ t(`access.ui.level_${level}_desc`) }}</p>
        </div>
        <button v-if="directAdd" type="button" class="fe-share__btn fe-share__btn--primary" data-testid="bulk-add" :disabled="!selected.length" @click="addDirect">{{ busy ? t('access.ui.loading') : t('access.ui.add') }}<span v-if="selected.length"> ({{ selected.length }})</span></button>
      </div>
      <div v-if="!directAdd" class="fe-share__bulk-footer">
        <p class="fe-share__hint">{{ t('access.bulk.rules') }}</p>
        <button type="button" class="fe-share__btn fe-share__btn--primary" data-testid="bulk-preview" :disabled="!selected.length" @click="preview">{{ t('access.bulk.preview') }}</button>
      </div>
    </fieldset>
    <div v-if="plan && (!directAdd || needsOwner)" class="fe-share__bulk-preview" data-testid="bulk-plan">
      <p v-if="!directAdd" class="fe-share__bulk-path">{{ path }}</p>
      <div v-for="item in (directAdd ? [] : plan)" :key="item.key" class="fe-share__row"><span class="fe-share__person">{{ item.name }}</span><span>{{ t(`access.bulk.${item.action}`) }} · {{ t(`access.ui.level_${item.level}`) }}</span></div>
      <label v-if="needsOwner" class="fe-share__bulk-option"><input v-model="ownerConfirmed" :disabled="busy" type="checkbox" data-testid="bulk-owner-confirm" />{{ t('access.bulk.owner') }}</label>
      <div class="fe-share__inviterow">
        <button type="button" class="fe-share__btn" :disabled="busy" @click="invalidate">{{ t('common.cancel') }}</button>
        <button type="button" class="fe-share__btn fe-share__btn--primary" data-testid="bulk-submit" :disabled="busy || disabled || (needsOwner && !ownerConfirmed)" @click="submit">{{ t('access.bulk.submit') }}</button>
      </div>
    </div>
    <p v-if="error" role="alert">{{ error }}</p>
    <ul v-if="outcome.length" aria-live="polite" data-testid="bulk-outcome"><li v-for="(row, i) in outcome" :key="i">{{ row.name }} — {{ row.status }}</li></ul>
  </div>
</template>
