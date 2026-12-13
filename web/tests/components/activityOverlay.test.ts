import { mount, flushPromises } from '@vue/test-utils';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { createI18n } from 'vue-i18n';
import { createMemoryHistory, createRouter } from 'vue-router';
import { createPinia } from 'pinia';
import Editor from '@/views/Editor.vue';
import en from '@/locales/en.json';

afterEach(() => vi.restoreAllMocks());
describe('app file overlay', () => {
  it.each(['viewer', 'editor', '', 'unlisted'])('preserves the page and uses %s permissions', async (perm) => {
    const path = 'main://design/notes.txt';
    vi.spyOn(globalThis, 'fetch').mockImplementation(async (input) => {
      const url = String(input);
      const body = url.includes('plugins/actions') ? { views: [] } : url.includes('action=index') ? { files: perm === 'unlisted' ? [] : [{path,basename:'notes.txt',type:'file',extension:'txt',perm}], perm } : {};
      return new Response(JSON.stringify(body), { status:200,headers:{'content-type':'application/json'} });
    });
    const router = createRouter({history:createMemoryHistory(),routes:[{path:'/app/activity/feed',component:{template:'<div />'}}]});
    await router.push('/app/activity/feed?search=design');await router.isReady();
    const closeWindow = vi.spyOn(window,'close').mockImplementation(()=>{});
    document.title = 'Activity';
    const w = mount(Editor, {props:{overlayPath:path},global:{plugins:[router,createPinia(),createI18n({legacy:false,locale:'en',messages:{en}})],stubs:{PreviewModal:{name:'PreviewModal',props:['file','openMode','chromeless'],template:'<button @click="$emit(\'close\')">close</button>'}}}});
    await flushPromises();
    const modal=w.findComponent({name:'PreviewModal'});
    expect(modal.exists()).toBe(true);expect(modal.props('chromeless')).toBe(false);
    expect(modal.props('openMode')).toBe(perm==='editor'||perm===''?'edit':'view');
    expect(modal.props('file').path).toBe(path);
    await modal.trigger('click');
    expect(w.emitted('close')).toHaveLength(1);expect(closeWindow).not.toHaveBeenCalled();
    expect(router.currentRoute.value.fullPath).toBe('/app/activity/feed?search=design');expect(document.title).toBe('Activity');
    w.unmount();
  });
});

it('prepares the idle host once and refreshes permissions on every reopen', async () => {
  let perm = 'editor';
  const calls: string[] = [];
  vi.spyOn(globalThis, 'fetch').mockImplementation(async input => {
    const url = String(input); calls.push(url);
    return new Response(JSON.stringify(url.includes('plugins/actions') ? {views:[]} : url.includes('action=index') ? {files:[{path:'main://notes.txt',basename:'notes.txt',type:'file',extension:'txt',perm}],perm} : {}), {headers:{'content-type':'application/json'}});
  });
  const router=createRouter({history:createMemoryHistory(),routes:[{path:'/',component:{template:'<div />'}}]});
  await router.push('/'); await router.isReady();
  const w=mount(Editor,{props:{overlayPath:''},global:{plugins:[router,createPinia(),createI18n({legacy:false,locale:'en',messages:{en}})],stubs:{PreviewModal:{name:'PreviewModal',props:['openMode'],template:'<div />'}}}});
  await flushPromises();
  expect(w.findComponent({name:'PreviewModal'}).exists()).toBe(false);
  await w.setProps({overlayPath:'main://notes.txt'}); await flushPromises();
  expect(w.findComponent({name:'PreviewModal'}).props('openMode')).toBe('edit');
  await w.setProps({overlayPath:''}); perm='viewer';
  await w.setProps({overlayPath:'main://notes.txt'}); await flushPromises();
  expect(w.findComponent({name:'PreviewModal'}).props('openMode')).toBe('view');
  expect(calls.filter(u=>u.includes('capabilities'))).toHaveLength(1);
  expect(calls.filter(u=>u.includes('plugins/actions'))).toHaveLength(1);
  expect(calls.filter(u=>u.includes('action=index'))).toHaveLength(2);
  w.unmount();
});
