import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import pack from '../../../language-packs/zh/filex-app.json';

let enabled = true;
beforeEach(() => {
 vi.resetModules(); localStorage.clear(); enabled = true;
 vi.stubGlobal('navigator', { languages: ['en-US'], language: 'en-US' });
 vi.stubGlobal('fetch', vi.fn(async (url: string) => {
  if (url.endsWith('/api/public/branding')) return {ok:true,json:async()=>({locales:enabled?['en','tr','zh']:['en','tr'],ui_locales:enabled?[{code:'zh',source:'plugin',plugin:pack.name}]:[]})};
  if (enabled && url.endsWith('/api/public/ui-locales/zh')) return {ok:true,json:async()=>({code:'zh',strings:pack.ui_locales.zh})};
  return {ok:false,status:404,json:async()=>({})};
 }));
});
afterEach(() => {vi.unstubAllGlobals();localStorage.clear();});

it('loads the standalone manifest for existing saved Chinese preferences and both interface catalogues', async () => {
 localStorage.setItem('filex.locale','zh-CN');
 const mod = await import('@/i18n');
 await mod.loadOfferedLocales();
 await vi.waitFor(()=>expect(mod.i18n.global.t('common.save')).toBe('保存'));
 expect(mod.chosenLocale()).toBe('zh');
 const core = await import('@brftech/filex-core');
 expect(core.BUILTIN_LOCALES).toEqual(['en','tr']);
 expect(core.localeTable('zh-CN')['ctx.download']).toBe('下载');
 expect(core.localeTable('zh-Hans')['ctx.download']).toBe('下载');
 expect(mod.i18n.global.t('directorySync.title')).toBe(pack.ui_locales.zh['directorySync.title']);
 const {t}=core.useLocale(()=> 'zh');
 expect(t('access.detail.days',{days:3})).toBe('3 天');
 const en = core.localeTable('en');
 const untranslated = Object.keys(en).find(k => !(k in pack.ui_locales.zh))!;
 expect(untranslated).toBeTruthy();
 expect(core.localeTable('zh')[untranslated]).toBe(en[untranslated]);
});

it('removes Chinese when disabled, preserves the preference, and restores it when reinstalled', async () => {
 localStorage.setItem('filex.locale','zh-CN');
 const mod=await import('@/i18n');
 await mod.loadOfferedLocales();
 await vi.waitFor(()=>expect(mod.i18n.global.t('common.save')).toBe('保存'));
 enabled=false; await mod.loadOfferedLocales();
 expect(mod.chosenLocale()).toBe('en');
 expect(mod.i18n.global.t('common.save')).toBe('Save');
 expect(localStorage.getItem('filex.locale')).toBe('zh-CN');
 enabled=true; await mod.loadOfferedLocales();
 await vi.waitFor(()=>expect(mod.i18n.global.t('common.save')).toBe('保存'));
});

it('shows the Chinese sentence supplied by the server without translating it again', async () => {
 const {notificationText}=await import('@brftech/filex-core/src/lib/notificationText');
 const result=notificationText({event:'file.uploaded',title:'新文件：报告.pdf',body:'公共/报告.pdf'});
 expect(result).toEqual({title:'新文件：报告.pdf',body:'公共/报告.pdf'});
});
