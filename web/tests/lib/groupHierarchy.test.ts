import { describe, expect, it } from 'vitest';
import { groupHierarchyPath } from '@/lib/groupHierarchy';
import type { Group } from '@/api/groups';
const group = (id: number, name: string, parent?: number) => ({ id, name, filexnas_parent_id: parent }) as Group;
describe('organization paths', () => {
  it('distinguishes same-name children by their ancestor path', () => {
    const groups = [group(1, 'Engineering'), group(2, 'Sales'), group(3, 'Team', 1), group(4, 'Team', 2)];
    expect(groupHierarchyPath(groups[2], groups)).toBe('Engineering / Team');
    expect(groupHierarchyPath(groups[3], groups)).toBe('Sales / Team');
  });
  it('terminates safely on incomplete or cyclic display data', () => {
    const groups = [group(1, 'A', 2), group(2, 'B', 1)];
    expect(groupHierarchyPath(groups[0], groups)).toBe('B / A');
    expect(groupHierarchyPath(group(3, 'C', 99), groups)).toBe('C');
  });
});
