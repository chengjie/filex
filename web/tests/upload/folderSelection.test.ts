import { describe, expect, it } from 'vitest';
import { captureFolderDrop, collectDirectory, type DirectoryHandle } from '@brftech/filex-core/src/lib/folderSelection';
function fileEntry(name: string): FileSystemFileEntry {
  return { name, isFile: true, isDirectory: false, file: (ok: (f: File) => void) => ok(new File(['x'], name)) } as FileSystemFileEntry;
}
function directory(name: string, pages: FileSystemEntry[][]): FileSystemDirectoryEntry {
  return { name, isFile: false, isDirectory: true, createReader: () => {
    let page = 0;
    return { readEntries: (ok: (v: FileSystemEntry[]) => void) => ok(pages[page++] ?? []) };
  } } as FileSystemDirectoryEntry;
}
function transfer(entries: FileSystemEntry[]): DataTransfer {
  return { items: entries.map(entry => ({ kind: 'file', webkitGetAsEntry: () => entry, getAsFile: () => null })) } as unknown as DataTransfer;
}
describe('folder acquisition', () => {
  it('drains all readEntries pages and retains empty directories', async () => {
    const first = Array.from({ length: 100 }, (_, i) => fileEntry(`${i}.txt`));
    const drop = captureFolderDrop(transfer([directory('root', [first, [fileEntry('last.txt'), directory('empty', [])], []])]));
    expect(drop.hasDirectory).toBe(true);
    const entries = await drop.read();
    expect(entries).toHaveLength(103);
    expect(entries.at(-1)).toEqual({ path: 'root/empty', kind: 'dir' });
    expect(entries.some(e => e.path === 'root/last.txt')).toBe(true);
  });
  it('captures roots synchronously before the drop data becomes protected', async () => {
    const data = transfer([directory('folder', [[fileEntry('a')]]), fileEntry('loose')]);
    const captured = captureFolderDrop(data);
    Object.defineProperty(data, 'items', { value: [] });
    expect((await captured.read()).map(e => e.path)).toEqual(['folder', 'folder/a', 'loose']);
  });
  it('keeps every directory returned by the native directory picker', async () => {
    const empty: DirectoryHandle = { name: '空', kind: 'directory', async *values() {} };
    const root: DirectoryHandle = { name: '资料', kind: 'directory', async *values() {
      yield empty; yield { kind: 'file', name: 'a', getFile: async () => new File([], 'a') };
    } };
    expect((await collectDirectory(root)).map(e => e.path)).toEqual(['资料', '资料/空', '资料/a']);
  });
  it('does not continue after a reader fails', async () => {
    const broken = directory('bad', []);
    broken.createReader = () => ({ readEntries: (_ok, fail) => fail!(new DOMException('Denied', 'NotReadableError')) });
    await expect(captureFolderDrop(transfer([broken])).read()).rejects.toThrow('Denied');
  });
  it('supports cancelling traversal', async () => {
    const controller = new AbortController(); controller.abort();
    await expect(captureFolderDrop(transfer([directory('root', [])])).read(controller.signal)).rejects.toThrow();
  });
  it('does not route ordinary files through folder handling', () => {
    expect(captureFolderDrop(transfer([fileEntry('a')])).hasDirectory).toBe(false);
  });
});
