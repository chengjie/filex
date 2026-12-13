import {afterEach,expect,it,vi} from 'vitest';
import {mount,flushPromises} from '@vue/test-utils';
import AppFrame from '../../../packages/core/src/components/plugin/AppFrame.vue';
import {HELLO} from '../../../packages/app-ui/src/protocol';
import {teardownDom} from '../helpers/teardown';
import {answerAccountPrefs} from '../helpers/accountPrefs';
answerAccountPrefs();
afterEach(async()=>{await teardownDom();vi.restoreAllMocks();vi.unstubAllGlobals()});
async function fixture(grants:string[]=[],openPath?:any){
 vi.stubGlobal('navigator',new Proxy(navigator,{get:(target,key)=>key==='userActivation'?{isActive:true}:Reflect.get(target,key)}));
 const api={appUIUrl:()=> 'about:blank',index:vi.fn(async()=>({files:[]})),pluginActions:vi.fn(async()=>({views:[{plugin:'generic-test',id:'home',ui:{grants}}]}))};
 const w=mount(AppFrame,{attachTo:document.body,props:{api:api as any,app:'generic-test',view:'home',placement:'home',locale:'en',openPath,ui:{url:'/ui/index.html',grants,engine:false,version:'1'}}});await flushPromises();
 const frame=document.querySelector('iframe')!;let port:MessagePort;const peer={postMessage(_m:any,_o:any,ports:MessagePort[]){port=ports[0]}};
 Object.defineProperty(frame,'contentWindow',{get:()=>peer});window.dispatchEvent(new MessageEvent('message',{data:{type:HELLO,v:1},source:peer as any,origin:'null'}));
 let seq=0;const ask=(method:string,params:any)=>new Promise<any>(resolve=>{const id=++seq;port.addEventListener('message',e=>{if(e.data.id===id)resolve(e.data)});port.start();port.postMessage({id,method,params})});
 return {w,api,ask};
}
it('refuses thumbnails without files:read before listing',async()=>{const {api,ask}=await fixture();const result=await ask('file.thumbnails',{paths:['main://a.png']});expect(result.error.code).toBe('not_granted');expect(api.index).not.toHaveBeenCalled()});
it('uses generic thumbnail bridge, not app-name dispatch',async()=>{const {api,ask}=await fixture(['files:read']);expect((await ask('file.thumbnails',{paths:['main://a.png']})).result).toEqual([]);expect(api.index).toHaveBeenCalledWith('main://')});
it('refuses open when host has no navigator',async()=>{const {ask}=await fixture();expect((await ask('ui.openPath',{path:'main://a'})).error.code).toBe('unavailable')});
it('checks directory access before invoking navigation',async()=>{const open=vi.fn();const {api,ask}=await fixture([],open);api.index.mockRejectedValue(Error('denied'));expect((await ask('ui.openPath',{path:'main://private',directory:true})).error).toBeTruthy();expect(api.index).toHaveBeenCalledWith('main://private');expect(open).not.toHaveBeenCalled()});

it('rechecks application grant after a frame has opened',async()=>{const {api,ask}=await fixture(['files:read']);api.pluginActions.mockResolvedValue({views:[]});expect((await ask('file.thumbnails',{paths:['main://a.png']})).error.code).toBe('not_granted');expect(api.index).not.toHaveBeenCalled()});

it('keeps a generic file-open call pending until the native viewer closes',async()=>{
 let close:()=>void=()=>{};const open=vi.fn(()=>new Promise<void>(resolve=>close=resolve));const {ask}=await fixture([],open);let answered=false;const pending=ask('ui.openPath',{path:'main://picture.png'}).then(r=>{answered=true;return r});
 for(let i=0;i<6;i++){await new Promise(r=>setTimeout(r,0));await flushPromises()}
 expect(open).toHaveBeenCalledWith('main://picture.png',false);expect(answered).toBe(false);close();expect((await pending).error).toBeUndefined();
});
