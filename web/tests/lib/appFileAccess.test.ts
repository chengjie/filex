import {afterEach, describe, expect, it, vi} from 'vitest';
import {appPath, appThumbnails} from '../../../packages/core/src/lib/appFileAccess';
afterEach(()=>vi.unstubAllGlobals());
describe('app file bridge',()=>{
 it('rejects unqualified paths, traversal and excessive batches before any I/O',async()=>{
  for(const p of ['main://../secret','main://a/../b','main://a\\b','main://a\u0000']) {
   expect(()=>appPath(p)).toThrow();
  }
  expect(()=>appPath('/etc/passwd')).toThrow();expect(()=>appPath('main://设计图/#1.png')).not.toThrow();
  const api={index:vi.fn()};await expect(appThumbnails(api as any,Array(31).fill('main://a'))).rejects.toThrow();expect(api.index).not.toHaveBeenCalled();
 });
 it('returns only requested thumbnails, never sibling metadata or signed URLs; rechecks each call',async()=>{
  let revoked=false;const api={index:vi.fn(async()=>{if(revoked)throw Error('403');return {files:[{path:'main://设计/a.png',type:'file',thumb_url:'/thumb/signed'},{path:'main://设计/private.png',type:'file',thumb_url:'/thumb/private'}]}}),previewUrl:()=>'/api/files/preview',authHeaders:async()=>({}),credentialsMode:()=> 'include'};
  const fetch=vi.fn(async()=>new Response(new Blob(['pixels'],{type:'image/png'})));vi.stubGlobal('fetch',fetch);
  const result=await appThumbnails(api as any,['main://设计/a.png']);expect(result).toHaveLength(1);expect(Object.keys(result[0]).sort()).toEqual(['bytes','mime','path']);expect(fetch).toHaveBeenCalledTimes(1);
  revoked=true;expect(await appThumbnails(api as any,['main://设计/a.png'])).toEqual([]);expect(api.index).toHaveBeenCalledTimes(2);expect(fetch).toHaveBeenCalledTimes(1);
 });
 it('does not deliver encrypted directory previews',async()=>{
  const fetch=vi.fn();vi.stubGlobal('fetch',fetch);expect(await appThumbnails({index:async()=>({e2e:true,files:[{path:'main://a.png',type:'file',thumb_url:'/thumb/a'}]})} as any,['main://a.png'])).toEqual([]);expect(fetch).not.toHaveBeenCalled();
 });
});
