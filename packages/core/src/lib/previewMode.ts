// Shared initial preview mode for the explorer and in-page file overlays.
import { isOfficeExt } from './serverRules';

const VIEW_DEFAULT_EXTS = new Set<string>([
  'drawio', 'dio',
  'pdf', 'epub', 'ipynb', 'tiff', 'tif', 'psd',
  'mmd', 'mermaid',
  'glb', 'gltf', 'obj', 'stl', 'fbx', '3ds',
  'zip', 'rar', '7z', 'tar', 'gz', 'tgz',
  'jpg', 'jpeg', 'png', 'webp', 'gif', 'bmp', 'avif', 'svg', 'heic',
  'mp4', 'webm', 'mov', 'mkv', 'm4v', 'ogv',
  'mp3', 'wav', 'ogg', 'flac', 'm4a', 'aac', 'opus',
]);

export function previewModeForExt(ext: string): 'view' | 'edit' {
  if (isOfficeExt(ext) || VIEW_DEFAULT_EXTS.has(ext)) return 'view';
  return 'edit';
}
