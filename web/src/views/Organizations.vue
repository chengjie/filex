<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue';
import { useRoute, useRouter } from 'vue-router';
import { useI18n } from 'vue-i18n';
import { ChevronDown, ChevronRight, Folder, UsersRound, Pencil } from 'lucide-vue-next';
import { DataTable, type DataColumn } from '@brftech/filex-core';
import { GroupsApi, type Group, type GroupGrant } from '@/api/groups';
import { groupHierarchyPath } from '@/lib/groupHierarchy';
import { descendantGroupIds, isOrganization, organizationRows } from '@/lib/organizationTree';
import { grantPlace } from '@/lib/grantPlace';
import { extractError } from '@/api/client';
import Users from './Users.vue';
import Button from '@/components/ui/Button.vue';
import Input from '@/components/ui/Input.vue';
import Badge from '@/components/ui/Badge.vue';
import Spinner from '@/components/ui/Spinner.vue';

const { t } = useI18n();
const route = useRoute();
const router = useRouter();
const groups = ref<Group[]>([]);
const loading = ref(true);
const error = ref('');
const search = computed({ get: () => typeof route.query.q === 'string' ? route.query.q : '',
  set: value => { void router.replace({ query: { ...route.query, q: value || undefined } }); } });
const selected = computed(() => typeof route.query.group === 'string' ? route.query.group : 'all');
const includeChildren = computed(() => route.query.children !== '0');
const tab = computed(() => route.query.tab === 'grants' && current.value ? 'grants' : 'members');
const current = computed(() => groups.value.find(g => String(g.id) === selected.value));
const collapsed = ref(new Set<number>());
const count = ref(0);
const grants = ref<GroupGrant[]>([]);
const grantsLoading = ref(false);
const grantsError = ref('');
let request = 0;
const organizations = computed(() => groups.value.filter(g => isOrganization(g, groups.value)));
const manualGroups = computed(() => groups.value.filter(g => !isOrganization(g, groups.value)));
const organizationIds = computed(() => organizations.value.map(g => g.id));
const scopeIds = computed(() => current.value
  ? includeChildren.value ? descendantGroupIds(current.value.id, groups.value) : [current.value.id]
  : undefined);
const path = computed(() => current.value ? groupHierarchyPath(current.value, groups.value) : '');
const title = computed(() => current.value?.name ?? t(selected.value === 'unassigned' ? 'filexnasOrganizations.unassigned' : 'filexnasOrganizations.all'));
const returnQuery = computed(() => ({ origin: 'organizations', organization: selected.value,
  children: includeChildren.value ? undefined : '0', orgSearch: search.value || undefined,
  orgTab: tab.value === 'grants' ? 'grants' : undefined }));
const hasChildren = (id: number) => groups.value.some(g => g.filexnas_parent_id === id);
const treeRows = computed(() => {
  const term = search.value.trim().toLocaleLowerCase();
  const rows = organizationRows(organizations.value);
  const hidden = new Set<number>();
  return rows.filter(({ group }) => {
    if (term) return groupHierarchyPath(group, groups.value).toLocaleLowerCase().includes(term);
    const parentHidden = group.filexnas_parent_id != null && (hidden.has(group.filexnas_parent_id) || collapsed.value.has(group.filexnas_parent_id));
    if (parentHidden) hidden.add(group.id);
    return !parentHidden;
  });
});
const shownManual = computed(() => manualGroups.value.filter(g => g.name.toLocaleLowerCase().includes(search.value.trim().toLocaleLowerCase())));
async function load() {
  loading.value = true;
  error.value = '';
  try { groups.value = await GroupsApi.list(); }
  catch (e) { error.value = extractError(e, t('errors.loadFailed')); }
  finally { loading.value = false; }
}
onMounted(load);
function select(group: string) {
  void router.replace({ query: { ...route.query, group, q: undefined, tab: undefined } });
}
function toggle(id: number) {
  const next = new Set(collapsed.value);
  if (next.has(id)) next.delete(id); else next.add(id);
  collapsed.value = next;
}
function edit() {
  if (current.value) void router.push({ name: 'groups.edit', params: { id: current.value.id }, query: returnQuery.value });
}
async function loadGrants() {
  const seq = ++request;
  grants.value = [];
  grantsError.value = '';
  grantsLoading.value = false;
  if (tab.value !== 'grants' || !current.value) return;
  grantsLoading.value = true;
  try {
    const detail = await GroupsApi.get(current.value.id);
    if (seq === request) grants.value = detail.grants;
  } catch (e) {
    if (seq === request) grantsError.value = extractError(e, t('errors.loadFailed'));
  } finally { if (seq === request) grantsLoading.value = false; }
}
watch([() => current.value?.id, tab], loadGrants, { immediate: true });
const grantColumns = computed<DataColumn<GroupGrant>[]>(() => [
  { id: 'path', label: t('common.path'), width: 280 },
  { id: 'level', label: t('groups.levelColumn'), width: 140 },
  { id: 'source', label: t('filexnasOrganizations.grantSource'), width: 220 },
]);
function viewSource(id: number) {
  void router.replace({ query: { ...route.query, group: String(id), tab: 'grants' } });
}
</script>

