import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { createI18n } from 'vue-i18n';
import { createMemoryHistory, createRouter } from 'vue-router';
import { DataTable } from '@brftech/filex-core';
import en from '@/locales/en.json';
import { descendantGroupIds, organizationRows } from '@/lib/organizationTree';
import { organizationReturn } from '@/lib/organizationReturn';
import type { Group } from '@/api/groups';

const { groups, api } = vi.hoisted(() => {
  const groups = [
    { id: 1, name: 'Company', directory_id: 'casdoor:company', links: [] },
    { id: 2, name: 'Service', filexnas_parent_id: 1, directory_id: 'casdoor:service', links: [] },
    { id: 3, name: 'Shenzhen', filexnas_parent_id: 2, directory_id: 'casdoor:sz', links: [] },
    { id: 4, name: 'Project', links: [] },
  ];
  return { groups, api: { list: vi.fn(async () => groups), get: vi.fn(), memberships: vi.fn(), update: vi.fn(), create: vi.fn() } };
});
vi.mock('@/api/groups', () => ({ GroupsApi: api }));
vi.mock('@/api/users', () => ({ UsersApi: { list: vi.fn(async () => ({ items: [
  { id: 10, email: 'parent@test', display_name: 'Parent member', role: 'user' },
  { id: 11, email: 'child@test', display_name: 'Child member', role: 'user' },
  { id: 12, email: 'local@test', display_name: 'Local member', role: 'admin' },
], total: 3, page: 1, page_size: 25 })) } }));
vi.mock('@/api/roles', () => ({ RolesApi: { allOverrides: vi.fn(async () => ({})), listRules: vi.fn(async () => ({ rules: [], assignments: {}, groupAssignments: {} })) } }));
import Organizations from '@/views/Organizations.vue';
const mounted: VueWrapper[] = [];
afterEach(() => { mounted.splice(0).forEach(w => w.unmount()); });
beforeEach(() => {
  setActivePinia(createPinia());
  vi.clearAllMocks();
  api.list.mockResolvedValue(groups);
  api.memberships.mockResolvedValue({ '10': [{ id: 2, name: 'Service' }], '11': [{ id: 2, name: 'Service' }, { id: 3, name: 'Shenzhen' }], '12': [{ id: 4, name: 'Project' }] });
  api.get.mockImplementation(async (id: number) => ({ group: groups.find(g => g.id === id), members: [], grants: [
    { id: 8, storage_id: 1, storage_name: 'Files', path_prefix: 'Shared', path: 'Files://Shared', is_dir: true, level: 'viewer', inherited_from_id: 1, inherited_from_name: 'Company' },
  ] }));
});
async function setup(query = '?group=2') {
  const router = createRouter({ history: createMemoryHistory(), routes: [
    { path: '/organizations', name: 'organizations', component: Organizations },
    { path: '/groups/:id', name: 'groups.edit', component: { template: '<div />' } },
    { path: '/users/:id', name: 'users.edit', component: { template: '<div />' } },
  ] });
  await router.push('/organizations' + query);
  const w = mount(Organizations, { attachTo: document.body, global: { plugins: [router, createI18n({ legacy: false, locale: 'en', messages: { en } })] } });
  mounted.push(w);
  await flushPromises();
  return { w, router };
}
function memberIDs(w: VueWrapper) {
  return w.findAllComponents(DataTable).find(t => t.props('tableId') === 'admin.organizations.users')!.props('rows').map((u: { id: number }) => u.id);
}
describe('organization and member workspace', () => {
  it('shows a hierarchy, de-duplicates descendants, and toggles direct members without assigning roles', async () => {
    const { w } = await setup();
    expect(w.get('[data-testid="organization-3"]').text()).toContain('Shenzhen');
    expect(memberIDs(w)).toEqual([10, 11]);
    await w.get('[data-testid="organization-descendants"]').setValue(false);
    await flushPromises();
    expect(memberIDs(w)).toEqual([10, 11]); // Child is also a direct member here.
    await w.get('[data-testid="organization-3"]').trigger('click');
    await flushPromises();
    expect(memberIDs(w)).toEqual([11]);
    expect(api.update).not.toHaveBeenCalled();
  });
  it('excludes descendants when the account is only in a child', async () => {
    api.memberships.mockResolvedValue({ '10': [{ id: 2 }], '11': [{ id: 3 }] });
    const { w } = await setup();
    expect(memberIDs(w)).toEqual([10, 11]);
    await w.get('[data-testid="organization-descendants"]').setValue(false);
    await flushPromises();
    expect(memberIDs(w)).toEqual([10]);
  });
  it('no department includes a member of a manual group, and failed membership reads are not unassigned', async () => {
    const { w } = await setup('?group=unassigned');
    expect(memberIDs(w)).toEqual([12]);
    w.unmount(); mounted.pop();
    api.memberships.mockRejectedValueOnce(new Error('offline'));
    const { w: failed } = await setup('?group=unassigned');
    expect(memberIDs(failed)).toEqual([]);
    expect(failed.find('[role="alert"]').exists()).toBe(true);
  });
  it('links to the existing editor with a bounded return location', async () => {
    const { w, router } = await setup('?group=2&children=0');
    await w.get('[data-testid="organization-edit"]').trigger('click');
    await flushPromises();
    expect(router.currentRoute.value.name).toBe('groups.edit');
    expect(router.currentRoute.value.params.id).toBe('2');
    expect(organizationReturn(router.currentRoute.value.query, 'groups')).toEqual({ name: 'organizations', query: { group: '2', children: '0', q: undefined, tab: undefined } });
  });
  it('only reads directory grants, and follows inherited source within the workspace', async () => {
    const { w, router } = await setup('?group=3&tab=grants');
    const pane = w.get('#organization-grants');
    expect(pane.text()).toContain('View only');
    expect(pane.text()).toContain('Company');
    expect(pane.findAll('button').filter(b => /Add|Edit|Delete/.test(b.text()))).toHaveLength(0);
    const source = pane.findAll('button').find(b => b.text().includes('Company'))!;
    await source.trigger('click'); await flushPromises();
    expect(router.currentRoute.value.query).toMatchObject({ group: '1', tab: 'grants' });
    expect(api.create).not.toHaveBeenCalled(); expect(api.update).not.toHaveBeenCalled();
  });
  it('does not show stale grants when department changes during a request', async () => {
    let resolve!: (value: unknown) => void;
    api.get.mockImplementationOnce(() => new Promise(r => { resolve = r; }));
    const { w, router } = await setup('?group=2&tab=grants');
    await router.replace({ query: { group: '3', tab: 'grants' } }); await flushPromises();
    resolve({ grants: [{ id: 99, path: 'STALE', storage_name: 'STALE', level: 'owner' }] }); await flushPromises();
    expect(w.get('#organization-grants').text()).not.toContain('STALE');
  });
  it('collapses branches, but search can find a collapsed department', async () => {
    const { w } = await setup();
    await w.get('button[aria-label="Collapse Company"]').trigger('click');
    expect(w.find('[data-testid="organization-3"]').exists()).toBe(false);
    await w.get('[data-testid="organization-search"] input').setValue('Shenzhen');
    await flushPromises();
    expect(w.find('[data-testid="organization-3"]').exists()).toBe(true);
  });
});
it('tree and descendant traversal tolerate missing parents and cycles', () => {
  const input = [{ id: 1, filexnas_parent_id: 2 }, { id: 2, filexnas_parent_id: 1 }, { id: 3, filexnas_parent_id: 99 }] as Group[];
  expect(organizationRows(input).map(r => r.group.id).sort()).toEqual([1, 2, 3]);
  expect(descendantGroupIds(1, input)).toEqual([1, 2]);
  expect(organizationReturn({ origin: 'https://evil.test' }, 'users')).toEqual({ name: 'users' });
});
