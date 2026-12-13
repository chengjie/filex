import type { Group } from '@/api/groups';

/** Display only: this never expands membership or assigns roles. */
export function groupHierarchyPath(group: Group, groups: Group[]): string {
  const byID = new Map(groups.map(g => [g.id, g]));
  const names = [group.name];
  const seen = new Set([group.id]);
  let parent = group.filexnas_parent_id;
  while (parent != null && !seen.has(parent)) {
    seen.add(parent);
    const ancestor = byID.get(parent);
    if (!ancestor) break;
    names.unshift(ancestor.name);
    parent = ancestor.filexnas_parent_id;
  }
  return names.join(' / ');
}