<template>
  <div class="space-y-5">
    <h1 class="text-xl font-semibold flex items-center gap-2">
      <UsersRound class="h-5 w-5" />{{ t('filexnasOrganizations.title') }}
    </h1>
    <div
      v-if="loading"
      class="text-center p-6"
    >
      <Spinner />
    </div>
    <div
      v-else-if="error"
      role="alert"
      class="space-y-3"
    >
      <p>{{ error }}</p><Button @click="load">
        {{ t('common.refresh') }}
      </Button>
    </div>
    <div
      v-else
      class="organization-layout"
    >
      <aside
        class="organization-sidebar"
        :aria-label="t('filexnasOrganizations.tree')"
      >
        <Input
          v-model="search"
          type="search"
          :placeholder="t('filexnasOrganizations.search')"
          :aria-label="t('filexnasOrganizations.search')"
          data-testid="organization-search"
        />
        <nav
          class="mt-4 space-y-1"
          :aria-label="t('filexnasOrganizations.tree')"
        >
          <button
            class="organization-node"
            :aria-current="selected === 'all' ? 'true' : undefined"
            @click="select('all')"
          >
            <UsersRound class="h-4 w-4 shrink-0" />{{ t('filexnasOrganizations.all') }}
          </button>
          <div
            v-for="{ group, depth } in treeRows"
            :key="group.id"
            class="organization-branch"
            :style="{ paddingInlineStart: `${Math.min(depth, 6) * 12}px` }"
          >
            <button
              v-if="hasChildren(group.id)"
              class="organization-toggle"
              :aria-label="t(collapsed.has(group.id) ? 'filexnasOrganizations.expand' : 'filexnasOrganizations.collapse', { name: group.name })"
              :aria-expanded="!collapsed.has(group.id)"
              @click="toggle(group.id)"
            >
              <ChevronRight
                v-if="collapsed.has(group.id)"
                class="h-4 w-4"
              /><ChevronDown
                v-else
                class="h-4 w-4"
              />
            </button>
            <span
              v-else
              class="w-6 shrink-0"
            />
            <button
              class="organization-node"
              :data-testid="`organization-${group.id}`"
              :aria-current="selected === String(group.id) ? 'true' : undefined"
              @click="select(String(group.id))"
            >
              <Folder class="h-4 w-4 shrink-0" /><span class="break-words min-w-0">{{ group.name }}</span>
            </button>
          </div>
          <p
            v-if="shownManual.length"
            class="text-xs text-zinc-500 pt-5 pb-2"
          >
            {{ t('filexnasOrganizations.manual') }}
          </p>
          <button
            v-for="group in shownManual"
            :key="group.id"
            class="organization-node"
            :data-testid="`organization-${group.id}`"
            :aria-current="selected === String(group.id) ? 'true' : undefined"
            @click="select(String(group.id))"
          >
            <UsersRound class="h-4 w-4 shrink-0" /><span class="break-words min-w-0">{{ group.name }}</span>
          </button>
          <div class="pt-5">
            <button
              class="organization-node"
              :aria-current="selected === 'unassigned' ? 'true' : undefined"
              data-testid="organization-unassigned"
              @click="select('unassigned')"
            >
              {{ t('filexnasOrganizations.unassigned') }}
            </button>
          </div>
        </nav>
      </aside>
      <section class="min-w-0 space-y-4">
        <p
          v-if="selected !== 'all' && selected !== 'unassigned' && !current"
          role="status"
          class="text-sm text-zinc-500"
        >
          {{ t('filexnasOrganizations.missing') }}
        </p>
        <p
          v-if="path"
          class="text-xs text-zinc-500 break-words"
        >
          {{ path }}
        </p>
        <div class="flex justify-between items-center gap-3 flex-wrap">
          <h2 class="text-lg font-semibold">
            {{ title }}
          </h2>
          <Button
            v-if="current"
            variant="outline"
            size="sm"
            data-testid="organization-edit"
            @click="edit"
          >
            <Pencil class="h-4 w-4" />{{ t('common.edit') }}
          </Button>
        </div>
        <div
          class="flex gap-5 border-b border-[var(--fe-border)]"
          role="tablist"
          :aria-label="t('filexnasOrganizations.title')"
        >
          <button
            id="organization-members-tab"
            class="organization-tab"
            role="tab"
            aria-controls="organization-members"
            :aria-selected="tab === 'members'"
            @click="router.replace({ query: { ...route.query, tab: undefined } })"
          >
            {{ t('groups.membersTitle') }} <span
              v-if="tab === 'members'"
              class="text-xs"
            >{{ count }}</span>
          </button>
          <button
            v-if="current"
            id="organization-grants-tab"
            class="organization-tab"
            role="tab"
            aria-controls="organization-grants"
            :aria-selected="tab === 'grants'"
            @click="router.replace({ query: { ...route.query, tab: 'grants' } })"
          >
            {{ t('filexnasOrganizations.grants') }}
          </button>
        </div>
        <section
          v-show="tab === 'members'"
          id="organization-members"
          role="tabpanel"
          aria-labelledby="organization-members-tab"
        >
          <div
            v-if="current"
            class="flex items-center justify-between flex-wrap gap-3 mb-4"
          >
            <Button
              variant="outline"
              size="sm"
              @click="edit"
            >
              {{ t('filexnasOrganizations.editMembers') }}
            </Button>
            <label
              v-if="hasChildren(current.id)"
              class="flex items-center gap-2 text-sm"
            ><input
              type="checkbox"
              :checked="includeChildren"
              data-testid="organization-descendants"
              @change="router.replace({ query: { ...route.query, children: includeChildren ? '0' : undefined } })"
            />{{ t('filexnasOrganizations.descendants') }}</label>
          </div>
          <Users
            embedded
            :scope-ids="scopeIds"
            :organization-ids="organizationIds"
            :unassigned="selected === 'unassigned'"
            :search="search"
            :return-query="returnQuery"
            @count="count = $event"
          />
        </section>
        <section
          v-if="tab === 'grants'"
          id="organization-grants"
          role="tabpanel"
          aria-labelledby="organization-grants-tab"
          class="space-y-4"
        >
          <Badge tone="zinc">
            {{ t('filexnasOrganizations.readOnly') }}
          </Badge>
          <p class="text-sm text-zinc-500">
            {{ t('filexnasOrganizations.inheritance') }}
          </p>
          <p
            v-if="grantsError"
            role="alert"
          >
            {{ grantsError }} <Button
              variant="outline"
              size="sm"
              @click="loadGrants"
            >
              {{ t('common.refresh') }}
            </Button>
          </p>
          <DataTable
            v-else
            table-id="admin.organizations.grants"
            :columns="grantColumns"
            :rows="grants"
            :loading="grantsLoading"
            :empty="t('groups.noFolders')"
            row-key="id"
          >
            <template #cell-path="{ row }">
              <span class="tbl-mono"><bdi>{{ grantPlace(row as GroupGrant, t) }}</bdi></span>
            </template>
            <template #cell-level="{ row }">
              <Badge tone="zinc">
                {{ t(`groups.level.${(row as GroupGrant).level}`) }}
              </Badge>
            </template>
            <template #cell-source="{ row }">
              <button
                v-if="(row as GroupGrant).inherited_from_id"
                class="text-[var(--fe-brand)] underline"
                @click="viewSource((row as GroupGrant).inherited_from_id!)"
              >
                {{ t('filexnasHierarchy.inheritedFrom', { name: (row as GroupGrant).inherited_from_name }) }}
              </button><span v-else>{{ t('filexnasOrganizations.direct') }}</span>
            </template>
          </DataTable>
        </section>
      </section>
    </div>
  </div>
