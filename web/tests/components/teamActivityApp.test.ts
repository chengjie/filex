import {afterEach,expect,it,vi} from 'vitest';
const mocks=vi.hoisted(()=>({call:vi.fn(),openPath:vi.fn(),thumbnails:vi.fn(async()=>[]),toast:vi.fn()}));
vi.mock('../../../packages/app-ui/src/index',()=>({connect:async()=>({session:{locale:'en'},...mocks})}));
let bottom:()=>void;
function page(ids:number[],next=0){return {state:{next,search:'',pagination_labels:{end:{en:'End'},new:{en:'New activity'}}},nodes:ids.map(id=>({id:'event-'+id,type:'filexnas-activity',props:{row:String(id),actor:'Reader',at:'2026-10-16T00:00:00Z',folder:'main://docs',summary:{en:'Uploaded'},folder_label:{en:'Folder'},open_label:{en:'Open'},more_label:{en:'More'},less_label:{en:'Less'},files:Array.from({length:8},(_,i)=>({name:`file${i}.txt`,path:`main://docs/file${i}.txt`}))}}))}}
async function boot(){
 vi.resetModules();vi.useFakeTimers();document.body.innerHTML='<main id="app"></main>';
 vi.stubGlobal('requestAnimationFrame',()=>0);vi.stubGlobal('IntersectionObserver',class{constructor(fn:()=>void){bottom=fn}observe(){}disconnect(){}});vi.spyOn(window,'scrollTo').mockImplementation(()=>{});
 await import('../../../backend/filexnas-apps/team-activity/ui/main');
}
const flush=async()=>{for(let i=0;i<12;i++)await Promise.resolve()};
afterEach(()=>{window.dispatchEvent(new Event('pagehide'));vi.useRealTimers();vi.restoreAllMocks();vi.unstubAllGlobals();vi.clearAllMocks()});
it('appends one page, deduplicates cards and preserves expansion and DOM identity',async()=>{
 mocks.call.mockResolvedValueOnce(page([30],20)).mockResolvedValueOnce(page([30,20],0));await boot();const first=document.querySelector('[data-testid="activity-card"]')!;(first.querySelector('.fx-activity__more') as HTMLElement).click();expect(first.querySelectorAll('.fx-activity__file')).toHaveLength(8);
 bottom();bottom();await flush();expect(mocks.call).toHaveBeenCalledTimes(2);expect(document.querySelectorAll('[data-testid="activity-card"]')).toHaveLength(2);expect(document.querySelector('[data-testid="activity-card"]')).toBe(first);expect(first.querySelectorAll('.fx-activity__file')).toHaveLength(8);
});
it('offers retry after initial load failure and keeps the correct request kind',async()=>{
 mocks.call.mockRejectedValueOnce(Error('offline')).mockResolvedValueOnce(page([30]));await boot();expect(document.querySelector('#status')?.textContent).toContain('Retry');(document.querySelector('#status button') as HTMLElement).click();await flush();expect(document.querySelectorAll('[data-testid="activity-card"]')).toHaveLength(1);expect(mocks.call.mock.calls[1][1].event).toBe('change');
});
it('keeps old cards and cursor after a failed older request, then retries',async()=>{
 mocks.call.mockResolvedValueOnce(page([30],20)).mockRejectedValueOnce(Error('offline')).mockResolvedValueOnce(page([20]));await boot();const first=document.querySelector('[data-testid="activity-card"]');bottom();await flush();expect(document.querySelector('#status')?.textContent).toContain('Retry');expect(document.querySelector('[data-testid="activity-card"]')).toBe(first);(document.querySelector('#status button') as HTMLElement).click();await flush();expect(mocks.call.mock.calls[2][1]).toMatchObject({action_id:'older',state:{next:20}});expect(document.querySelectorAll('[data-testid="activity-card"]')).toHaveLength(2);
});
it('does not replace a newer search with a late older page',async()=>{
 let release:(x:any)=>void=()=>{};mocks.call.mockResolvedValueOnce(page([30],20)).mockImplementationOnce(()=>new Promise(r=>release=r)).mockResolvedValueOnce(page([50]));await boot();bottom();const input=document.querySelector('input')!;input.value='new';input.dispatchEvent(new Event('input'));await vi.advanceTimersByTimeAsync(210);release(page([20]));await flush();expect(document.querySelectorAll('[data-testid="activity-card"]')).toHaveLength(1);expect(document.querySelector('[data-testid="activity-card"]')?.getAttribute('data-id')).toBe('event-50');
});
it('only shows a new-activity notice; does not insert or poll while a preview is open',async()=>{
 mocks.call.mockResolvedValueOnce(page([30])).mockResolvedValueOnce(page([40]));await boot();await vi.advanceTimersByTimeAsync(60000);expect((document.querySelector('#notice') as HTMLElement).hidden).toBe(false);expect(document.querySelector('[data-testid="activity-card"]')?.getAttribute('data-id')).toBe('event-30');
 mocks.openPath.mockImplementationOnce(()=>new Promise(()=>{}));(document.querySelector('.fx-activity__file') as HTMLElement).click();await vi.advanceTimersByTimeAsync(60000);expect(mocks.call).toHaveBeenCalledTimes(2);
});
