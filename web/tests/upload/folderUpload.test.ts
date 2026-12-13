import { describe, expect, it, vi } from 'vitest';
import { createFolderUpload, runFolderUpload, type ConflictChoice, type FolderUploadApi } from '@brftech/filex-core/src/lib/folderUpload';
import { selectedFolderFiles } from '@brftech/filex-core/src/lib/folderSelection';
import type { FileNode } from '@brftech/filex-core/src/types/FileNode';

function file(path: string, content = 'content') {
  const f = new File([content], path.split('/').at(-1)!);
  Object.defineProperty(f, 'webkitRelativePath', { value: path });
  return f;
}
function fixture(choice: ConflictChoice = 'replace') {
  const dirs = new Map<string, FileNode[]>([['main://目标', []]]);
  const uploaded = new Map<string, File>();
  const api: FolderUploadApi = {
    index: vi.fn(async path => {
      if (!dirs.has(path)) throw new Error('missing directory');
      return { read_only: false, perm: 'editor', files: dirs.get(path)!.map(f => ({ ...f })) };
    }),
    newFolder: vi.fn(async (parent, name) => {
      if (!dirs.has(parent)) throw new Error('parent missing');
      const path = `${parent}/${name}`;
      dirs.set(path, []); dirs.get(parent)!.push({ basename: name, path, type: 'dir' });
    }),
    upload: vi.fn(async (f, path, precondition) => {
      const existing = dirs.get(path)?.find(n => n.basename === f.name);
      const matches = existing ? precondition === `${existing.size}:${existing.last_modified}` : precondition === 'none';
      if (!matches) throw new Error('412 PRECONDITION_FAILED');
      uploaded.set(`${path}/${f.name}`, f);
      if (!existing) dirs.get(path)!.push({ basename: f.name, path: `${path}/${f.name}`, type: 'file', size: f.size, last_modified: 123 });
    }),
    conflict: vi.fn(async () => ({ choice, all: false })), changed: vi.fn(),
  };
  const batch = (files: File[]) => createFolderUpload(selectedFolderFiles(files), 'main://目标');
  return { api, dirs, uploaded, batch };
}

