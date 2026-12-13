import type { FileApi } from '../composables/useFileApi';
import { underApiBase } from './appBase';

export function appPath(value: unknown): string {
  if (typeof value !== 'string' || value.length > 4096 || !/^[^:/\\\s]+:\/\//.test(value)) throw new Error('invalid path');
  const relative = value.slice(value.indexOf('://') + 3);
  if (relative.includes('\\') || /[\x00-\x1f]/.test(value) || relative.split('/').some(p => p === '.' || p === '..')) throw new Error('invalid path');
  return value;
}

/** Read-only, exact-path projection. Every call lists through current ACL;
 * no signed URLs, credentials or sibling names cross the frame boundary. */
export async function appThumbnails(api: FileApi, paths: unknown) {
  if (!Array.isArray(paths) || paths.length > 30) throw new Error('at most 30 paths');
  const wanted = [...new Set(paths.map(appPath))];
  const folders = new Map<string, string[]>();
  for (const path of wanted) {
    const cut = path.lastIndexOf('/');
    const folder = path.slice(0, Math.max(cut, path.indexOf('://') + 3));
    folders.set(folder, [...(folders.get(folder) ?? []), path]);
  }
  const out: Array<{path: string; mime: string; bytes: ArrayBuffer}> = [];
  for (const [folder, files] of folders) {
    try {
      const listing = await api.index(folder);
      if (listing.e2e || listing.e2e_root) continue;
      for (const n of listing.files ?? []) {
        if (!files.includes(n.path) || !n.thumb_url || n.type !== 'file') continue;
        const base = api.previewUrl('')?.split('/api/files/')[0];
        const response = await fetch(underApiBase(base, n.thumb_url), { headers: await api.authHeaders({Accept:'image/*'}), credentials:api.credentialsMode() });
        if (!response.ok) continue;
        const mime = response.headers.get('content-type')?.split(';')[0] ?? '';
        if (!['image/png','image/jpeg','image/webp','image/gif','image/avif'].includes(mime)) continue;
        const blob = await response.blob();
        if (blob.size > 2 * 1024 * 1024) continue;
        out.push({path:n.path,mime,bytes:await blob.arrayBuffer()});
      }
    } catch { /* A missing or revoked folder has no thumbnails. */ }
  }
  return out;
}
