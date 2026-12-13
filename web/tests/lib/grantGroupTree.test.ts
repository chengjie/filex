import { expect, it } from 'vitest';
import { grantGroupTree } from '@brftech/filex-core/src/lib/grantGroupTree';
it('keeps ancestors of a deep match and tolerates orphan/cyclic data', () => {
 const groups = [{id:1,name:'Root'},{id:2,name:'Team',parent_id:1},{id:3,name:'Sub',parent_id:2},{id:4,name:'Deep',parent_id:3},{id:5,name:'Leaf',parent_id:4}];
 expect(grantGroupTree(groups,'',new Set()).map(g=>g.id)).toEqual([1]);
 expect(grantGroupTree(groups,'leaf',new Set()).map(g=>[g.id,g.depth])).toEqual([[1,0],[2,1],[3,2],[4,3],[5,4]]);
 expect(grantGroupTree([{id:1,name:'A',parent_id:2},{id:2,name:'B',parent_id:1},{id:3,name:'C',parent_id:99}],'',new Set()).map(g=>g.id)).toEqual([1,2,3]);
});