describe('folder upload batches', () => {
  it('preserves Unicode hierarchy, same-named files and zero-byte files', async () => {
    const f = fixture();
    const files = [file('资料/二级/说明.txt'), file('资料/说明.txt'), file('资料/二级/空.txt', '')];
    const batch = f.batch(files); await runFolderUpload(batch, f.api);
    expect([...f.uploaded.keys()].sort()).toEqual(['main://目标/资料/二级/说明.txt', 'main://目标/资料/二级/空.txt', 'main://目标/资料/说明.txt'].sort());
    expect(batch.entries.every(e => e.status === 'done')).toBe(true);
    expect(f.api.newFolder).toHaveBeenCalledTimes(2);
  });
  it('creates an entirely empty directory tree', async () => {
    const f = fixture();
    const batch = createFolderUpload([{ path: '空/子空', kind: 'dir' }], 'main://目标');
    await runFolderUpload(batch, f.api);
    expect(f.dirs.has('main://目标/空/子空')).toBe(true);
    expect(f.api.upload).not.toHaveBeenCalled();
    expect(batch.entries.every(e => e.status === 'done')).toBe(true);
  });
  it.each(['a/../x', '/a/x', 'a//x', 'a/./x', 'a/ bad/x', 'a/dir\\name/x', 'a/\u0000/x', 'a/.versions/x'])('rejects unsafe path %j before writing', path => {
    expect(() => fixture().batch([file('good/x'), file(path)])).toThrow('upload.folder_invalid');
  });
  it('rejects ambiguous duplicate names and local encrypted markers', () => {
    expect(() => fixture().batch([file('a/x'), file('a/x')])).toThrow('upload.folder_invalid');
    expect(() => fixture().batch([file('a/.filex-e2e.json')])).toThrow('upload.folder_encrypted');
  });
  it('merges existing folders and conditionally replaces files', async () => {
    const f = fixture(); await f.api.newFolder('main://目标', 'a');
    f.dirs.get('main://目标/a')!.push({ basename: 'x', path: 'main://目标/a/x', type: 'file', size: 4, last_modified: 99 });
    const batch = f.batch([file('a/x')]); await runFolderUpload(batch, f.api);
    expect(f.api.conflict).toHaveBeenCalledTimes(2);
    expect(f.api.upload).toHaveBeenCalledWith(expect.any(File), 'main://目标/a', '4:99', expect.any(Function));
    expect(batch.entries.every(e => e.status === 'done')).toBe(true);
  });
  it('keep both renames a directory and sends every descendant to the new directory', async () => {
    const f = fixture('keep-both'); await f.api.newFolder('main://目标', 'a');
    await runFolderUpload(f.batch([file('a/sub/x')]), f.api);
    expect(f.uploaded.has('main://目标/a (1)/sub/x')).toBe(true);
    expect(f.dirs.get('main://目标/a')).toEqual([]);
  });
  it('keep both preserves extensions and reserves names for subsequent files', async () => {
    const f = fixture('keep-both');
    f.dirs.get('main://目标')!.push({ basename: 'x.txt', path: 'main://目标/x.txt', type: 'file', size: 1, last_modified: 1 });
    const batch = createFolderUpload([{ path: 'x.txt', kind: 'file', file: file('x.txt') }, { path: 'x (1).txt', kind: 'file', file: file('x (1).txt') }], 'main://目标');
    await runFolderUpload(batch, f.api);
    expect([...f.uploaded.keys()]).toEqual(['main://目标/x (1).txt', 'main://目标/x (1) (1).txt']);
  });
  it('skip directory skips its entire subtree', async () => {
    const f = fixture('skip'); await f.api.newFolder('main://目标', 'a');
    const batch = f.batch([file('a/sub/x')]); await runFolderUpload(batch, f.api);
    expect(batch.entries.every(e => e.status === 'skipped')).toBe(true);
    expect(f.api.upload).not.toHaveBeenCalled();
  });
  it('never replaces a file with a directory even if a caller requests it', async () => {
    const f = fixture();
    f.dirs.get('main://目标')!.push({ basename: 'a', path: 'main://目标/a', type: 'file' });
    const batch = f.batch([file('a/x')]); await runFolderUpload(batch, f.api);
    expect(batch.entries.every(e => e.status === 'error')).toBe(true);
    expect(f.api.upload).not.toHaveBeenCalled();
  });
  it('apply-all is scoped by incoming and existing kinds', async () => {
    const f = fixture(); await f.api.newFolder('main://目标', 'a'); await f.api.newFolder('main://目标', 'b');
    f.dirs.get('main://目标/a')!.push({ basename: 'x', path: 'main://目标/a/x', type: 'file', size: 1, last_modified: 1 });
    f.api.conflict = vi.fn(async c => ({ choice: c.incoming === 'dir' ? 'replace' : 'skip', all: true }));
    await runFolderUpload(f.batch([file('a/x'), file('b/x')]), f.api);
    expect(f.api.conflict).toHaveBeenCalledTimes(2);
    expect([...f.uploaded.keys()]).toEqual(['main://目标/b/x']);
  });
  it('retries failed parents and files, without replaying successful siblings', async () => {
    const f = fixture(); const real = f.api.newFolder;
    f.api.newFolder = vi.fn(async (parent, name) => { if (name === 'bad') throw new Error('503'); await real(parent, name); });
    const batch = f.batch([file('bad/x'), file('good/x')]); await runFolderUpload(batch, f.api);
    expect(f.uploaded.has('main://目标/good/x')).toBe(true);
    expect(f.uploaded.has('main://目标/bad/x')).toBe(false);
    f.api.newFolder = real; await runFolderUpload(batch, f.api);
    expect(batch.entries.every(e => e.status === 'done')).toBe(true);
    expect(f.api.upload).toHaveBeenCalledTimes(2);
  });
  it('does not swallow file failures and retries only the failed file', async () => {
    const f = fixture(); const upload = f.api.upload;
    f.api.upload = vi.fn(async (...args) => { if (args[0].name === 'bad') throw new Error('503'); await upload(...args); });
    const batch = f.batch([file('a/bad'), file('a/good')]); await runFolderUpload(batch, f.api);
    expect(batch.entries.find(e => e.path === 'a/bad')?.status).toBe('error');
    f.api.upload = upload; await runFolderUpload(batch, f.api);
    expect(upload).toHaveBeenCalledTimes(2);
    expect(batch.entries.every(e => e.status === 'done')).toBe(true);
  });
  it('refuses an encrypted or read-only destination without uploading', async () => {
    for (const state of [{ e2e_root: 'main://目标' }, { read_only: true }, { perm: 'viewer' }, { perm: 'none' }]) {
      const f = fixture(); f.api.index = vi.fn(async () => state);
      const batch = f.batch([file('a/x')]); await runFolderUpload(batch, f.api);
      expect(batch.entries.every(e => e.status === 'error')).toBe(true);
      expect(f.api.newFolder).not.toHaveBeenCalled(); expect(f.api.upload).not.toHaveBeenCalled();
    }
  });
  it('rejects nested encryption before sending plaintext to it', async () => {
    const f = fixture(); await f.api.newFolder('main://目标', 'a');
    const index = f.api.index; f.api.index = vi.fn(async path => path.endsWith('/a') ? { e2e: true } : index(path));
    await runFolderUpload(f.batch([file('a/x')]), f.api);
    expect(f.api.upload).not.toHaveBeenCalled();
  });
  it('stops after the in-flight file and resumes only remaining items', async () => {
    const f = fixture(); const batch = f.batch([file('a/one'), file('a/two')]); const upload = f.api.upload;
    f.api.upload = vi.fn(async (...args) => { await upload(...args); batch.cancelled = true; });
    await runFolderUpload(batch, f.api); expect(f.uploaded.size).toBe(1);
    f.api.upload = upload; await runFolderUpload(batch, f.api); expect(f.uploaded.size).toBe(2);
    expect(upload).toHaveBeenCalledTimes(2);
  });
  it('detects a file created after listing instead of overwriting it', async () => {
    const f = fixture(); const upload = f.api.upload;
    f.api.upload = vi.fn(async (...args) => {
      f.dirs.get(args[1])!.push({ basename: args[0].name, path: `${args[1]}/${args[0].name}`, type: 'file', size: 8, last_modified: 100 });
      await upload(...args);
    });
    const batch = f.batch([file('a/x')]); await runFolderUpload(batch, f.api);
    expect(batch.entries.find(e => e.kind === 'file')?.status).toBe('error');
    expect(f.uploaded.size).toBe(0);
  });
});
