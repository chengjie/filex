import { afterEach, describe, expect, it } from 'vitest';
import { mount } from '@vue/test-utils';
import ListView from '@brftech/filex-core/src/components/ListView.vue';
import { folderColumnStore, __resetViewPrefs } from '@brftech/filex-core/src/lib/viewPrefs';
import { hitToNode } from '@brftech/filex-core/src/lib/searchHit';
import { teardownDom } from '../helpers/teardown';

const file = { path: 'docs://a.txt', basename: 'a.txt', type: 'file' as const, owner_id: 1, owner_name: 'Alice' };
afterEach(async () => { await teardownDom(); __resetViewPrefs(); });

describe('file list updater', () => {
  it.each([
    [{ last_actor_id: 2, last_actor_name: 'Bob' }, 'Bob'],
    [{ last_actor_id: 2, last_actor_self: true }, 'You'],
    [{}, 'System'],
    [{ last_actor_id: 2 }, 'Unknown'],
  ])('shows attribution independently from ownership: %j', (actor, label) => {
    const w = mount(ListView, { props: { files: [{ ...file, ...actor }], selected: new Set<string>(), locale: 'en' } });
    expect(w.find('.fe-list__head').text()).toContain('Updated by');
    expect(w.find('.fe-list__row .fe-list__col--updater').text()).toBe(label);
    expect(w.find('.fe-list__row').text()).toContain('Alice');
  });

  it('preserves the actor on search results', () => {
    const node = hitToNode({ path: 'a.txt', last_actor_id: 2, last_actor_name: 'Bob', last_actor_self: true }, 'docs');
    expect(node).toMatchObject({ last_actor_id: 2, last_actor_name: 'Bob', last_actor_self: true });
  });

  it('can hide the updater for a folder without changing another folder', () => {
    const columns = folderColumnStore(() => 'docs://one');
    columns.setHidden('updated_by', true);
    const w = mount(ListView, { props: { files: [file], selected: new Set<string>(), locale: 'en', folderKey: 'docs://one' } });
    expect(w.find('.fe-list__row .fe-list__col--updater').exists()).toBe(false);
    expect(folderColumnStore(() => 'docs://two').hidden('updated_by')).toBe(false);
  });

  it('keeps the trash focused on the deleter', () => {
    const w = mount(ListView, { props: { files: [file], selected: new Set<string>(), locale: 'en', trash: true } });
    expect(w.find('.fe-list__row .fe-list__col--updater').exists()).toBe(false);
  });
});
