import path from 'node:path';
import { expect, it } from 'vitest';
import pack from '../../../language-packs/zh/filex-app.json';
import { checkLanguage, loadCatalogue } from '../../../scripts/i18n-validate.mjs';

it('ships a dictionary-only manifest that obeys upstream grammar and placeholder rules', () => {
 expect(pack.manifest_version).toBe(1);
 expect(pack.permissions).toEqual([]);
 for (const field of ['wasm','ui','actions','views','public_pages','settings']) expect(pack).not.toHaveProperty(field);
 const catalogue=loadCatalogue({src:path.resolve(__dirname,'../../..')});
 const result=checkLanguage('zh',pack.ui_locales.zh,catalogue,{complete:true});
 expect(result.errors).toEqual([]);
 expect(result.warnings).toEqual([]);
 expect(result.coverage.missing).toEqual([]);
 expect(result.coverage.percent).toBe(100);
 expect(pack.ui_locales.zh['directorySync.title']).toBeTruthy();
 expect(pack.ui_locales.zh['ctx.download']).toBe('下载');
 expect(pack.ui_locales.zh['server.mail.greeting']).toBeTruthy();
});