</template>

<style scoped>
.organization-layout { display: grid; grid-template-columns: 240px minmax(0, 1fr); gap: 24px; }
.organization-sidebar { border-inline-end: 1px solid var(--fe-border); padding-inline-end: 16px; min-width: 0; }
.organization-branch { display: flex; align-items: center; min-width: 0; }
.organization-node { display: flex; align-items: center; gap: 8px; padding: 10px 8px; border-radius: 6px; width: 100%; min-width: 0; text-align: start; font-size: 14px; }
.organization-node:hover { background: var(--fe-bg-hover); }
.organization-node[aria-current='true'] { background: var(--fe-bg-selected); color: var(--fe-brand); }
.organization-toggle { flex-shrink: 0; width: 24px; min-height: 40px; display: grid; place-items: center; }
.organization-tab { padding: 8px 0 12px; border-bottom: 2px solid transparent; }
.organization-tab[aria-selected='true'] { color: var(--fe-brand); border-bottom-color: var(--fe-brand); }
@media (max-width: 900px) { .organization-layout { grid-template-columns: 190px minmax(0, 1fr); gap: 16px; } }
@media (max-width: 640px) { .organization-layout { grid-template-columns: minmax(0, 1fr); } .organization-sidebar { border-inline-end: none; padding-inline-end: 0; border-bottom: 1px solid var(--fe-border); padding-bottom: 16px; } }
</style>
