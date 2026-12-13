/** Browser-selected entries, including directories with no children. Files are
 * kept as File objects; traversal never reads their contents into memory. */
export interface SelectedUpload {
  path: string;
  kind: 'file' | 'dir';
  file?: File;
}

export function selectedFolderFiles(files: File[]): SelectedUpload[] {
  return files.map(file => ({ path: file.webkitRelativePath, kind: 'file', file }));
}

export interface DirectoryHandle {
  kind: 'directory';
  name: string;
  values(): AsyncIterable<DirectoryHandle | { kind: 'file'; name: string; getFile(): Promise<File> }>;
}

export async function collectDirectory(handle: DirectoryHandle, signal?: AbortSignal): Promise<SelectedUpload[]> {
  const entries: SelectedUpload[] = [];
  async function walk(dir: DirectoryHandle, path: string) {
    signal?.throwIfAborted();
    entries.push({ path, kind: 'dir' });
    for await (const child of dir.values()) {
      signal?.throwIfAborted();
      const next = `${path}/${child.name}`;
      if (child.kind === 'directory') await walk(child, next);
      else entries.push({ path: next, kind: 'file', file: await child.getFile() });
    }
  }
  await walk(handle, handle.name);
  return entries;
}

/** Must be called in the drop event, before awaiting: the drag data store is
 * protected again after that event returns. Readers can then run asynchronously.
 * readEntries is paged (Chromium commonly returns 100); keep reading to []. */
export function captureFolderDrop(data: DataTransfer): { hasDirectory: boolean; read(signal?: AbortSignal): Promise<SelectedUpload[]> } {
  const items = Array.from(data.items ?? []).filter(item => item.kind === 'file');
  const roots = items.map(item => ({ entry: item.webkitGetAsEntry?.(), file: item.getAsFile() }));
  return {
    hasDirectory: roots.some(root => root.entry?.isDirectory),
    async read(signal) {
      const result: SelectedUpload[] = [];
      async function walk(entry: FileSystemEntry, path: string): Promise<void> {
        signal?.throwIfAborted();
        if (entry.isFile) {
          const file = await new Promise<File>((resolve, reject) => (entry as FileSystemFileEntry).file(resolve, reject));
          result.push({ path, kind: 'file', file });
        } else if (entry.isDirectory) {
          result.push({ path, kind: 'dir' });
          const reader = (entry as FileSystemDirectoryEntry).createReader();
          for (;;) {
            signal?.throwIfAborted();
            const page = await new Promise<FileSystemEntry[]>((resolve, reject) => reader.readEntries(resolve, reject));
            if (!page.length) break;
            for (const child of page) await walk(child, `${path}/${child.name}`);
          }
        } else throw new Error('Unsupported filesystem entry');
      }
      for (const root of roots) {
        signal?.throwIfAborted();
        if (root.entry) await walk(root.entry, root.entry.name);
        else if (root.file) result.push({ path: root.file.name, kind: 'file', file: root.file });
        else throw new Error('Unable to read dropped entry');
      }
      return result;
    },
  };
}
