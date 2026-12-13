import pack from '../../../language-packs/zh/filex-app.json';
import en from '../../src/locales/en.json';
export const strings: Record<string, string> = pack.ui_locales.zh;
function webTable(source: Record<string, unknown>, prefix = ''): Record<string, unknown> {
 return Object.fromEntries(Object.entries(source).map(([k, v]) => [k, typeof v === 'string' ? (strings[prefix+k] ?? v) : webTable(v as Record<string, unknown>, prefix+k+'.')]));
}
export default webTable(en);
