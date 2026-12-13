import { E2E_MARKER_NAME } from './e2ecrypto';
import { isInternalName } from './internalPaths';
import type { FileNode } from '../types/FileNode';
import { selectedFolderFiles, type SelectedUpload } from './folderSelection';

export class FolderUploadError extends Error {
  constructor(public readonly key: 'upload.folder_invalid' | 'upload.folder_encrypted' | 'toast.read_only' | 'upload.folder_changed') {
    super(key);
  }
}

export type UploadState = 'pending' | 'running' | 'done' | 'skipped' | 'error';
export interface FolderUploadEntry extends SelectedUpload {
  status: UploadState;
  /** Actual remote path, retained through retries and parent renames. */
  destination?: string;
  error?: unknown;
  percent: number;
}
export type ConflictChoice = 'replace' | 'keep-both' | 'skip' | 'cancel';
export interface UploadConflict {
  path: string;
  incoming: 'file' | 'dir';
  existing: 'file' | 'dir';
}
export interface FolderUploadBatch {
  target: string;
  entries: FolderUploadEntry[];
  running: boolean;
  cancelled: boolean;
  policy: Map<string, ConflictChoice>;
}
interface DirectoryState {
  read_only?: boolean;
  perm?: string;
  e2e?: boolean;
  e2e_root?: string;
  files?: FileNode[];
}
export interface FolderUploadApi {
  index(path: string): Promise<DirectoryState>;
  newFolder(parent: string, name: string): Promise<unknown>;
  upload(file: File, destination: string, expect: string, progress: (percent: number) => void): Promise<void>;
  conflict(value: UploadConflict): Promise<{ choice: ConflictChoice; all: boolean }>;
  changed(): void;
}

function join(parent: string, name: string): string {
  return parent.endsWith('/') ? parent + name : `${parent}/${name}`;
}
function parentOf(path: string): string { const at = path.lastIndexOf('/'); return at < 0 ? '' : path.slice(0, at); }
function nameOf(path: string): string { return path.slice(path.lastIndexOf('/') + 1); }

export function createFolderUpload(selected: SelectedUpload[], target: string): FolderUploadBatch {
  const entries = new Map<string, FolderUploadEntry>();
  function insert(path: string, kind: 'file' | 'dir', file?: File) {
    const previous = entries.get(path);
    if (previous && (previous.kind !== 'dir' || kind !== 'dir')) throw new FolderUploadError('upload.folder_invalid');
    if (!previous) entries.set(path, { path, kind, file, status: 'pending', percent: 0 });
  }
  for (const entry of selected) {
    const parts = entry.path.split('/');
    if (parts.some(part => !part || part === '.' || part === '..' || /[\\\x00-\x1f]/.test(part) || part.trim() !== part || isInternalName(part))) {
      throw new FolderUploadError('upload.folder_invalid');
    }
    if (parts.includes(E2E_MARKER_NAME)) throw new FolderUploadError('upload.folder_encrypted');
    if (entry.kind === 'file' && (!entry.file || entry.file.name !== parts.at(-1))) throw new FolderUploadError('upload.folder_invalid');
    for (let i = 1; i < parts.length; i++) insert(parts.slice(0, i).join('/'), 'dir');
    insert(entry.path, entry.kind, entry.file);
  }
  return {
    target, running: false, cancelled: false, policy: new Map(),
    entries: [...entries.values()].sort((a, b) => {
      if (a.kind !== b.kind) return a.kind === 'dir' ? -1 : 1;
      return a.path.split('/').length - b.path.split('/').length;
    }),
  };
}

/** Retained plan helper for consumers of the original folder picker. */
export function folderUploadPlan(files: File[], target: string) {
  if (files.some(f => !f.webkitRelativePath.includes('/'))) throw new FolderUploadError('upload.folder_invalid');
  const batch = createFolderUpload(selectedFolderFiles(files), target);
  return {
    directories: batch.entries.filter(e => e.kind === 'dir').map(e => ({
      parent: parentOf(e.path) ? join(target, parentOf(e.path)) : target, name: nameOf(e.path), path: join(target, e.path),
    })),
    entries: files.map(file => ({ file, destination: join(target, parentOf(file.webkitRelativePath)) })),
  };
}

