/** Read-only display tree. Selection never expands membership or descendants. */
export function grantGroupTree<T extends { id: number; name: string; parent_id?: number }>(items: T[], query: string, expanded: Set<number>) {
  const byId = new Map(items.map(x => [x.id, x]));
  const parents = new Map<number, number>();
  for (const item of items) {
    const seen = new Set([item.id]); let parent = item.parent_id; let cycle = false;
    while (parent && byId.has(parent)) { if (seen.has(parent)) { cycle = true; break; } seen.add(parent); parent = byId.get(parent)?.parent_id; }
    if (!cycle && item.parent_id && byId.has(item.parent_id)) parents.set(item.id, item.parent_id);
  }
  const q = query.trim().toLocaleLowerCase(); const visible = new Set<number>();
  for (const item of items) if (!q || item.name.toLocaleLowerCase().includes(q)) {
    let id: number | undefined = item.id;
    while (id !== undefined && !visible.has(id)) { visible.add(id); id = parents.get(id); }
  }
  const children = new Map<number | undefined, T[]>();
  for (const item of items) { const parent = parents.get(item.id); children.set(parent, [...(children.get(parent) ?? []), item]); }
  const rows: (T & { depth: number; hasChildren: boolean; expanded: boolean })[] = [];
  function visit(parent: number | undefined, depth: number) {
    for (const item of children.get(parent) ?? []) if (visible.has(item.id)) {
      const open = !!q || expanded.has(item.id);
      rows.push({ ...item, depth, hasChildren: !!children.get(item.id)?.length, expanded: open });
      if (open) visit(item.id, depth + 1);
    }
  }
  visit(undefined, 0); return rows;
}
