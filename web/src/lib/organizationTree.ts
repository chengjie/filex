import type { Group } from '@/api/groups';

/** Presentation only. Never expand actual memberships or roles. */
export function organizationRows(groups: Group[]): { group: Group; depth: number }[] {
  const ids = new Set(groups.map(g => g.id));
  const children = new Map<number, Group[]>();
  const roots: Group[] = [];
  for (const g of groups) {
    if (g.filexnas_parent_id == null || !ids.has(g.filexnas_parent_id)) roots.push(g);
    else children.set(g.filexnas_parent_id, [...(children.get(g.filexnas_parent_id) ?? []), g]);
  }
  const rows: { group: Group; depth: number }[] = [];
  const seen = new Set<number>();
  function visit(g: Group, depth: number) {
    if (seen.has(g.id)) return;
    seen.add(g.id);
    rows.push({ group: g, depth });
    for (const child of children.get(g.id) ?? []) visit(child, depth + 1);
  }
  roots.forEach(g => visit(g, 0));
  // A broken/missing hierarchy must not hide a group or recurse forever.
  groups.forEach(g => visit(g, 0));
  return rows;
}

export function descendantGroupIds(id: number, groups: Group[]): number[] {
  const seen = new Set([id]);
  const pending = [id];
  while (pending.length) {
    const parent = pending.pop();
    for (const g of groups) if (g.filexnas_parent_id === parent && !seen.has(g.id)) {
      seen.add(g.id);
      pending.push(g.id);
    }
  }
  return [...seen];
}

export function isOrganization(g: Group, groups: Group[]): boolean {
  return !!g.directory_id || g.filexnas_parent_id != null || groups.some(child => child.filexnas_parent_id === g.id);
}