function assertWritable(state: DirectoryState) {
  if (state.e2e || state.e2e_root) throw new FolderUploadError('upload.folder_encrypted');
  if (state.read_only || state.perm === 'none' || state.perm === 'viewer') throw new FolderUploadError('toast.read_only');
}

/** One run processes pending/error rows only. Successful rows and skipped
 * subtrees survive retry; a failed parent cannot flatten children into its parent.
 * Cancel stops scheduling after the in-flight request settles (never claims a
 * committed transfer was undone). Only the page lifetime retains File objects. */
export async function runFolderUpload(batch: FolderUploadBatch, api: FolderUploadApi) {
  if (batch.running) return;
  batch.running = true;
  batch.cancelled = false;
  for (const entry of batch.entries) if (entry.status === 'error') { entry.status = 'pending'; entry.error = undefined; }
  const listings = new Map<string, DirectoryState>();
  const byPath = new Map(batch.entries.map(entry => [entry.path, entry]));
  const read = async (path: string) => {
    let state = listings.get(path);
    if (!state) { state = await api.index(path); assertWritable(state); listings.set(path, state); }
    return state;
  };
  api.changed();
  try {
    for (const entry of batch.entries) {
      if (batch.cancelled) break;
      if (entry.status === 'done' || entry.status === 'skipped') continue;
      const parent = byPath.get(parentOf(entry.path));
      if (parent?.status === 'skipped') { entry.status = 'skipped'; api.changed(); continue; }
      if (parent && parent.status !== 'done') {
        entry.status = 'error'; entry.error = parent.error; api.changed(); continue;
      }
      const target = parent?.destination ?? batch.target;
      entry.status = 'running'; entry.percent = 0; api.changed();
      try {
        const state = await read(target);
        if (batch.cancelled) { entry.status = 'pending'; break; }
        let name = entry.destination ? nameOf(entry.destination) : nameOf(entry.path);
        let existing = state.files?.find(f => f.basename === name);
        if (existing) {
          const key = `${entry.kind}:${existing.type}`;
          let choice = batch.policy.get(key);
          if (!choice) {
            const answer = await api.conflict({ path: join(target, name), incoming: entry.kind, existing: existing.type });
            choice = answer.choice;
            if (answer.all && choice !== 'cancel') batch.policy.set(key, choice);
          }
          if (choice === 'cancel' || batch.cancelled) { batch.cancelled = true; entry.status = 'pending'; break; }
          if (choice === 'skip') { entry.status = 'skipped'; api.changed(); continue; }
          if (choice === 'keep-both') {
            const dot = entry.kind === 'file' ? name.lastIndexOf('.') : -1;
            const stem = dot > 0 ? name.slice(0, dot) : name;
            const ext = dot > 0 ? name.slice(dot) : '';
            let n = 1;
            do { name = `${stem} (${n++})${ext}`; } while (state.files?.some(f => f.basename === name));
            existing = undefined;
          } else if (entry.kind !== existing.type) {
            throw new FolderUploadError('upload.folder_changed');
          }
        }
        entry.destination = join(target, name);
        if (entry.kind === 'dir') {
          if (!existing) await api.newFolder(target, name);
          await read(entry.destination);
        } else {
          // Upstream's conditional write contract protects both newly reserved
          // names and the exact existing version the user agreed to replace.
          const expect = existing ? `${existing.size}:${existing.last_modified}` : 'none';
          if (existing && (!Number.isFinite(existing.size) || !Number.isFinite(existing.last_modified))) {
            throw new FolderUploadError('upload.folder_changed');
          }
          const file = entry.file!;
          const named = name === file.name ? file : new File([file], name, { type: file.type, lastModified: file.lastModified });
          await api.upload(named, target, expect, percent => { entry.percent = percent; api.changed(); });
        }
        entry.status = 'done'; entry.percent = 100;
        if (!existing) (state.files ??= []).push({ basename: name, path: entry.destination, type: entry.kind });
      } catch (error) {
        entry.status = 'error'; entry.error = error;
      }
      api.changed();
    }
  } finally { batch.running = false; api.changed(); }
}
