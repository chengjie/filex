import { connect } from '../../../../packages/app-ui/src/index';
import { fileIconTile } from '../../../../packages/core/src/lib/fileIcons';
import '../../../../packages/core/src/styles/variables.css';
import '../../../../packages/core/src/styles/base.css';
import './style.css';
const fx = await connect({ saveShortcut: false });
const zh = fx.session.locale.startsWith('zh');
const words = (en: string, cn: string) => zh ? cn : en;
const label = (v: any) => typeof v === 'string' ? v : (v?.[zh ? 'zh' : 'en'] ?? v?.en ?? '');
const root = document.querySelector('#app')!;
function el(tag: string, cls = '', text = '') { const n = document.createElement(tag); n.className = cls; n.textContent = text; return n; }
function button(cls: string, text: string, run: () => void) { const b = el('button', cls, text) as HTMLButtonElement; b.type = 'button'; b.onclick = run; return b; }
root.append(el('p', '', words('See what your team has uploaded or updated. Only files you can access appear here.', '看看同事最近上传或修改了什么，仅展示你有权访问的文件。')));
const field = el('label', '', words('Find activity', '查找动态'));
const search = el('input', 'fe-input') as HTMLInputElement;
search.placeholder = words('Person, folder or file name', '输入人员、目录或文件名');
field.append(search);
root.append(field);
const notice = button('fe-btn', '', () => void load(false));
notice.id = 'notice';
notice.hidden = true;
root.append(notice);
const feed = el('div');
feed.dataset.testid = 'activity-feed';
const status = el('div');
status.id = 'status';
status.dataset.testid = 'activity-pagination';
status.setAttribute('aria-live', 'polite');
root.append(feed, status);
root.append(el('p', 'fe-surface__text fe-surface__text--muted', words('Adjacent events by one person in one folder within five minutes are grouped; they may be separate uploads.', '同一人员在同一目录、五分钟内的相邻同类记录合并展示，不代表同一批上传。')));
let retryOlder = false;
let state: any = {}, epoch = 0, busy = false, failed = false, overlay = false, first = '', alive = true, timer: ReturnType<typeof setTimeout>;
const ids = new Set<string>();
const urls = new Set<string>();
const values = () => ({ values: { search: search.value } });
function message(error: unknown) { fx.toast(words('Unable to open this item. Access may have changed.', '无法打开此项目，文件或访问权限可能已变化。'), 'error'); }
async function open(path: string, directory = false, row = '', page: any = {}) {
    overlay = true;
    try {
        if (directory) {
            const res: any = await fx.call('feed', { event: 'action', action_id: 'folder', state: page, data: { ...values(), row_id: row } });
            if (!res.open)
                throw Error('unavailable');
            path = res.open.path;
        }
        await fx.openPath(path, directory);
    }
    catch (e) {
        message(e);
    }
    finally {
        overlay = false;
    }
}
function draw(n: any, page: any) {
    const d = n.props;
    const card = el('article', 'fx-activity');
    card.dataset.testid = 'activity-card';
    card.dataset.id = n.id;
    const header = el('header', 'fx-activity__header');
    header.append(el('span', 'fx-activity__avatar', String(d.actor).slice(0, 1).toUpperCase()));
    const who = el('div', 'fx-activity__who');
    who.append(el('strong', '', d.actor), el('span', '', label(d.summary)));
    header.append(who);
    const time = el('time', '', new Intl.DateTimeFormat(zh ? 'zh-CN' : 'en', { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' }).format(new Date(d.at)));
    time.setAttribute('datetime', d.at);
    header.append(time);
    card.append(header);
    const folder = button('fe-btn fx-activity__folder', '', () => void open(d.folder, true, d.row, page));
    folder.title = d.folder;
    const icon = el('span', 'fe-grid__icon fe-grid__icon--svg');
    icon.innerHTML = fileIconTile({ type: 'dir', basename: '' });
    folder.append(icon, el('span', '', d.folder.replace('://', ' / ').replaceAll('/', ' / ')), el('b', '', label(d.folder_label) + ' →'));
    card.append(folder);
    const grid = el('div', 'fx-activity__files');
    card.append(grid);
    let expanded = false, generation = 0;
    function files() {
        grid.dataset.generation = String(++generation);
        grid.replaceChildren();
        for (const f of d.files.slice(0, expanded ? 100 : 6)) {
            const b = button('fe-grid__card fe-grid__card--file fx-activity__file', '', () => void open(f.path));
            b.title = f.name;
            b.setAttribute('aria-label', label(d.open_label) + ' ' + f.name);
            const preview = el('span', 'fe-grid__thumb fx-activity__preview');
            const image = el('span', 'fx-activity__image fe-grid__icon fe-grid__icon--svg');
            image.innerHTML = fileIconTile({ type: 'file', basename: f.name, extension: f.name.split('.').pop()?.toLowerCase() });
            preview.append(image);
            b.append(preview, el('span', 'fe-grid__foot fx-activity__name', f.name));
            grid.append(b);
        }
        void thumbnails(grid, d.files.slice(0, expanded ? 100 : 6));
    }
    files();
    if (d.files.length > 6) {
        const more = button('fe-btn fx-activity__more', '', () => { expanded = !expanded; files(); more.textContent = label(expanded ? d.less_label : d.more_label) + ' · ' + d.files.length; });
        more.textContent = label(d.more_label) + ' · ' + d.files.length;
        card.append(more);
    }
    return card;
}
let thumbQueue = Promise.resolve();
async function thumbnails(grid: HTMLElement, files: any[]) {
    const generation = grid.dataset.generation;
    for (let i = 0; i < files.length; i += 30) {
        try {
            const batch = files.slice(i, i + 30);
            let images: Awaited<ReturnType<typeof fx.thumbnails>> = [];
            const work = thumbQueue.then(async () => { if (grid.isConnected && grid.dataset.generation === generation)
                images = await fx.thumbnails(batch.map(f => f.path)); });
            thumbQueue = work.catch(() => { });
            await work;
            if (!grid.isConnected || grid.dataset.generation !== generation)
                return;
            for (const img of images) {
                const at = files.findIndex(f => f.path === img.path), target = grid.children[at]?.querySelector('.fx-activity__image');
                if (!target)
                    continue;
                const image = new Image();
                image.alt = '';
                const url = URL.createObjectURL(new Blob([img.bytes], { type: img.mime }));
                urls.add(url);
                image.src = url;
                target.replaceChildren(image);
            }
        }
        catch { /* safe type icons remain */ }
    }
}
function revoke() { for (const u of urls)
    URL.revokeObjectURL(u); urls.clear(); }
function end() { status.replaceChildren(); if (failed)
    status.append(button('fe-btn', words('Retry loading', '重新加载'), () => void load(retryOlder)));
else if (busy)
    status.textContent = label(state.pagination_labels?.loading) || words('Loading…', '正在加载…');
else if (!state.next)
    status.textContent = label(state.pagination_labels?.end); }
async function load(older: boolean) {
    if (older && (busy || !state.next))
        return;
    retryOlder = older;
    const mine = older ? epoch : ++epoch, query = search.value;
    busy = true;
    failed = false;
    end();
    try {
        const res: any = await fx.call('feed', { event: older ? 'action' : 'change', action_id: older ? 'older' : undefined, state: older ? state : {}, data: values() });
        if (mine !== epoch || query !== search.value)
            return;
        if (!older) {
            feed.replaceChildren();
            ids.clear();
            revoke();
            notice.hidden = true;
            window.scrollTo(0, 0);
        }
        state = res.state;
        const cards = res.nodes.filter((n: any) => n.type === 'filexnas-activity');
        for (const n of cards)
            if (!ids.has(n.id)) {
                ids.add(n.id);
                feed.append(draw(n, { ...state }));
            }
        if (!older)
            first = cards[0]?.props.row ?? '';
        if (!ids.size)
            feed.append(el('p', '', words('No matching recent activity.', '暂无符合条件的近期动态。')));
    }
    catch {
        if (mine === epoch)
            failed = true;
    }
    finally {
        if (mine === epoch) {
            busy = false;
            end();
            requestAnimationFrame(checkBottom);
        }
    }
}
function checkBottom() { if (!document.hidden && !overlay && !busy && !failed && state.next && status.getBoundingClientRect().top < innerHeight + 300)
    void load(true); }
search.oninput = () => { epoch++; clearTimeout(timer); timer = setTimeout(() => void load(false), 200); };
window.addEventListener('scroll', checkBottom, { passive: true });
const observer = new IntersectionObserver(checkBottom, { rootMargin: '300px' });
observer.observe(status);
const poll = setInterval(async () => { if (document.hidden || busy || overlay || !notice.hidden)
    return; const generation = epoch; try {
    const res: any = await fx.call('feed', { event: 'change', state: {}, data: values() });
    if (!alive || epoch !== generation)
        return;
    const latest = res.nodes.find((n: any) => n.type === 'filexnas-activity')?.props.row;
    if (latest && Number(latest) > Number(first)) {
        notice.textContent = label(res.state.pagination_labels.new);
        notice.hidden = false;
    }
}
catch { } }, 60000);
window.addEventListener('pagehide', () => { alive = false; window.removeEventListener('scroll', checkBottom); observer.disconnect(); clearInterval(poll); clearTimeout(timer); revoke(); });
await load(false);
