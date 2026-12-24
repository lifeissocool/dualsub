/* 字幕库 / 任务 / 设置 */
const L = {
  works: [], total: 0, counts: {}, loadingWorks: false,
  q: "", status: "all", type: "all", sort: "updated",
  workId: null, detail: null, season: null, episodes: [], selected: new Set(),
  menu: "", settings: null, lib: {}, jobs: new Map(), drawer: null, roots: [],
  missing: null, missSel: new Set(), manage: null, orphanSel: new Set(),
};
let M = null;
const LIB_LIMIT = 40;

const h = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
const pad2 = (n) => String(n).padStart(2, "0");
// 中文、英文之外的常用语言：[库内代码, 名称, 简称, 设置里的代码]
const OTHER_LANGS = [
  ["ja", "日语", "日", "jpn"], ["ko", "韩语", "韩", "kor"], ["fr", "法语", "法", "fra"], ["de", "德语", "德", "deu"],
  ["es", "西班牙语", "西", "spa"], ["ru", "俄语", "俄", "rus"], ["pt", "葡萄牙语", "葡", "por"], ["it", "意大利语", "意", "ita"],
];
const LANG = { bi: "中英双语", "bi-tw": "繁英双语", zh: "简体中文", "zh-tw": "繁体中文", en: "英文", other: "其他语言" };
const SHORT = { bi: "中英", "bi-tw": "繁英", zh: "简", "zh-tw": "繁", en: "英", other: "其他" };
const PAIR_SHORT = { zh: "中", "zh-tw": "繁", en: "英" };
OTHER_LANGS.forEach(([c, name, short]) => { LANG[c] = name; SHORT[c] = short; PAIR_SHORT[c] = short; });
// 双语但不是中英的组合，库内代码形如 bi:zh+ja
const biParts = (l) => (String(l || "").startsWith("bi:") ? l.slice(3).split("+") : null);
const langName = (l) => { const p = biParts(l); return p ? `${p.map((x) => PAIR_SHORT[x] || "?").join("")}双语` : LANG[l] || l; };
const langShort = (l) => { const p = biParts(l); return p ? p.map((x) => PAIR_SHORT[x] || "?").join("") : SHORT[l] || l; };
const STATUS = {
  done: ["已有双语", "ok"], merge: ["可合并", "accent"], zh: ["只有中文", "warn"], en: ["只有英文", "warn"],
  none: ["无文字字幕", "danger"], missing: ["视频缺失", "mute"],
};
const isBi = (l) => l === "bi" || l === "bi-tw" || String(l || "").startsWith("bi:");
const jsonPost = (url, body, method = "POST") => api(url, { method, headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });

function libApi(path, body, method) {
  return body === undefined && !method ? api(`/api/library${path}`) : jsonPost(`/api/library${path}`, body || {}, method);
}

// ---------- data ----------

async function loadWorks(reset = true) {
  if (!reset && (L.loadingWorks || L.works.length >= L.total)) return;
  const seq = (L.worksSeq = (L.worksSeq || 0) + 1);
  L.loadingWorks = true;
  const limit = reset ? Math.max(LIB_LIMIT, Math.min(L.works.length, 200)) : LIB_LIMIT;
  const qs = new URLSearchParams({ q: L.q, status: L.status, type: L.type, sort: L.sort, offset: reset ? 0 : L.works.length, limit });
  let data;
  try {
    data = await libApi(`/works?${qs}`);
  } finally {
    if (seq === L.worksSeq) L.loadingWorks = false;
  }
  if (seq !== L.worksSeq) return;
  L.works = reset ? data.items : L.works.concat(data.items);
  L.total = data.total;
  L.counts = data.counts || {};
  if (reset && L.status === "missing") {
    try { await loadMissing(); } catch (err) { toast(err.message); }
  }
  if (reset && L.works.length && !L.works.some((w) => w.id === L.workId) && !L.detail) {
    await selectWork(L.works[0].id, false);
  }
  renderLibrary();
}

async function selectWork(id, render = true) {
  const changed = id !== L.workId;
  L.workId = id;
  L.detail = await libApi(`/works/${id}`);
  const seasons = L.detail.seasons;
  if (changed || !seasons.some((s) => s.season === L.season)) {
    const pick = seasons.filter((s) => s.total > 0);
    L.season = (pick.length ? pick[pick.length - 1] : seasons[seasons.length - 1] || { season: 0 }).season;
    L.selected.clear();
  }
  await loadEpisodes();
  if (render) renderLibrary();
}

async function loadEpisodes() {
  if (!L.workId) return;
  const data = await libApi(`/works/${L.workId}/episodes?season=${L.season}`);
  L.episodes = data.episodes || [];
  const ids = new Set(L.episodes.map((e) => e.id));
  [...L.selected].forEach((id) => { if (!ids.has(id)) L.selected.delete(id); });
}

async function refreshLibrary() {
  try {
    if (L.workId) {
      try {
        await selectWork(L.workId, false);
      } catch (_) {
        L.workId = null; L.detail = null; L.episodes = [];
      }
    }
    await loadWorks(true);
    if (L.drawer) await openDrawer(L.drawer.id, true);
  } catch (err) {
    toast(err.message);
  }
}

async function loadLibStatus() {
  L.lib = await libApi("/status");
}

// ---------- helpers ----------

const work = () => (L.detail ? L.detail.work : null);
const isMovie = () => work() && work().type === "movie";
const epById = (id) => L.episodes.find((e) => e.id === id);
const scopeIds = () => (L.selected.size ? L.episodes.filter((e) => L.selected.has(e.id)) : L.episodes).map((e) => e.id);
function scopeText(ids) {
  if (isMovie()) return "整部影片";
  if (ids.length === 1) { const e = epById(ids[0]); return e ? e.code : "1 集"; }
  return ids.length === L.episodes.length ? `整季 ${ids.length} 集` : `已选 ${ids.length} 集`;
}
const seasonLabel = () => (isMovie() ? work().title : `${work().title} S${pad2(L.season)}`);
const statusChip = (st) => { const [t, c] = STATUS[st] || [st, ""]; return `<span class="chip ${c}">${t}</span>`; };
const langChip = (l) => `<span class="chip ${isBi(l) ? "ok" : ""}">${h(langName(l))}</span>`;
function suffixFor(lang) {
  const st = L.settings || {};
  const iso = st.naming === "iso";
  const other = OTHER_LANGS.find((x) => x[0] === lang);
  const parts = biParts(lang);
  if (parts) {
    // 文件名只能标一种语言（iso）时，优先标非英文的一边
    if (iso) return suffixFor(parts[0] === "en" ? parts[1] : parts[0]);
    return `${suffixFor(parts[0])}-${suffixFor(parts[1])}`;
  }
  if (iso) return { bi: "zh", zh: "zh", "bi-tw": "zh-TW", "zh-tw": "zh-TW", en: "en" }[lang] || (other ? other[0] : "und");
  const zhFirst = st.primaryLang !== "eng";
  return { bi: zhFirst ? "chs-eng" : "eng-chs", "bi-tw": zhFirst ? "cht-eng" : "eng-cht", zh: "chs", "zh-tw": "cht", en: "eng" }[lang] || (other ? other[3] : "und");
}
const stemOf = (e, title) => (e && e.videoName ? e.videoName.replace(/\.[^.]+$/, "") : `${title || (work() ? work().title : "")} ${e ? e.code : ""}`);
function timeAgo(t) {
  if (!t || t.startsWith("0001")) return "从未扫描";
  const s = (Date.now() - new Date(t).getTime()) / 1000;
  if (s < 60) return "刚刚扫描";
  if (s < 3600) return `${Math.round(s / 60)} 分钟前扫描`;
  if (s < 86400) return `${Math.round(s / 3600)} 小时前扫描`;
  return `${Math.round(s / 86400)} 天前扫描`;
}
function subChip(x) {
  const cls = x.bitmap ? "bmp" : isBi(x.lang) ? "bi" : x.kind === "embedded" ? "emb" : "";
  const src = x.kind === "embedded" ? "内封" : x.originLabel;
  return `<span class="lb-subchip ${cls}" title="${h(x.name)}">${h(langShort(x.lang))} · ${h(src)}${x.bitmap ? " · 图形" : ""}${x.beside ? `<i class="lb-pin">视频旁</i>` : ""}</span>`;
}
function besideOption() {
  return `<label class="check"><input type="checkbox" data-chg="mset" data-k="beside" ${M.beside ? "checked" : ""} /> 同时放到视频旁（按视频名命名）</label>`;
}
function formatSelect() {
  return `<span class="lb-field">输出 <select data-chg="mset" data-k="fmt"><option value="srt" ${M.fmt === "srt" ? "selected" : ""}>SRT</option><option value="ass" ${M.fmt === "ass" ? "selected" : ""}>ASS</option></select></span>`;
}
const runningJobs = () => [...L.jobs.values()].filter((j) => j.status === "running" || j.status === "queued");

// ---------- library page ----------

function renderLibrary() {
  const root = $("page-library");
  if (root.classList.contains("hidden")) return;
  const listEl = root.querySelector(".lb-work-list");
  const listTop = listEl ? listEl.scrollTop : 0;
  const active = document.activeElement;
  const focusId = active && root.contains(active) && active.id ? active.id : "";
  const caret = focusId && typeof active.selectionStart === "number" ? active.selectionStart : null;
  const scanning = L.lib.scanning || [...L.jobs.values()].some((j) => j.kind === "scan" && (j.status === "running" || j.status === "queued"));
  const running = runningJobs().length;
  const filters = [["all", "全部"], ["todo", "需要处理"], ["done", "已完成"], ["missing", "视频缺失"]]
    .map(([k, t]) => `<button class="${L.status === k ? "active" : ""}" data-act="filter" data-arg="${k}">${t} ${L.counts[k] ?? ""}</button>`).join("");
  const list = L.works.map((w) => {
    const pct = w.total ? Math.round((w.done / w.total) * 100) : 0;
    const meta = w.type === "movie" ? `电影${w.year ? ` · ${w.year}` : ""}` : `剧集 · ${w.seasons} 季${w.year ? ` · ${w.year}` : ""}`;
    const line = w.type === "movie"
      ? (w.total ? (w.done ? "已有双语" : "还没有双语") : "视频缺失")
      : `双语 ${w.done}/${w.total} 集${w.mergeable ? ` · ${w.mergeable} 集可合并` : ""}`;
    return `<button class="lb-work ${w.id === L.workId ? "active" : ""}" data-act="work" data-arg="${w.id}">
      <div class="lb-work-top"><span class="lb-work-title" title="${h(w.title)}">${h(w.title)}</span><span class="muted">${meta}</span></div>
      <div class="lb-bar"><span style="width:${pct}%"></span></div>
      <div class="muted">${line}${w.missing ? ` · <span style="color:var(--danger)">${w.missing} 集视频缺失</span>` : ""}</div>
    </button>`;
  }).join("");
  const empty = L.lib.works === 0
    ? `<div class="empty">${scanning ? "正在扫描媒体库…" : "还没有索引到视频，点右上角「扫描媒体库」。"}</div>`
    : `<div class="empty">没有符合条件的作品</div>`;
  root.innerHTML = `
    <header class="page-head">
      <div><h1>媒体库管理</h1><p>所有字幕按「作品 / 季 / 集」存进字幕库目录；选中的那份同时复制到视频旁，播放器直接加载。</p></div>
      <div class="lb-toolbar"><span class="muted">${scanning ? "正在扫描…" : timeAgo(L.lib.lastScan)} · ${L.lib.works ?? 0} 部作品 · ${L.lib.subs ?? 0} 份字幕</span>
        <button data-act="rescan" ${scanning ? "disabled" : ""}>扫描媒体库</button></div>
    </header>
    ${running ? `<div class="lb-running">${running} 个任务进行中 <button class="link" data-act="nav" data-arg="tasks">查看进度</button></div>` : ""}
    <div class="lb-lib">
      <div class="lb-works">
        <div class="lb-search"><input id="lbQuery" data-inp="q" value="${h(L.q)}" placeholder="片名、年份或文件名，回车搜索" aria-label="搜索作品" title="同时匹配识别出的片名和原始视频路径（文件名、文件夹名）" /><button class="sm" data-act="search">搜索</button></div>
        <div class="lb-filters">${filters}</div>
        <div class="lb-filters">
          <select data-chg="type" aria-label="类型"><option value="all" ${L.type === "all" ? "selected" : ""}>全部类型</option><option value="tv" ${L.type === "tv" ? "selected" : ""}>剧集</option><option value="movie" ${L.type === "movie" ? "selected" : ""}>电影</option></select>
          <select data-chg="sort" aria-label="排序"><option value="updated" ${L.sort === "updated" ? "selected" : ""}>最近更新</option><option value="todo" ${L.sort === "todo" ? "selected" : ""}>缺字幕优先</option><option value="name" ${L.sort === "name" ? "selected" : ""}>名称</option></select>
        </div>
        <div class="lb-work-list">${list || empty}${L.works.length < L.total ? `<div class="lb-more muted">${L.loadingWorks ? "加载中…" : `<button class="link" data-act="more">加载更多（${L.works.length}/${L.total}）</button>`}</div>` : ""}</div>
      </div>
      ${L.status === "missing" ? renderMissing() : renderDetail()}
    </div>`;
  const nl = root.querySelector(".lb-work-list");
  if (nl) {
    nl.scrollTop = listTop;
    nl.onscroll = () => { if (nl.scrollTop + nl.clientHeight > nl.scrollHeight - 80) loadWorks(false).catch((e) => toast(e.message)); };
  }
  const refocus = focusId && $(focusId);
  if (refocus) {
    refocus.focus();
    if (caret !== null && typeof refocus.setSelectionRange === "function") refocus.setSelectionRange(caret, caret);
  }
}

// ---------- 视频缺失视图 ----------

async function loadMissing() {
  const d = await libApi("/missing");
  L.missing = d.items || [];
  const keep = new Set(L.missing.map((e) => e.id));
  [...L.missSel].forEach((id) => { if (!keep.has(id)) L.missSel.delete(id); });
}

// 勾选了就只作用于勾选的集，否则作用于全部视频缺失的集
const LP = {};
function listState(key) {
  if (!LP[key]) LP[key] = { q: "", f: "all", page: 1 };
  return LP[key];
}
function paginate(items, page, size) {
  const total = items.length;
  const pages = Math.max(1, Math.ceil(total / size));
  const cur = Math.min(Math.max(1, page || 1), pages);
  const start = (cur - 1) * size;
  return { slice: items.slice(start, start + size), page: cur, pages, total };
}
function renderPager(key, page, pages, total) {
  if (total === 0) return "";
  return `<div class="lb-pager">
    <span class="muted">共 ${total} 条 · 第 ${page} / ${pages} 页</span>
    <div class="lb-pager-btns">
      <button class="sm" data-act="pager" data-arg="${key}:${page - 1}" ${page <= 1 ? "disabled" : ""}>上一页</button>
      <button class="sm" data-act="pager" data-arg="${key}:${page + 1}" ${page >= pages ? "disabled" : ""}>下一页</button>
    </div>
  </div>`;
}
function rerenderList(key) {
  if (key === "ep" || key === "miss") renderLibrary();
  else if (key === "mWorks" || key === "mPacks" || key === "mOrphans") renderManage();
  else if (key === "tasks") renderTasks();
}

function missTargets() {
  const items = L.missing || [];
  const picked = items.filter((e) => L.missSel.has(e.id));
  return picked.length ? picked : items;
}

function renderMissing() {
  const items = L.missing || [];
  const st = listState("miss");
  const q = st.q.trim().toLowerCase();
  const filtered = q ? items.filter((e) => `${e.title} ${e.code} ${e.videoPath || ""}`.toLowerCase().includes(q)) : items;
  const pg = paginate(filtered, st.page, 20);
  st.page = pg.page;
  const picked = items.filter((e) => L.missSel.has(e.id));
  const targets = missTargets();
  const subCount = items.reduce((n, e) => n + e.subs.length, 0);
  const bytes = items.reduce((n, e) => n + (e.bytes || 0), 0);
  const allSel = items.length > 0 && picked.length === items.length;
  const groups = [];
  pg.slice.forEach((e) => {
    let g = groups[groups.length - 1];
    if (!g || g.id !== e.workId) { g = { id: e.workId, title: e.title, year: e.year, type: e.type, items: [] }; groups.push(g); }
    g.items.push(e);
  });
  const body = groups.map((g) => `
    <div class="lb-miss-group">
      <div class="lb-miss-head"><strong>${h(g.title)}</strong>${g.year ? ` <span class="muted">(${g.year})</span>` : ""} <span class="muted">${g.type === "movie" ? "电影" : "剧集"} · ${g.items.length} 集</span></div>
      ${g.items.map((e) => `<div class="lb-miss-row">
        <input type="checkbox" data-chg="missSel" data-arg="${e.id}" ${L.missSel.has(e.id) ? "checked" : ""} aria-label="选择 ${h(e.code)}" />
        <div class="lb-miss-main">
          <div><span class="lb-ep-code">${h(e.code)}</span> <span class="muted">原视频 ${h((e.videoPath || "").split("/").pop())}</span> <span class="muted">${formatSize(e.bytes)}</span></div>
          <div class="lb-subchips">${e.subs.map((s) => `<span class="lb-subchip" title="${h(s.name)}">${h(langShort(s.lang))} · ${h(s.originLabel)} · ${h(s.name)}</span>`).join("")}</div>
        </div>
        <div class="lb-miss-acts">${e.subs.map((s) => `<button class="sm" data-act="previewSub" data-arg="${s.id}">预览</button>`).join("")}</div>
      </div>`).join("")}
    </div>`).join("");
  return `<section class="card lb-detail">
    <div>
      <h2>视频缺失</h2>
      <p class="muted">视频已从媒体库删除，但字幕库里还保留着它的字幕。视频放回原位后会自动重新挂载；不需要的可以在这里批量删除。</p>
    </div>
    <div class="lb-miss-bar">
      <span>${items.length} 集 · ${subCount} 份字幕 · ${formatSize(bytes)}</span>
      <div class="lb-miss-ops">
        <input id="lq-miss" class="lb-list-q" data-inp="listQ" data-k="miss" value="${h(st.q)}" placeholder="筛选作品或文件名" />
        <label class="check"><input type="checkbox" data-chg="missAll" ${allSel ? "checked" : ""} /> 全选</label>
        <span class="muted">${picked.length ? `已选 ${picked.length} 集` : items.length ? `未勾选时作用于全部 ${items.length} 集` : ""}</span>
        <button data-act="missExport" ${items.length ? "" : "disabled"}>导出（${targets.length} 集）</button>
        <button class="danger" data-act="missDelete" ${picked.length ? "" : "disabled"}>删除所选字幕（${picked.length} 集）</button>
      </div>
    </div>
    ${pg.slice.length ? body + renderPager("miss", pg.page, pg.pages, pg.total) : `<div class="empty">${items.length ? "没有符合筛选条件的记录。" : "没有视频缺失、但保留着字幕的集。"}</div>`}
  </section>`;
}

// ---------- 字幕库管理页 ----------

async function loadManage() {
  const root = $("page-manage");
  root.innerHTML = `<header class="page-head"><div><h1>字幕库管理</h1><p>查看字幕库占用，删除没有任何记录指向的孤立字幕文件，或按作品整体清空字幕。视频本身不会被改动。</p></div></header><div class="empty">正在统计…</div>`;
  try {
    L.manage = await libApi("/manage");
    L.orphanSel = new Set();
    renderManage();
  } catch (err) {
    root.innerHTML = `<div class="empty">${h(err.message)}</div>`;
    toast(err.message);
  }
}

function renderManage() {
  const root = $("page-manage");
  const m = L.manage;
  if (!m || root.classList.contains("hidden")) return;
  const ws = listState("mWorks");
  const wq = ws.q.trim().toLowerCase();
  const wFiltered = m.works.filter((w) => (ws.f === "all" || w.type === ws.f) && (!wq || `${w.title} ${w.year || ""}`.toLowerCase().includes(wq)));
  const wPg = paginate(wFiltered, ws.page, 15);
  ws.page = wPg.page;
  const works = wPg.slice.length
    ? `<table class="lb-manage-table"><thead><tr><th>作品</th><th>类型</th><th class="right">集</th><th class="right">字幕</th><th class="right">占用</th><th></th></tr></thead><tbody>${wPg.slice.map((w) => `<tr>
        <td>${h(w.title)}${w.year ? ` <span class="muted">(${w.year})</span>` : ""}${w.missing ? ` <span class="chip mute">${w.missing} 集视频缺失</span>` : ""}</td>
        <td>${w.type === "movie" ? "电影" : "剧集"}</td>
        <td class="right">${w.episodes}</td>
        <td class="right">${w.subs}</td>
        <td class="right">${formatSize(w.bytes)}</td>
        <td class="right"><button class="sm danger" data-act="manageDelWork" data-arg="${w.id}" data-title="${h(w.title)}" ${w.subs ? "" : "disabled"}>删除字幕</button></td>
      </tr>`).join("")}</tbody></table>${renderPager("mWorks", wPg.page, wPg.pages, wPg.total)}`
    : `<div class="empty">${m.works.length ? "没有符合筛选条件的作品。" : "字幕库里还没有作品。"}</div>`;

  const ps = listState("mPacks");
  const pq = ps.q.trim().toLowerCase();
  const allPacks = m.packs || [];
  const providers = [...new Set(allPacks.map((p) => p.providerLabel || p.provider || "—"))];
  const pFiltered = allPacks.filter((p) => (ps.f === "all" || (p.providerLabel || p.provider || "—") === ps.f) && (!pq || `${p.name} ${p.providerLabel || p.provider || ""}`.toLowerCase().includes(pq)));
  const pPg = paginate(pFiltered, ps.page, 10);
  ps.page = pPg.page;
  const packsHtml = pPg.slice.length
    ? `<table class="lb-manage-table"><thead><tr><th>字幕包</th><th>来源</th><th class="right">文件数</th><th class="right">占用</th><th></th></tr></thead><tbody>${pPg.slice.map((p) => `<tr>
        <td>${h(p.name)}</td>
        <td>${h(p.providerLabel || p.provider || "—")}</td>
        <td class="right">${p.files}</td>
        <td class="right">${formatSize(p.bytes)}</td>
        <td class="right lb-row-ops"><button class="sm" data-act="manageImportPack" data-arg="${h(p.key)}" data-title="${h(p.name)}">导入字幕库</button> <button class="sm danger" data-act="manageDelPack" data-arg="${h(p.key)}" data-title="${h(p.name)}">删除</button></td>
      </tr>`).join("")}</tbody></table>${renderPager("mPacks", pPg.page, pPg.pages, pPg.total)}`
    : `<div class="empty">${allPacks.length ? "没有符合筛选条件的字幕包。" : "还没有缓存的在线字幕包。"}</div>`;

  const os = listState("mOrphans");
  const oq = os.q.trim().toLowerCase();
  const indexedOrphans = (m.orphans || []).map((o, i) => ({ o, i }));
  const oFiltered = oq ? indexedOrphans.filter(({ o }) => o.rel.toLowerCase().includes(oq)) : indexedOrphans;
  const oPg = paginate(oFiltered, os.page, 20);
  os.page = oPg.page;
  const picked = L.orphanSel.size;
  const orphans = m.orphanTotal
    ? `<div class="lb-miss-bar">
        <span>共 ${m.orphanTotal} 个文件 · ${formatSize(m.orphanBytes)}${m.orphanTotal > m.orphans.length ? `（仅列出前 ${m.orphans.length} 个）` : ""}</span>
        <div class="lb-miss-ops">
          <input id="lq-mOrphans" class="lb-list-q" data-inp="listQ" data-k="mOrphans" value="${h(os.q)}" placeholder="筛选文件路径" />
          <label class="check"><input type="checkbox" data-chg="orphanAll" ${picked && picked === m.orphans.length ? "checked" : ""} /> 全选列表</label>
          <button class="danger" data-act="manageDelOrphans" ${picked ? "" : "disabled"}>删除所选（${picked}）</button>
          <button class="danger" data-act="manageDelAllOrphans">删除全部孤立文件</button>
        </div>
      </div>
      <p class="muted lb-orphan-note">这些文件在字幕库目录里，但没有任何记录指向它们，通常是手动放进去的或旧版本残留。删除前请确认不是你需要的文件。</p>
      ${oPg.slice.length
        ? `<div class="lb-orphan-list">${oPg.slice.map(({ o, i }) => `<label class="lb-orphan-row"><input type="checkbox" data-chg="orphanSel" data-arg="${i}" ${L.orphanSel.has(i) ? "checked" : ""} /><span class="lb-orphan-path" title="${h(o.path)}">${h(o.rel)}</span><span class="muted">${formatSize(o.bytes)}</span></label>`).join("")}</div>${renderPager("mOrphans", oPg.page, oPg.pages, oPg.total)}`
        : `<div class="empty">没有符合筛选条件的孤立文件。</div>`}`
    : `<div class="empty">没有孤立文件，字幕库目录和记录是一致的。</div>`;
  root.innerHTML = `
    <header class="page-head">
      <div><h1>字幕库管理</h1><p>查看字幕库占用，删除没有任何记录指向的孤立字幕文件，或按作品整体清空字幕。视频本身不会被改动。</p></div>
      <div class="muted">主字幕库目录：${h(m.libRoot)}</div>
    </header>
    <div class="lb-stats">
      <div class="card lb-stat"><span class="muted">作品</span><strong>${m.works.length}</strong></div>
      <div class="card lb-stat"><span class="muted">集</span><strong>${m.episodes}</strong></div>
      <div class="card lb-stat"><span class="muted">字幕文件</span><strong>${m.subs}</strong></div>
      <div class="card lb-stat"><span class="muted">库占用</span><strong>${formatSize(m.bytes)}</strong></div>
      <div class="card lb-stat"><span class="muted">孤立文件</span><strong>${m.orphanTotal}</strong></div>
    </div>
    <section class="card">
      <div class="card-head">
        <div><h2>作品</h2><p class="muted">删除字幕只删库里和视频旁的字幕文件，视频与作品记录保留；内封字幕不受影响。</p></div>
        <div class="lb-list-bar">
          <input id="lq-mWorks" class="lb-list-q" data-inp="listQ" data-k="mWorks" value="${h(ws.q)}" placeholder="搜索作品" />
          <select data-chg="listF" data-k="mWorks">
            <option value="all" ${ws.f === "all" ? "selected" : ""}>全部类型</option>
            <option value="tv" ${ws.f === "tv" ? "selected" : ""}>剧集</option>
            <option value="movie" ${ws.f === "movie" ? "selected" : ""}>电影</option>
          </select>
        </div>
      </div>
      ${works}
    </section>
    <section class="card">
      <div class="card-head">
        <div><h2>已下载字幕包缓存</h2><p class="muted">在线获取时下载的整季字幕包会保存在字幕库里，再次使用同一字幕包时直接读取本地，不再重复调用 API。</p></div>
        <div class="lb-list-bar">
          ${allPacks.length ? `<input id="lq-mPacks" class="lb-list-q" data-inp="listQ" data-k="mPacks" value="${h(ps.q)}" placeholder="搜索字幕包" />` : ""}
          ${providers.length > 1 ? `<select data-chg="listF" data-k="mPacks"><option value="all" ${ps.f === "all" ? "selected" : ""}>全部来源</option>${providers.map((pr) => `<option value="${h(pr)}" ${ps.f === pr ? "selected" : ""}>${h(pr)}</option>`).join("")}</select>` : ""}
          ${allPacks.length ? `<button class="sm danger" data-act="manageDelAllPacks">清空全部缓存（${formatSize(m.packBytes || 0)}）</button>` : ""}
        </div>
      </div>
      ${packsHtml}
    </section>
    <section class="card">
      <div class="card-head"><div><h2>孤立文件</h2><p class="muted">字幕库目录里有、数据库里没有记录的字幕文件。</p></div></div>
      ${orphans}
    </section>`;
}

async function deleteOrphans(paths, all) {
  const n = all ? L.manage.orphanTotal : paths.length;
  if (!n || !confirm(`确定删除 ${n} 个孤立字幕文件吗？删除后无法恢复。`)) return;
  try {
    const d = await libApi("/manage/orphans/delete", { paths, all });
    toast(`已删除 ${d.deleted} 个文件`);
    await loadManage();
  } catch (err) { toast(err.message); }
}

function renderDetail() {
  const w = work();
  if (!w) return `<section class="card lb-detail"><div class="empty">在左侧选择一部作品。</div></section>`;
  const d = L.detail;
  const counts = {};
  L.episodes.forEach((e) => { counts[e.status] = (counts[e.status] || 0) + 1; });
  const stats = Object.keys(STATUS).filter((k) => counts[k]).map((k) => `<span class="chip ${STATUS[k][1]}">${STATUS[k][0]} ${counts[k]}</span>`).join("");
  const tabs = w.type === "movie" ? "" : `<div class="lb-tabs">${d.seasons.map((s) => `<button class="lb-tab ${s.season === L.season ? "active" : ""}" data-act="season" data-arg="${s.season}">S${pad2(s.season)} · ${s.total} 集${s.missing ? ` <span class="muted">+${s.missing} 缺失</span>` : ""}</button>`).join("")}</div>`;
  const allSel = L.episodes.length > 0 && L.selected.size === L.episodes.length;
  const ids = scopeIds();
  const videoDir = (L.episodes.find((e) => e.videoPath) || {}).videoPath;
  const es = listState("ep");
  const eq = es.q.trim().toLowerCase();
  const epFiltered = L.episodes.filter((e) => (es.f === "all" || e.status === es.f) && (!eq || `${e.code} ${e.videoName || ""}`.toLowerCase().includes(eq)));
  const epPg = paginate(epFiltered, es.page, 20);
  es.page = epPg.page;
  const rows = epPg.slice.map((e) => `<tr class="${L.selected.has(e.id) ? "sel" : ""} ${e.missing ? "dim" : ""}">
      <td class="pick"><input type="checkbox" data-chg="sel" data-arg="${e.id}" ${L.selected.has(e.id) ? "checked" : ""} aria-label="选择 ${h(e.code)}" /></td>
      <td><button class="lb-ep-link" data-act="ep" data-arg="${e.id}"><span class="lb-ep-code">${h(e.code)}</span><span class="lb-ep-title" title="${h(e.videoName)}">${h(e.videoName || "视频已删除")}</span></button></td>
      <td>${statusChip(e.status)}</td>
      <td><div class="lb-subchips">${e.subs.map(subChip).join("") || `<span class="muted">—</span>`}</div></td>
      <td class="right"><button class="sm" data-act="ep" data-arg="${e.id}">详情</button></td>
    </tr>`).join("");
  const menu = L.menu === "get" ? `<div class="lb-menu">
      <button data-act="extract"><span>提取内封字幕</span><small>把视频里的文本字幕轨保存成外挂文件</small></button>
      <button data-act="online"><span>${w.type === "movie" ? "在线搜索" : "在线搜索本季"}</span><small>整包下载，自动对应到每一集并按视频名保存</small></button>
      <button data-act="import"><span>导入本地文件</span><small>从 NAS 选字幕文件或压缩包，自动解压、对应、改名</small></button>
    </div>` : L.menu === "more" ? `<div class="lb-menu">
      <button data-act="export"><span>导出字幕（zip）</span><small>把${h(scopeText(ids))}在字幕库里的文件打包下载</small></button>
      <button data-act="glossary"><span>编辑术语表</span><small>AI 翻译时统一人名、地名的译法</small></button>
      <button data-act="folderRule"><span>设为剧集（按文件夹）</span><small>文件夹里的视频没被认成同一部剧时，手动指定；也可在这里取消</small></button>
      <button data-act="delEpisodeSubs"><span style="color:var(--danger)">删除字幕</span><small>删除${h(scopeText(ids))}在字幕库和视频旁的所有字幕文件</small></button>
    </div>` : "";
  return `<section class="card lb-detail">
    <div class="lb-detail-head">
      <div>
        <h2>${h(w.title)}<span class="muted">${w.type === "movie" ? "电影" : "剧集"}${w.year ? ` · ${w.year}` : ""}</span></h2>
        <div class="lb-paths muted">${videoDir ? `<span>视频：${h(videoDir.replace(/\/[^/]+$/, ""))}</span>` : ""}<span>字幕库：${h(d.libDir)}</span></div>
      </div>
      <div class="chips">${stats}</div>
    </div>
    ${tabs}
    <div class="lb-toolbar">
      <div class="lb-menu-wrap"><button data-act="menu" data-arg="get">获取字幕 ▾</button>${L.menu === "get" ? menu : ""}</div>
      <button data-act="merge">合并双语</button>
      <button data-act="ai">AI 翻译</button>
      <div class="lb-menu-wrap"><button data-act="menu" data-arg="more">更多 ▾</button>${L.menu === "more" ? menu : ""}</div>
      <span class="lb-spacer"></span>
      <span class="lb-scope">作用于：${h(scopeText(ids))}${L.selected.size ? ` <button class="link" data-act="clearSel">清除选择</button>` : ""}</span>
      <button class="primary" data-act="oneclick">一键双语</button>
    </div>
    <div class="lb-list-bar" style="margin-bottom:8px">
      <input id="lq-ep" class="lb-list-q" data-inp="listQ" data-k="ep" value="${h(es.q)}" placeholder="搜索集号或文件名" />
      <select data-chg="listF" data-k="ep">
        <option value="all" ${es.f === "all" ? "selected" : ""}>全部状态</option>
        ${Object.keys(STATUS).map((k) => `<option value="${k}" ${es.f === k ? "selected" : ""}>${STATUS[k][0]}</option>`).join("")}
      </select>
    </div>
    <div class="lb-table-wrap"><table>
      <thead><tr><th class="pick"><input type="checkbox" data-chg="selAll" ${allSel ? "checked" : ""} aria-label="全选" /></th><th>集</th><th>状态</th><th>已有字幕</th><th></th></tr></thead>
      <tbody>${rows || `<tr><td colspan="5" class="empty">${L.episodes.length ? "没有符合筛选条件的剧集" : "这一季没有剧集"}</td></tr>`}</tbody>
    </table></div>
    ${renderPager("ep", epPg.page, epPg.pages, epPg.total)}
  </section>`;
}

// ---------- drawer ----------

async function openDrawer(id, silent) {
  try {
    const ep = await libApi(`/episodes/${id}`);
    L.drawer = ep;
    $("libMask").classList.remove("hidden");
    $("libDrawer").classList.remove("hidden");
    drawDrawer();
  } catch (err) {
    if (!silent) toast(err.message);
    closeDrawer();
  }
}
function closeDrawer() {
  L.drawer = null;
  $("libMask").classList.add("hidden");
  $("libDrawer").classList.add("hidden");
}
function drawDrawer() {
  const e = L.drawer;
  if (!e) return;
  const subs = [...e.subs].sort((a, b) => (isBi(b.lang) - isBi(a.lang)) || (b.beside - a.beside) || ((a.kind === "embedded") - (b.kind === "embedded")));
  const cards = subs.map((x) => {
    const name = x.kind === "embedded" ? `内封轨 ${x.name}` : x.name;
    const loc = x.kind === "embedded" ? "在视频文件里" : `${x.libPath ? `字幕库：${h(x.libPath)}` : ""}${x.besidePath ? `<br>视频旁：${h(x.besidePath)}` : ""}`;
    let acts = "";
    if (x.kind === "embedded") {
      acts = x.bitmap ? `<span class="muted">图形字幕，无法提取为文本</span>` : `<button class="sm" data-act="extractOne" data-arg="${x.id}" ${e.missing ? "disabled" : ""}>提取到字幕库</button>`;
    } else {
      acts = `${x.beside ? `<button class="sm" data-act="besideOff" data-arg="${x.id}">从视频旁移除</button>` : `<button class="sm primary" data-act="besideOn" data-arg="${x.id}" ${e.missing || !x.inLibrary ? "disabled" : ""}>放到视频旁</button>`}
        <button class="sm" data-act="previewSub" data-arg="${x.id}">查看内容</button>
        <button class="sm danger" data-act="delSub" data-arg="${x.id}">删除</button>`;
    }
    return `<div class="lb-sub-card ${x.beside ? "on" : ""}">
      <div class="lb-sub-name">${h(name)}</div>
      <div class="chips">${langChip(x.lang)}<span class="chip">${h((x.format || "").toUpperCase())}</span>${x.cues ? `<span class="chip mute">${x.cues} 条</span>` : ""}
        <span class="chip ${x.kind === "embedded" ? "emb" : ""}">${x.kind === "embedded" ? "内封" : `来源：${h(x.originLabel)}`}</span>${x.beside ? `<span class="chip ok">已在视频旁</span>` : ""}</div>
      ${x.sample && x.sample.length ? `<div class="lb-sample">${x.sample.map((t) => `<div>${h(t)}</div>`).join("")}</div>` : ""}
      <div class="lb-loc muted">${loc}</div>
      <div class="lb-toolbar">${acts}</div>
    </div>`;
  }).join("");
  $("libDrawer").innerHTML = `
    <div class="drawer-head">
      <div class="drawer-title">
        <h2>${h(isMovie() ? work().title : `${work().title} ${e.code}`)} ${statusChip(e.status)}</h2>
        <p class="muted" title="${h(e.videoPath)}">${h(e.videoPath || "视频已删除，字幕仍保留在字幕库")}</p>
      </div>
      <button class="sm" data-act="closeDrawer">关闭</button>
    </div>
    <div class="drawer-body">
      <div class="lb-section-title">这一集的字幕 <span class="muted">${e.subs.length} 份</span></div>
      ${cards || `<div class="empty">还没有字幕，用下方按钮获取。</div>`}
    </div>
    <div class="drawer-foot">
      <div class="lb-toolbar">
        <button class="sm" data-act="epScope" data-arg="online">在线搜索</button>
        <button class="sm" data-act="epScope" data-arg="import">导入本地文件</button>
        <button class="sm" data-act="epScope" data-arg="merge">合并双语</button>
        <button class="sm" data-act="epScope" data-arg="ai">AI 翻译</button>
      </div>
    </div>`;
}

// ---------- modal ----------

function openModal(m) {
  M = m;
  $("libModal").classList.remove("hidden");
  drawModal();
}
function closeModal() {
  M = null;
  $("libModal").classList.add("hidden");
  $("libModal").innerHTML = "";
}
function drawModal() {
  if (!M) return;
  const prev = $("libModal").querySelector(".lb-modal-body");
  const top = prev ? prev.scrollTop : 0;
  const v = M.view();
  $("libModal").innerHTML = `<div class="lb-modal-card ${v.wide ? "wide" : ""}" role="dialog" aria-label="${h(v.title)}">
    <div class="lb-modal-head"><div><h2>${h(v.title)}</h2>${v.sub ? `<p>${v.sub}</p>` : ""}</div><button class="sm" data-act="close">关闭</button></div>
    <div class="lb-modal-body">${v.body}</div>
    <div class="lb-modal-foot">${v.foot || ""}</div>
  </div>`;
  const body = $("libModal").querySelector(".lb-modal-body");
  if (body) body.scrollTop = top;
}
function baseModal(extra) {
  const st = L.settings || {};
  return { scope: scopeIds(), beside: st.besideDefault !== false, fmt: (st.style && st.style.format) || "srt", ...extra };
}
async function runTask(promise, msg) {
  try {
    const snap = await promise;
    L.jobs.set(snap.id, snap);
    closeModal();
    toast(msg || "已开始，进度见「任务」");
    renderLibrary();
  } catch (err) {
    toast(err.message);
  }
}

// --- extract ---
function openExtract() {
  openModal(baseModal({
    langs: { zh: true, en: true, bi: true, other: false },
    view() {
      let total = 0;
      const rows = M.scope.map(epById).filter(Boolean).map((e) => {
        const fam = (l) => (isBi(l) ? "bi" : l === "zh" || l === "zh-tw" ? "zh" : l === "en" ? "en" : "other");
        const tr = e.missing ? [] : e.subs.filter((x) => x.kind === "embedded" && !x.bitmap && M.langs[fam(x.lang)]);
        total += tr.length;
        return `<tr><td>${h(e.code)}</td><td><div class="lb-subchips">${tr.map((t) => `<span class="lb-subchip emb">${h(t.name)} · ${h(langName(t.lang))}</span>`).join("") || `<span class="muted">${e.missing ? "视频缺失" : "没有要提取的内封文本轨"}</span>`}</div></td>
          <td>${tr.length ? `<span class="chip ok">提取 ${tr.length} 个</span>` : `<span class="chip mute">跳过</span>`}</td></tr>`;
      }).join("");
      M.total = total;
      return {
        title: `提取内封字幕 · ${seasonLabel()}`,
        sub: h(scopeText(M.scope)),
        body: `<div class="lb-note">合并和 AI 翻译可以直接用内封轨，不用先提取。提取适合想让播放器单独加载某种语言，或者要手动修改字幕的情况。</div>
          <div class="lb-opts"><span class="lb-field">提取语言</span>
            <label class="check"><input type="checkbox" data-chg="lang" data-arg="zh" ${M.langs.zh ? "checked" : ""} /> 中文</label>
            <label class="check"><input type="checkbox" data-chg="lang" data-arg="en" ${M.langs.en ? "checked" : ""} /> 英文</label>
            <label class="check"><input type="checkbox" data-chg="lang" data-arg="bi" ${M.langs.bi ? "checked" : ""} /> 双语</label>
            <label class="check" title="日语、韩语、法语、德语等"><input type="checkbox" data-chg="lang" data-arg="other" ${M.langs.other ? "checked" : ""} /> 其他语言</label></div>
          <div class="lb-table-wrap"><table><thead><tr><th>集</th><th>内封文本轨</th><th>结果</th></tr></thead><tbody>${rows}</tbody></table></div>`,
        foot: `${besideOption()}<button class="primary" data-act="mrun" ${total ? "" : "disabled"}>提取 ${total} 个字幕</button>`,
      };
    },
    run() {
      const langs = Object.keys(M.langs).filter((k) => M.langs[k]);
      runTask(libApi("/extract", { episodeIds: M.scope, langs, beside: M.beside }), "开始提取内封字幕");
    },
  }));
}

// --- pack pane (online + import + cached pack) ---
function packPane() {
  if (M.packLoading) return `<div class="lb-pane"><div class="empty">${M.kind === "online" ? "正在下载并解压字幕包…" : "正在读取文件…"}</div></div>`;
  if (M.packErr) return `<div class="lb-pane"><div class="lb-note warn">${h(M.packErr)}</div></div>`;
  if (!M.pack) return `<div class="lb-pane"><div class="lb-note">${M.kind === "online" ? "在左边选一个结果，会先下载整包再自动对应到每一集。" : "在左边选一个字幕文件或压缩包。"}</div></div>`;
  const p = M.pack;
  if (!p.versions || !p.versions.length) return `<div class="lb-pane"><div class="lb-note warn">包里没有可用的字幕文件。</div></div>`;
  const multi = M.kind !== "online";
  const epOf = (id) => (M.eps ? M.eps.find((e) => e.id === id) : epById(id));
  if (multi && !M.vers) M.vers = new Set(p.versions.filter((x) => x.matched > 0).map((x) => x.key));
  const v = p.versions.find((x) => x.key === M.ver) || p.versions[0];
  M.ver = v.key;
  const isOn = (x) => (multi ? M.vers.has(x.key) : x.key === v.key);
  const vers = p.versions.map((x) => `<label class="lb-ver ${isOn(x) ? "active" : ""}">
      ${multi
        ? `<input type="checkbox" data-chg="mver" data-arg="${h(x.key)}" ${isOn(x) ? "checked" : ""} />`
        : `<input type="radio" name="ver" data-chg="mset" data-k="ver" value="${h(x.key)}" ${isOn(x) ? "checked" : ""} />`}
      <div><div class="lb-ver-title">${h(x.label)} ${langChip(x.lang)}<span class="chip">${h(x.format.toUpperCase())}</span><span class="chip mute">${x.count} 个文件</span><span class="chip ${x.matched === M.scope.length ? "ok" : x.matched ? "warn" : "mute"}">对上 ${x.matched}/${M.scope.length}</span></div>
      ${x.sample && x.sample.length ? `<div class="lb-sample"><div>${h(x.sample[0])}</div></div>` : `<div class="muted lb-mono">${h(x.example)}</div>`}</div>
    </label>`).join("");
  const chosen = p.versions.filter(isOn);
  let n = 0;
  let covered = 0;
  const rows = M.scope.map((epId) => {
    const e = epOf(epId);
    const hits = [];
    let code = e ? e.code : "";
    chosen.forEach((x) => {
      const m = x.mapping.find((mm) => mm.episodeId === epId);
      if (!m) return;
      code = m.code || code;
      if (m.file) hits.push({ m, x });
    });
    n += hits.length;
    if (hits.length) covered++;
    if (!hits.length) {
      return `<tr class="dim"><td>${h(code)}</td><td>—</td><td><span class="chip mute">${chosen.length ? "包里没有" : "未选版本"}</span></td></tr>`;
    }
    return hits.map(({ m, x }, i) => {
      const st = m.existing ? `<span class="chip warn">替换已有</span>` : `<span class="chip ok">新增</span>`;
      const target = `${stemOf(e, M.workTitle)}.${suffixFor(x.lang)}.${x.format}`;
      return `<tr><td>${i === 0 ? h(code) : ""}</td>
        <td><div class="lb-mono">${h(m.file)}</div><div class="lb-mono to">→ ${h(target)}</div></td><td>${st}</td></tr>`;
    }).join("");
  }).join("");
  M.count = n;
  return `<div class="lb-pane">
    <div class="lb-section-title">① ${multi ? "选要导入的版本（可多选）" : "选版本"} <span class="muted">${multi ? `已选 ${p.files} 个文件，按语言和格式归类` : `包里 ${p.files} 个文件，按语言和格式归类`}</span>${p.cached ? ` <span class="chip ok">已命中本地缓存</span>` : ""}</div>
    <div class="lb-vers">${vers}</div>
    <div class="lb-section-title">② 对照表 <span class="muted">${covered}/${M.scope.length} 集能对上${multi ? `，共 ${n} 个字幕` : ""}；绿色是放到视频旁时的名字</span></div>
    <div class="lb-table-wrap"><table class="lb-map"><thead><tr><th>集</th><th>包内文件 → 保存为</th><th>状态</th></tr></thead><tbody>${rows}</tbody></table></div>
  </div>`;
}

function applyPack() {
  if (!M.pack) return;
  const body = { packId: M.pack.id, version: M.ver, episodeIds: M.scope, beside: M.beside };
  if (M.kind !== "online" && M.vers) body.versions = [...M.vers];
  runTask(libApi("/pack/apply", body), `开始入库 ${M.count} 个字幕`);
}

// --- online ---
function openLibOnline() {
  const w = work();
  const q = w.type === "movie" ? `${w.title}${w.year ? ` ${w.year}` : ""}` : `${w.title} S${pad2(L.season)}`;
  openModal(baseModal({
    kind: "online", q, searching: true, results: [], warnings: [], sel: -1, pack: null, count: 0,
    view() {
      let main;
      if (M.searching) main = `<div class="empty">正在搜索已启用的字幕源…</div>`;
      else if (M.err) main = `<div class="lb-note warn">${h(M.err)}</div>`;
      else if (!M.results.length) main = `<div class="lb-note">没有搜到。可以把搜索词改短（只留英文片名），或者用「AI 翻译」把已有的单语字幕翻成双语。</div>`;
      else {
        const cards = M.results.map((r, i) => `<button class="lb-pick ${i === M.sel ? "active" : ""}" data-act="pickResult" data-arg="${i}">
            <div class="lb-pick-title"><span class="prov prov-${h(r.provider)}">${h(providerLabel(r.provider))}</span>${h(r.title || r.release)}</div>
            ${r.release && r.release !== r.title ? `<div class="lb-release">${h(r.release)}</div>` : ""}
            <div class="chips">${r.bilingual ? `<span class="chip ok">双语</span>` : ""}${r.language ? `<span class="chip">${h(r.language)}</span>` : ""}${r.format ? `<span class="chip mute">${h(r.format)}</span>` : ""}${r.downloads ? `<span class="chip mute">下载 ${r.downloads}</span>` : ""}</div>
          </button>`).join("");
        main = `<div class="lb-split"><div class="lb-pick-list">${cards}</div>${packPane()}</div>`;
      }
      const warn = M.warnings.length ? `<div class="lb-note">${M.warnings.map(h).join("；")}</div>` : "";
      return {
        wide: true,
        title: `在线获取字幕 · ${seasonLabel()}`,
        sub: `${h(scopeText(M.scope))}。选一个结果和版本，整包只下载一次，自动对应到每一集。`,
        body: `<div class="lb-search-row"><input data-inp="mset" data-k="q" value="${h(M.q)}" aria-label="搜索词" /><button class="primary" data-act="msearch">搜索</button></div>${warn}${main}`,
        foot: `${besideOption()}<button class="primary" data-act="mrun" ${M.pack && M.count ? "" : "disabled"}>${M.pack ? `下载 ${M.count} 个字幕到字幕库` : "下载到字幕库"}</button>`,
      };
    },
    async search() {
      M.searching = true; M.err = ""; M.results = []; M.pack = null; M.sel = -1;
      drawModal();
      const me = M;
      try {
        const data = await libApi("/online/search", { query: M.q });
        if (M !== me) return;
        M.results = data.items || [];
        M.warnings = data.warnings || [];
      } catch (err) {
        if (M !== me) return;
        M.err = err.message;
      }
      M.searching = false;
      drawModal();
    },
    async pick(i) {
      const r = M.results[i];
      M.sel = i; M.pack = null; M.packErr = ""; M.packLoading = true;
      drawModal();
      const me = M;
      try {
        const pack = await libApi("/pack/online", { provider: r.provider, id: r.id, episodeIds: M.scope });
        if (M !== me || M.sel !== i) return;
        M.pack = pack;
        M.ver = (pack.versions.find((v) => v.matched > 0) || pack.versions[0] || {}).key;
      } catch (err) {
        if (M !== me) return;
        M.packErr = err.message;
      }
      M.packLoading = false;
      drawModal();
    },
    run: applyPack,
  }));
  M.search();
}

// --- import ---
function openImport() {
  const first = L.episodes.find((e) => e.videoPath);
  openModal(baseModal({
    kind: "import", path: "", parent: "", entries: [], files: new Set(), pack: null, count: 0, seq: 0,
    view() {
      const selectable = M.entries.filter((x) => !x.dir);
      const selCount = M.files.size;
      const allSel = selectable.length > 0 && selCount === selectable.length;
      const bar = selectable.length ? `<div class="lb-miss-bar" style="padding:0 0 8px;margin-bottom:6px">
          <span class="muted">已选 ${selCount} / ${selectable.length}</span>
          <div class="lb-miss-ops">
            <button class="sm" data-act="pickAllFiles">${allSel ? "清空选择" : "全选当前文件"}</button>
          </div>
        </div>` : "";
      const items = M.entries.map((x) => x.dir
        ? `<button class="lb-file" data-act="browseDir" data-arg="${h(x.path)}"><span>📁 ${h(x.name)}</span><span class="muted">目录</span></button>`
        : `<button class="lb-file ${M.files.has(x.path) ? "active" : ""}" data-act="pickFile" data-arg="${h(x.path)}"><span>${M.files.has(x.path) ? "☑ " : "☐ "}${h(x.name)}</span><span class="muted">${x.pack ? "压缩包" : "字幕"} · ${formatSize(x.size)}</span></button>`).join("")
        || `<div class="empty">这个目录里没有字幕文件或压缩包</div>`;
      return {
        wide: true,
        title: `导入本地字幕 · ${seasonLabel()}`,
        sub: `${h(scopeText(M.scope))}。可多选文件批量导入，支持 srt / ass / ssa / vtt，以及 zip / rar / 7z 压缩包，会自动解压并按集对应。`,
        body: `<div class="lb-browse-path"><button class="sm" data-act="browseUp" ${M.parent ? "" : "disabled"}>上级</button><input data-inp="mset" data-k="path" value="${h(M.path)}" aria-label="目录" /><button class="sm" data-act="browseGo">打开</button></div>
          <div class="lb-split"><div class="lb-file-list">${bar}${items}</div>${packPane()}</div>`,
        foot: `${besideOption()}<button class="primary" data-act="mrun" ${M.pack && M.count ? "" : "disabled"}>${M.pack ? `导入 ${M.count} 个字幕` : "导入字幕"}</button>`,
      };
    },
    async browse(path) {
      try {
        const data = await api(`/api/browse?path=${encodeURIComponent(path || "")}`);
        M.path = data.path; M.parent = data.parent;
        M.entries = (data.entries || []).filter((x) => x.dir || x.sub || x.pack);
        M.files = new Set(); M.pack = null; M.packErr = ""; M.packLoading = false; M.count = 0;
      } catch (err) {
        toast(err.message);
      }
      drawModal();
    },
    async loadPicked() {
      const paths = [...M.files];
      const seq = ++M.seq;
      if (!paths.length) {
        M.pack = null; M.packErr = ""; M.packLoading = false; M.count = 0;
        drawModal();
        return;
      }
      M.pack = null; M.packErr = ""; M.packLoading = true;
      drawModal();
      const me = M;
      try {
        const pack = await libApi("/pack/local", { paths, episodeIds: M.scope });
        if (M !== me || M.seq !== seq) return;
        M.pack = pack;
        M.vers = null;
        M.ver = (pack.versions.find((v) => v.matched > 0) || pack.versions[0] || {}).key;
      } catch (err) {
        if (M !== me || M.seq !== seq) return;
        M.packErr = err.message;
      }
      M.packLoading = false;
      drawModal();
    },
    pick(path) {
      if (M.files.has(path)) M.files.delete(path);
      else M.files.add(path);
      M.loadPicked();
    },
    pickAll() {
      const selectable = M.entries.filter((x) => !x.dir);
      if (selectable.length && M.files.size === selectable.length) {
        M.files = new Set();
      } else {
        M.files = new Set(selectable.map((x) => x.path));
      }
      M.loadPicked();
    },
    run: applyPack,
  }));
  M.browse(first ? first.videoPath.replace(/\/[^/]+$/, "") : "");
}

// --- merge ---
const LANG_OPTS = [["zh", "简体中文"], ["zh-tw", "繁体中文"], ["en", "英文"]];
const codeToLang = (c) => ({ chs: "zh", cht: "zh-tw", eng: "en" }[c] || (OTHER_LANGS.find((x) => x[3] === c) || [])[0] || "zh");
const pairLabel = () => {
  const st = L.settings || {};
  return `${langName(codeToLang(st.primaryLang || "chs"))} + ${langName(codeToLang(st.secondaryLang || "eng"))}`;
};
const langOptions = (cur) => LANG_OPTS.map(([v, t]) => `<option value="${v}" ${cur === v ? "selected" : ""}>${t}</option>`).join("")
  + `<optgroup label="其他常用语言">${OTHER_LANGS.map(([v, t]) => `<option value="${v}" ${cur === v ? "selected" : ""}>${t}</option>`).join("")}</optgroup>`;

function openMerge() {
  const st = L.settings || {};
  openModal(baseModal({
    p: { lang: codeToLang(st.primaryLang || "chs"), rule: "auto" },
    s: { lang: codeToLang(st.secondaryLang || "eng"), rule: "auto" },
    skip: true, aiFill: false, plan: null, loading: true,
    req() {
      return { episodeIds: M.scope, primary: M.p, secondary: M.s, aiFill: M.aiFill, skipDone: M.skip, format: M.fmt, beside: M.beside };
    },
    async refresh() {
      M.loading = true; M.err = "";
      drawModal();
      const me = M;
      try {
        const plan = await libApi("/merge/plan", M.req());
        if (M !== me) return;
        M.plan = plan;
      } catch (err) {
        if (M !== me) return;
        M.plan = null; M.err = err.message;
      }
      M.loading = false;
      drawModal();
    },
    slot(which) {
      const slot = M[which], opts = M.plan ? M.plan[which === "p" ? "primaryOptions" : "secondaryOptions"] : [];
      const n = M.scope.length;
      return `<div class="lb-slot">
        <div class="lb-slot-head"><strong>${which === "p" ? "主字幕" : "副字幕"}</strong>
          <select data-chg="slot" data-k="${which}.lang" style="width:auto" aria-label="${which === "p" ? "主字幕语言" : "副字幕语言"}">${langOptions(slot.lang)}</select></div>
        <select data-chg="slot" data-k="${which}.rule" aria-label="来源规则">
          <option value="auto" ${slot.rule === "auto" ? "selected" : ""}>自动挑选（内封优先）</option>
          ${opts.map((o) => `<option value="${h(o.value)}" ${slot.rule === o.value ? "selected" : ""}>${h(o.label)} · ${o.count}/${n} 集</option>`).join("")}
        </select>
      </div>`;
    },
    view() {
      const plan = M.plan;
      const cell = (x) => (x ? `<span class="lb-subchip">${h(x.label)}</span>` : `<span class="lb-miss">缺</span>`);
      const act = { merge: ["将合并", "ok"], fill: ["AI 补齐", "accent"], skip: ["跳过", "mute"], missing: ["跳过", "danger"] };
      const rows = plan ? plan.rows.map((r) => `<tr><td>${h(r.code)}</td><td>${cell(r.primary)}</td><td>${cell(r.secondary)}</td><td><span class="chip ${act[r.action][1]}" title="${h(r.note)}">${r.action === "missing" ? h(r.note) : act[r.action][0]}</span></td></tr>`).join("") : "";
      const n = plan ? (plan.counts.merge || 0) + (plan.counts.fill || 0) : 0;
      M.n = n;
      return {
        title: `合并双语 · ${seasonLabel()}`,
        sub: `${h(scopeText(M.scope))}。按规则给每集挑字幕，不用逐集选；个别集不对，打开那一集单独合并。`,
        body: `<div class="lb-rule-grid">${M.slot("p")}${M.slot("s")}</div>
          ${M.err ? `<div class="lb-note warn">${h(M.err)}</div>` : ""}
          <div class="lb-opts">
            <label class="check"><input type="checkbox" data-chg="mplan" data-k="skip" ${M.skip ? "checked" : ""} /> 跳过已有双语的集</label>
            <label class="check"><input type="checkbox" data-chg="mplan" data-k="aiFill" ${M.aiFill ? "checked" : ""} /> 缺一边时用 AI 翻译补齐</label>
            ${formatSelect()}
          </div>
          ${M.loading && !plan ? `<div class="empty">正在生成计划…</div>` : `<div class="lb-table-wrap"><table><thead><tr><th>集</th><th>主字幕</th><th>副字幕</th><th>结果</th></tr></thead><tbody>${rows}</tbody></table></div>`}
          <div class="muted">颜色、字号、排列顺序在「设置 → 字幕显示与输出」里调整 <button class="link" data-act="nav" data-arg="settings">去设置</button></div>`,
        foot: `${besideOption()}<span class="lb-spacer"></span><span class="muted">${plan && plan.counts.fill ? `其中 ${plan.counts.fill} 集需要 AI 补齐` : ""}</span><button class="primary" data-act="mrun" ${n && !M.loading ? "" : "disabled"}>开始合并（${n} 集）</button>`,
      };
    },
    run() {
      runTask(libApi("/merge/run", M.req()), `开始合并 ${M.n} 集`);
    },
  }));
  M.refresh();
}

// --- AI translate ---
function openAI() {
  const st = L.settings || {};
  openModal(baseModal({
    from: "en", mode: "bi", skip: true, plan: null, loading: true, gloss: [], glossDirty: false,
    req() {
      return { episodeIds: M.scope, from: M.from, rule: "auto", mode: M.mode, skipDone: M.skip, format: M.fmt, beside: M.beside };
    },
    async refresh() {
      M.loading = true; M.err = "";
      drawModal();
      const me = M;
      try {
        const plan = await libApi("/translate/plan", M.req());
        if (M !== me) return;
        M.plan = plan;
      } catch (err) {
        if (M !== me) return;
        M.plan = null; M.err = err.message;
      }
      M.loading = false;
      drawModal();
    },
    view() {
      const plan = M.plan, ai = st.ai || {};
      const rows = plan ? plan.rows.map((r) => {
        const chip = r.action === "translate" ? `<span class="chip accent">将翻译</span>` : r.action === "skip" ? `<span class="chip mute">已有双语 · 跳过</span>` : `<span class="chip danger">${h(r.note)}</span>`;
        return `<tr><td>${h(r.code)}</td><td>${r.primary ? `<span class="lb-subchip">${h(r.primary.label)}</span>${r.primary.cues ? ` <span class="muted">${r.primary.cues} 条</span>` : ""}` : "—"}</td><td>${chip}</td></tr>`;
      }).join("") : "";
      const n = plan ? plan.counts.translate || 0 : 0;
      M.n = n;
      const gloss = M.gloss.map((g, i) => `<div class="lb-gloss-row">
          <input data-inp="gloss" data-i="${i}" data-j="src" value="${h(g.src)}" placeholder="原文" aria-label="原文" />
          <input data-inp="gloss" data-i="${i}" data-j="dst" value="${h(g.dst)}" placeholder="译名" aria-label="译名" />
          <button class="sm" data-act="glossDel" data-arg="${i}" aria-label="删除">✕</button></div>`).join("");
      return {
        title: `AI 翻译 · ${seasonLabel()}`,
        sub: `${h(scopeText(M.scope))}。把单语字幕翻成双语，结果存进字幕库，来源标为 AI。`,
        body: `<div class="lb-note">接口：${h(ai.baseUrl || "未配置")} · 模型 ${h(ai.model || "未配置")} · 每批 ${ai.batchSize || 40} 条、并发 ${ai.concurrency || 2}，带上下文翻译，按编号回填时间轴，中断后重跑会接着翻 <button class="link" data-act="nav" data-arg="settings">修改</button></div>
          ${plan && plan.ready ? `<div class="lb-note warn">${h(plan.ready)}</div>` : ""}
          ${M.err ? `<div class="lb-note warn">${h(M.err)}</div>` : ""}
          <div class="lb-opts">
            <span class="lb-field">方向 <select data-chg="mplan" data-k="from"><option value="en" ${M.from === "en" ? "selected" : ""}>英文 → 中文</option><option value="zh" ${M.from === "zh" ? "selected" : ""}>简体中文 → 英文</option><option value="zh-tw" ${M.from === "zh-tw" ? "selected" : ""}>繁体中文 → 英文</option></select></span>
            <span class="lb-field">输出 <select data-chg="mset" data-k="mode"><option value="bi" ${M.mode === "bi" ? "selected" : ""}>双语（原文 + 译文）</option><option value="only" ${M.mode === "only" ? "selected" : ""}>只要译文</option></select></span>
            <label class="check"><input type="checkbox" data-chg="mplan" data-k="skip" ${M.skip ? "checked" : ""} /> 跳过已有双语的集</label>
            ${formatSelect()}
          </div>
          ${M.loading && !plan ? `<div class="empty">正在生成计划…</div>` : `<div class="lb-table-wrap"><table><thead><tr><th>集</th><th>翻译来源</th><th>结果</th></tr></thead><tbody>${rows}</tbody></table></div>`}
          <div class="lb-pane">
            <div class="lb-section-title">术语表 · ${h(work().title)} <span class="muted">整部剧共用，保证人名地名前后一致；为空时会在翻译第一集前自动生成</span></div>
            <div class="lb-gloss">${gloss || `<div class="muted">还没有术语</div>`}</div>
            <div><button class="sm" data-act="glossAdd">+ 添加术语</button></div>
          </div>`,
        foot: `${besideOption()}<span class="lb-spacer"></span><span class="muted">${plan ? `${n} 集 · 约 ${plan.cues} 条 · 约 ${(plan.tokens / 10000).toFixed(1)} 万 tokens（估算）` : ""}</span><button class="primary" data-act="mrun" ${n && plan && !plan.ready ? "" : "disabled"}>开始翻译</button>`,
      };
    },
    async run() {
      try {
        if (M.glossDirty) await saveGlossary(M.gloss);
      } catch (err) {
        toast(err.message);
        return;
      }
      runTask(libApi("/translate/run", M.req()), `开始翻译 ${M.n} 集`);
    },
  }));
  libApi(`/works/${L.workId}/glossary`).then((d) => { if (M) { M.gloss = d.items || []; drawModal(); } }).catch(() => {});
  M.refresh();
}

async function saveGlossary(items) {
  const clean = items.filter((g) => g.src.trim() && g.dst.trim());
  await libApi(`/works/${L.workId}/glossary`, { items: clean }, "PUT");
}

function openGlossary() {
  openModal({
    gloss: [], loading: true,
    view() {
      const rows = M.gloss.map((g, i) => `<div class="lb-gloss-row">
          <input data-inp="gloss" data-i="${i}" data-j="src" value="${h(g.src)}" placeholder="原文" aria-label="原文" />
          <input data-inp="gloss" data-i="${i}" data-j="dst" value="${h(g.dst)}" placeholder="译名" aria-label="译名" />
          <button class="sm" data-act="glossDel" data-arg="${i}" aria-label="删除">✕</button></div>`).join("");
      return {
        title: `术语表 · ${work().title}`,
        sub: "AI 翻译这部作品时会按这里统一人名、地名等译法。",
        body: M.loading ? `<div class="empty">读取中…</div>` : `<div class="lb-gloss">${rows || `<div class="muted">还没有术语</div>`}</div><div><button class="sm" data-act="glossAdd">+ 添加术语</button></div>`,
        foot: `<span></span><button class="primary" data-act="mrun">保存</button>`,
      };
    },
    async run() {
      try {
        await saveGlossary(M.gloss);
        closeModal();
        toast("术语表已保存");
      } catch (err) {
        toast(err.message);
      }
    },
  });
  libApi(`/works/${L.workId}/glossary`).then((d) => { if (M) { M.gloss = d.items || []; M.loading = false; drawModal(); } }).catch((err) => toast(err.message));
}

// --- folder rule ---
function openFolderRule() {
  openModal({
    loading: true, folders: [], dir: "", title: "", year: "", season: 1, preview: null, err: "", seq: 0,
    cur() { return M.folders.find((f) => f.dir === M.dir); },
    pickDir(dir) {
      M.dir = dir;
      const f = M.cur();
      M.title = f ? f.title : "";
      M.year = f && f.year ? String(f.year) : "";
      M.season = f && f.rule && f.rule.season ? f.rule.season : 1;
      M.refresh();
    },
    req() { return { dir: M.dir, title: String(M.title).trim(), year: Number(M.year) || 0, season: Number(M.season) || 0 }; },
    async refresh() {
      if (!M.dir) { drawModal(); return; }
      const me = M, seq = ++M.seq;
      M.err = "";
      drawModal();
      try {
        const p = await libApi("/folder-rules/preview", M.req());
        if (M !== me || M.seq !== seq) return;
        M.preview = p;
      } catch (err) {
        if (M !== me || M.seq !== seq) return;
        M.preview = null; M.err = err.message;
      }
      drawModal();
    },
    view() {
      const f = M.cur();
      const opts = M.folders.map((x) => `<option value="${h(x.dir)}" ${x.dir === M.dir ? "selected" : ""}>${h(x.dir)} · ${x.videos} 个视频${x.rule ? " · 已指定为剧集" : ""}</option>`).join("");
      const items = M.preview ? M.preview.items : [];
      const rows = items.slice(0, 300).map((x) => `<tr><td class="lb-mono">${h(x.video)}</td><td><span class="lb-ep-code">${h(x.code)}</span></td></tr>`).join("");
      const dup = new Set(), dups = new Set();
      items.forEach((x) => { if (dup.has(x.code)) dups.add(x.code); dup.add(x.code); });
      return {
        wide: true,
        title: "设为剧集（按文件夹）",
        sub: "把所选文件夹（含子文件夹）里的全部视频归为同一部剧集，之后每次扫描都按这个规则。",
        body: M.loading ? `<div class="empty">读取中…</div>` : !M.folders.length ? `<div class="lb-note warn">这部作品没有可用的视频文件夹（视频不在媒体库目录里，或已被删除）。</div>` : `
          <div class="lb-note">季号：文件名里有 S01E02 时按它；放在「Season 2」「S02」「第2季」这类子文件夹里时用文件夹的季号；否则用下面的默认季。<br>
            集号：先认 S01E02、第2集、EP02、「- 02」、[02]；都没有时取同目录文件名里变化的那个数字；仍然没有就按文件名排序编号。</div>
          <div class="lb-opts" style="flex-direction:column;align-items:stretch;gap:8px">
            <span class="lb-field">文件夹 <select data-chg="fdir" style="flex:1">${opts}</select></span>
            <span class="lb-field">剧名 <input data-inp="mset" data-chg="mplan" data-k="title" value="${h(M.title)}" placeholder="留空用文件夹名" style="flex:1" /></span>
            <span class="lb-field">年份 <input data-inp="mset" data-chg="mplan" data-k="year" value="${h(M.year)}" placeholder="可选" style="width:90px" />
              默认季 <input type="number" min="0" data-inp="mset" data-chg="mplan" data-k="season" value="${h(M.season)}" style="width:70px" /></span>
          </div>
          ${M.err ? `<div class="lb-note warn">${h(M.err)}</div>` : ""}
          ${dups.size ? `<div class="lb-note warn">有 ${dups.size} 个集号重复（${[...dups].slice(0, 5).map(h).join("、")}${dups.size > 5 ? "…" : ""}），可能是同一集的多个版本，或文件名里没有可识别的集号。</div>` : ""}
          <div class="lb-section-title">识别预览 <span class="muted">${items.length} 个视频${items.length > 300 ? "，只显示前 300 个" : ""}</span></div>
          <div class="lb-table-wrap"><table><thead><tr><th>视频（相对文件夹）</th><th>识别为</th></tr></thead><tbody>${rows || `<tr><td colspan="2" class="empty">${M.preview ? "这个文件夹里没有已索引的视频" : "生成预览中…"}</td></tr>`}</tbody></table></div>`,
        foot: `${f && f.rule ? `<button class="danger" data-act="frDel">取消指定，恢复自动识别</button>` : "<span></span>"}<span class="lb-spacer"></span><button class="primary" data-act="mrun" ${M.dir && items.length && !M.err ? "" : "disabled"}>保存并重新归类</button>`,
      };
    },
    async run() {
      try {
        const d = await libApi("/folder-rules", M.req(), "PUT");
        closeModal();
        toast(`已设为剧集，重新归类 ${d.moved} 个视频`);
        await afterRegroup(d.workId);
      } catch (err) { toast(err.message); }
    },
    async remove() {
      if (!confirm("取消后这个文件夹的视频会恢复按文件名自动识别，可能又被拆成多部作品。确定吗？")) return;
      try {
        const d = await libApi("/folder-rules/delete", { dir: M.dir });
        closeModal();
        toast(`已恢复自动识别，重新归类 ${d.moved} 个视频`);
        await afterRegroup(d.workId);
      } catch (err) { toast(err.message); }
    },
  });
  const me = M;
  libApi(`/works/${L.workId}/folders`).then((d) => {
    if (M !== me) return;
    M.folders = d.folders || [];
    M.loading = false;
    if (d.default) M.pickDir(d.default); else drawModal();
  }).catch((err) => { toast(err.message); closeModal(); });
}

async function afterRegroup(workId) {
  L.detail = null;
  L.workId = null;
  L.selected.clear();
  try {
    await loadLibStatus();
    if (workId) await selectWork(workId, false);
    await loadWorks(true);
  } catch (err) { toast(err.message); }
}

// --- import a cached pack (字幕库管理) ---
function openCachedPack(key, name) {
  openModal({
    kind: "cache", key, name, loading: true, err: "", pack: null, packId: "", count: 0, scope: [], eps: [],
    matched: false, workId: 0, workTitle: "", workType: "", season: -1, seasons: [],
    picking: false, q: "", results: null, searching: false,
    beside: (L.settings || {}).besideDefault !== false,
    view() {
      let body;
      if (M.loading) body = `<div class="empty">正在读取字幕包…</div>`;
      else if (M.err) body = `<div class="lb-note warn">${h(M.err)}</div>`;
      else {
        const seasonSel = M.workId && M.workType === "tv" && M.seasons.length
          ? `<select data-chg="cacheSeason" aria-label="季"><option value="-1" ${M.season < 0 ? "selected" : ""}>全部季</option>${M.seasons.map((s) => `<option value="${s}" ${s === M.season ? "selected" : ""}>第 ${s} 季</option>`).join("")}</select>`
          : "";
        const target = `<div class="lb-opts"><span class="lb-field">导入到</span>
            ${M.workId ? `<strong>${h(M.workTitle)}</strong> <span class="muted">${M.workType === "movie" ? "电影" : "剧集"}</span> ${seasonSel}` : `<span class="muted">未选择作品</span>`}
            <button class="sm" data-act="cachePicker">${M.picking ? "收起" : M.workId ? "更换作品" : "选择作品"}</button></div>`;
        const hint = M.matched
          ? `<div class="lb-note">已按字幕包名称自动匹配到「${h(M.workTitle)}」${M.workType === "tv" ? (M.season >= 0 ? `第 ${M.season} 季` : "（全部季）") : ""}，不对可以更换。</div>`
          : M.workId ? "" : `<div class="lb-note warn">没能根据字幕包名称在媒体库里找到对应的作品，请搜索并选择要导入到哪部作品。</div>`;
        let picker = "";
        if (M.picking) {
          const list = M.searching
            ? `<div class="empty">搜索中…</div>`
            : M.results && M.results.length
              ? `<div class="lb-pick-list">${M.results.map((w) => `<button class="lb-pick ${w.id === M.workId ? "active" : ""}" data-act="cachePickWork" data-arg="${w.id}">
                  <div class="lb-pick-title">${h(w.title)}${w.year ? ` <span class="muted">(${w.year})</span>` : ""}</div>
                  <div class="chips"><span class="chip">${w.type === "movie" ? "电影" : "剧集"}</span><span class="chip mute">${w.total} 集</span></div></button>`).join("")}</div>`
              : M.results ? `<div class="lb-note">没有搜到作品，可以换个关键词（片名或视频文件名的一部分）。</div>` : "";
          picker = `<div class="lb-search-row"><input data-inp="mset" data-k="q" value="${h(M.q)}" placeholder="搜索媒体库里的作品或视频文件名" aria-label="搜索作品" /><button class="primary" data-act="msearch">搜索</button></div>${list}`;
        }
        let pane = "";
        if (M.workId && !M.packLoading && !M.packErr && !M.scope.length) pane = `<div class="lb-note warn">这个作品${M.season >= 0 ? "在这一季" : ""}没有可用的视频。</div>`;
        else if (M.workId || M.packLoading || M.packErr) pane = packPane();
        body = `${target}${hint}${picker}${pane}`;
      }
      return {
        wide: true,
        title: "导入缓存的字幕包",
        sub: h(M.name),
        body,
        foot: `${besideOption()}<button class="primary" data-act="mrun" ${M.pack && M.workId && M.count && !M.packLoading ? "" : "disabled"}>${M.pack && M.workId ? `导入 ${M.count} 个字幕` : "导入字幕"}</button>`,
      };
    },
    async search() {
      M.picking = true; M.searching = true;
      drawModal();
      const me = M;
      try {
        const d = await libApi(`/works?${new URLSearchParams({ q: M.q.trim(), limit: 30, sort: "name" })}`);
        if (M !== me) return;
        M.results = d.items || [];
      } catch (err) {
        if (M !== me) return;
        M.results = [];
        toast(err.message);
      }
      M.searching = false;
      drawModal();
    },
    async setTarget(id, season) {
      const me = M;
      M.packLoading = true; M.packErr = ""; M.picking = false;
      drawModal();
      try {
        const d = await libApi(`/works/${id}`);
        if (M !== me) return;
        if (id !== M.workId) M.matched = false;
        M.workId = id; M.workTitle = d.work.title; M.workType = d.work.type;
        M.seasons = (d.seasons || []).filter((s) => s.total > 0).map((s) => s.season);
        if (season === undefined) season = d.work.type === "tv" && M.seasons.length === 1 ? M.seasons[0] : -1;
        if (d.work.type !== "tv") season = -1;
        M.season = season;
        const ed = await libApi(`/works/${id}/episodes${season >= 0 ? `?season=${season}` : ""}`);
        if (M !== me) return;
        M.eps = (ed.episodes || []).filter((e) => !e.missing);
        M.scope = M.eps.map((e) => e.id);
        M.pack = await libApi("/pack/remap", { packId: M.packId, episodeIds: M.scope });
        if (M !== me) return;
        M.vers = null;
      } catch (err) {
        if (M !== me) return;
        M.packErr = err.message;
      }
      M.packLoading = false;
      drawModal();
    },
    run: applyPack,
  });
  const me = M;
  libApi("/manage/packs/open", { key }).then((d) => {
    if (M !== me) return;
    M.loading = false;
    M.pack = d.pack; M.packId = d.pack.id; M.q = d.query || "";
    if (d.matched) {
      M.matched = true;
      M.workId = d.workId;
      M.setTarget(d.workId, d.season);
      return;
    }
    M.search();
  }).catch((err) => {
    if (M !== me) return;
    M.loading = false; M.err = err.message;
    drawModal();
  });
}

// --- one click ---
function openOneClick() {
  openModal(baseModal({
    merge: true, online: true, ai: true, plan: null, loading: true,
    req() {
      return { episodeIds: M.scope, merge: M.merge, online: M.online, ai: M.ai, format: M.fmt, beside: M.beside };
    },
    async refresh() {
      M.loading = true; M.err = "";
      drawModal();
      const me = M;
      try {
        const plan = await libApi("/oneclick/plan", M.req());
        if (M !== me) return;
        M.plan = plan;
      } catch (err) {
        if (M !== me) return;
        M.plan = null; M.err = err.message;
      }
      M.loading = false;
      drawModal();
    },
    view() {
      const plan = M.plan;
      const pair = (plan && plan.pair) || pairLabel();
      const meta = { merge: ["合并现有字幕", "accent"], online: ["在线下载", "ok"], ai: ["AI 翻译", "warn"], skip: ["已有双语 · 跳过", "mute"], none: ["处理不了", "danger"] };
      const rows = plan ? plan.rows.map((r) => `<tr><td>${h(r.code)}</td><td><span class="chip ${meta[r.action][1]}">${meta[r.action][0]}</span></td><td class="muted">${h(r.note)}</td></tr>`).join("") : "";
      const cnt = plan ? plan.counts : {};
      const todo = (cnt.merge || 0) + (cnt.online || 0) + (cnt.ai || 0);
      M.todo = todo;
      const sum = ["merge", "online", "ai", "skip", "none"].filter((k) => cnt[k]).map((k) => `<span class="chip ${meta[k][1]}">${meta[k][0].replace(" · 跳过", "")} ${cnt[k]} 集</span>`).join("");
      const picks = plan && plan.online && plan.online.length
        ? `<div class="lb-note">在线字幕包：${plan.online.map((o) => `${isMovie() ? "" : `S${pad2(o.season)} `}${h(providerLabel(o.provider))} · ${h(o.title)}${o.lang ? `（${h(o.lang)}）` : ""}${o.more ? `，另有 ${o.more} 个备选` : ""}`).join("；")}。包里没有现成的${h(pair)}时，会用包里的两份单语合并。</div>`
        : "";
      const warns = plan && plan.warnings && plan.warnings.length ? `<div class="lb-note warn">${plan.warnings.map(h).join("；")}</div>` : "";
      const aiWarn = plan && plan.aiReady ? `<div class="lb-note warn">${h(plan.aiReady)} <button class="link" data-act="nav" data-arg="settings">去设置</button></div>` : "";
      return {
        title: `一键双语 · ${seasonLabel()}`,
        sub: `${h(scopeText(M.scope))}。目标是设置里的主字幕 + 副字幕：<strong>${h(pair)}</strong>。每集按顺序找最省事的办法：已有 → 合并现有字幕 → 在线下载 → AI 翻译。`,
        body: `<div class="lb-opts"><span class="lb-field">允许使用</span>
            <label class="check"><input type="checkbox" data-chg="mplan" data-k="merge" ${M.merge ? "checked" : ""} /> 合并现有字幕</label>
            <label class="check"><input type="checkbox" data-chg="mplan" data-k="online" ${M.online ? "checked" : ""} /> 在线下载</label>
            <label class="check"><input type="checkbox" data-chg="mplan" data-k="ai" ${M.ai ? "checked" : ""} /> AI 翻译</label>
            ${formatSelect()}</div>
          ${M.err ? `<div class="lb-note warn">${h(M.err)}</div>` : ""}
          ${M.loading ? `<div class="empty">正在生成方案${M.online ? "（会先按剧名搜索整季字幕包，搜不到再按视频文件搜索，稍等几秒）" : ""}…</div>` : `<div class="lb-summary">${sum}</div>${picks}${warns}${aiWarn}
          <div class="lb-table-wrap"><table><thead><tr><th>集</th><th>方案</th><th>说明</th></tr></thead><tbody>${rows}</tbody></table></div>`}`,
        foot: `${besideOption()}<button class="primary" data-act="mrun" ${todo && !M.loading ? "" : "disabled"}>开始处理（${todo} 集）</button>`,
      };
    },
    run() {
      runTask(libApi("/oneclick/run", M.req()), `开始处理 ${M.todo} 集`);
    },
  }));
  M.refresh();
}

async function previewSub(id) {
  openModal({ text: "", name: "", loading: true,
    view() {
      return { title: "字幕内容", sub: h(M.name), body: M.loading ? `<div class="empty">读取中…</div>` : `<div class="lb-preview">${h(M.text)}</div>`, foot: `<span></span><button data-act="close">关闭</button>` };
    },
  });
  try {
    const d = await libApi(`/subs/${id}/text`);
    if (M) { M.text = d.text; M.name = d.name; M.loading = false; drawModal(); }
  } catch (err) {
    toast(err.message);
    closeModal();
  }
}

// ---------- tasks page ----------

const JOB_KIND = { scan: "扫描", extract: "提取", import: "入库", merge: "合并", translate: "AI 翻译", oneclick: "一键双语" };

function renderTasks() {
  const root = $("page-tasks");
  if (root.classList.contains("hidden")) return;
  const ts = listState("tasks");
  const tq = ts.q.trim().toLowerCase();
  const allJobs = [...L.jobs.values()].sort((a, b) => new Date(b.createdAt) - new Date(a.createdAt));
  const filtered = allJobs.filter((j) => {
    const active = j.status === "running" || j.status === "queued";
    const statusOk = ts.f === "all" || (ts.f === "active" && active) || (ts.f === "done" && j.status === "done") || (ts.f === "error" && (j.status === "error" || j.status === "cancelled"));
    const title = j.title || `转换合并 · ${j.total} 个文件`;
    return statusOk && (!tq || `${title} ${JOB_KIND[j.kind] || ""}`.toLowerCase().includes(tq));
  });
  const pg = paginate(filtered, ts.page, 15);
  ts.page = pg.page;
  const list = pg.slice.map((j) => {
    const pct = j.total ? Math.round((j.done / j.total) * 100) : 0;
    const active = j.status === "running" || j.status === "queued";
    const chip = active ? `<span class="chip accent">进行中 ${j.done}/${j.total}</span>`
      : j.status === "done" ? `<span class="chip ok">完成</span>`
      : j.status === "cancelled" ? `<span class="chip mute">已取消</span>` : `<span class="chip danger">${h(j.message)}</span>`;
    const title = j.title || `转换合并 · ${j.total} 个文件`;
    const items = j.files.length > 1 || j.kind !== "scan" ? j.files.map((f) => {
      const label = f.label || f.path.split("/").pop();
      const p = Math.round((f.progress || 0) * 100);
      const msg = f.error ? `<span class="msg err">${h(f.error)}</span>` : `<span class="msg" title="${h(f.output || "")}">${h(f.message || f.status)}${f.output ? ` · ${h(f.output.split("/").pop())}` : ""}</span>`;
      return `<div class="lb-job-item"><span title="${h(label)}" style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap">${h(label)}</span>${msg}<span class="muted">${f.status === "running" ? `${p}%` : ""}</span></div>`;
    }).join("") : `<div class="muted">${h(j.files[0] ? j.files[0].message : "")}</div>`;
    return `<div class="lb-job">
      <div class="lb-job-row"><div><strong>${h(title)}</strong><div class="muted">${JOB_KIND[j.kind] || "转换合并"} · ${new Date(j.createdAt).toLocaleString()}</div></div>
        <div class="lb-toolbar">${chip}${active ? `<button class="sm" data-act="cancelJob" data-arg="${j.id}">取消</button>` : ""}</div></div>
      <div class="lb-bar"><span style="width:${pct}%"></span></div>
      <div class="lb-job-items">${items}</div>
    </div>`;
  }).join("");
  root.innerHTML = `<header class="page-head">
      <div><h1>任务</h1><p>扫描、下载、提取、合并、AI 翻译都在后台跑，可以离开页面；重启服务后历史会清空。</p></div>
      <div class="lb-list-bar">
        <input id="lq-tasks" class="lb-list-q" data-inp="listQ" data-k="tasks" value="${h(ts.q)}" placeholder="搜索任务" />
        <select data-chg="listF" data-k="tasks">
          <option value="all" ${ts.f === "all" ? "selected" : ""}>全部状态</option>
          <option value="active" ${ts.f === "active" ? "selected" : ""}>进行中</option>
          <option value="done" ${ts.f === "done" ? "selected" : ""}>已完成</option>
          <option value="error" ${ts.f === "error" ? "selected" : ""}>失败/已取消</option>
        </select>
      </div>
    </header>
    <section class="card" style="padding:0">${list || `<div class="empty">${allJobs.length ? "没有符合筛选条件的任务。" : "还没有任务。在媒体库管理里获取、合并或翻译字幕后，进度会显示在这里。"}</div>`}${renderPager("tasks", pg.page, pg.pages, pg.total)}</section>`;
}

function renderBadge() {
  const n = runningJobs().length;
  $("jobBadge").textContent = n;
  $("jobBadge").classList.toggle("hidden", !n);
}

let refreshTimer = null;
function onJob(job) {
  const prev = L.jobs.get(job.id);
  L.jobs.set(job.id, job);
  renderBadge();
  renderTasks();
  const finished = ["done", "error", "cancelled"].includes(job.status);
  const progressed = prev && (prev.done !== job.done || (finished && prev.status !== job.status));
  if (progressed || (!prev && finished)) {
    clearTimeout(refreshTimer);
    refreshTimer = setTimeout(async () => {
      if (finished) await loadLibStatus().catch(() => {});
      refreshLibrary();
    }, finished ? 100 : 600);
    if (finished && prev && prev.status !== job.status && job.kind && job.kind !== "scan") {
      toast(`${job.title}：${job.message}`);
    }
  } else if (!prev || prev.status !== job.status) {
    renderLibrary();
  }
}

// ---------- settings ----------

function applyQuickMergeMenu(show) {
  const btn = $("navWorkBtn");
  if (btn) btn.classList.toggle("hidden", !show);
  if (!show && location.hash === "#work" && typeof showPage === "function") {
    showPage("library");
  }
}

function renderDirRows(containerId, list, placeholder, minOne) {
  const box = $(containerId);
  if (!box) return;
  const rows = list && list.length ? list : [""];
  box.innerHTML = rows.map((p, i) => `<div class="lb-dir-row">
    <input spellcheck="false" value="${h(p)}" placeholder="${h(placeholder)}" data-dir-row="${containerId}" />
    <button type="button" class="sm danger" data-dir-del="${containerId}" data-idx="${i}" ${minOne && rows.length <= 1 ? "disabled" : ""}>删除</button>
  </div>`).join("");
}

function readDirRows(containerId) {
  const box = $(containerId);
  if (!box) return [];
  return [...box.querySelectorAll("input[data-dir-row]")].map((el) => el.value.trim()).filter(Boolean);
}

function fillSettings(st) {
  L.settings = st;
  renderDirRows("setMediaRoots", st.mediaRoots || [], "/path/to/media", false);
  renderDirRows("setLibRoots", (st.libRoots && st.libRoots.length) ? st.libRoots : (st.libRoot ? [st.libRoot] : []), "/path/to/subtitles", true);
  $("setShowQuick").checked = !!st.showQuickMerge;
  applyQuickMergeMenu(!!st.showQuickMerge);
  $("setBeside").checked = !!st.besideDefault;
  $("setNaming").value = st.naming;
  $("setConflict").value = st.conflict;
  $("setPrimaryLang").value = st.primaryLang;
  $("setSecondaryLang").value = st.secondaryLang;
  const ai = st.ai || {};
  $("aiBase").value = ai.baseUrl || "";
  $("aiModel").value = ai.model || "";
  $("aiKey").value = ai.apiKey || "";
  $("aiBatch").value = ai.batchSize || 40;
  $("aiConc").value = ai.concurrency || 2;
  $("aiAutoGloss").checked = !!ai.autoGlossary;
  applyStyleToForm(st.style);
  renderStylePreview();
}

function collectSettings() {
  const st = L.settings || {};
  const libRoots = readDirRows("setLibRoots");
  const mediaRoots = readDirRows("setMediaRoots");
  return {
    mediaRoots,
    libRoot: libRoots[0] || "",
    libRoots,
    showQuickMerge: $("setShowQuick").checked,
    besideDefault: $("setBeside").checked,
    naming: $("setNaming").value,
    conflict: $("setConflict").value,
    primaryLang: $("setPrimaryLang").value,
    secondaryLang: $("setSecondaryLang").value,
    style: currentStyle(),
    ai: {
      baseUrl: $("aiBase").value.trim(),
      model: $("aiModel").value.trim(),
      apiKey: $("aiKey").value.trim(),
      batchSize: Number($("aiBatch").value) || 40,
      concurrency: Number($("aiConc").value) || 2,
      temperature: (st.ai && st.ai.temperature) || 0.3,
      autoGlossary: $("aiAutoGloss").checked,
    },
  };
}

let saveTimer = null;
function saveSettingsSoon() {
  clearTimeout(saveTimer);
  $("settingsStatus").textContent = "保存中…";
  saveTimer = setTimeout(async () => {
    try {
      const prevLib = JSON.stringify((L.settings && L.settings.libRoots) || []);
      const prevMedia = JSON.stringify((L.settings && L.settings.mediaRoots) || []);
      const st = await libApi("/settings", collectSettings(), "PUT");
      fillSettings(st);
      $("settingsStatus").textContent = "已保存";
      if (prevLib !== JSON.stringify(st.libRoots || []) || prevMedia !== JSON.stringify(st.mediaRoots || [])) {
        toast("目录已修改，记得到「媒体库管理」重新扫描");
      }
    } catch (err) {
      $("settingsStatus").textContent = err.message;
      toast(err.message);
    }
  }, 350);
}

async function loadSettings() {
  const st = await libApi("/settings");
  fillSettings(st);
  const legacy = legacyStyle();
  if (legacy) {
    applyStyleToForm(legacy);
    renderStylePreview();
    saveSettingsSoon();
  }
  $("primaryLang").value = st.primaryLang;
  $("secondaryLang").value = st.secondaryLang;
  const roots = await api("/api/roots");
  L.roots = roots.roots || [];
}

["setShowQuick", "setBeside", "setNaming", "setConflict", "setPrimaryLang", "setSecondaryLang", "aiBase", "aiModel", "aiKey", "aiBatch", "aiConc", "aiAutoGloss"].forEach((id) => {
  $(id).addEventListener("change", saveSettingsSoon);
});
$("addMediaRootBtn").onclick = () => {
  const cur = readDirRows("setMediaRoots");
  cur.push("");
  renderDirRows("setMediaRoots", cur, "/path/to/media", false);
  const inputs = $("setMediaRoots").querySelectorAll("input");
  if (inputs.length) inputs[inputs.length - 1].focus();
};
$("addLibRootBtn").onclick = () => {
  const cur = readDirRows("setLibRoots");
  cur.push("");
  renderDirRows("setLibRoots", cur, "/path/to/subtitles", true);
  const inputs = $("setLibRoots").querySelectorAll("input");
  if (inputs.length) inputs[inputs.length - 1].focus();
};
["setMediaRoots", "setLibRoots"].forEach((cid) => {
  $(cid).addEventListener("change", (ev) => {
    if (ev.target.matches("input[data-dir-row]")) saveSettingsSoon();
  });
  $(cid).addEventListener("click", (ev) => {
    const btn = ev.target.closest("button[data-dir-del]");
    if (!btn || btn.disabled) return;
    const idx = Number(btn.dataset.idx);
    const cur = [...$(cid).querySelectorAll("input[data-dir-row]")].map((el) => el.value.trim());
    cur.splice(idx, 1);
    renderDirRows(cid, cur, cid === "setMediaRoots" ? "/path/to/media" : "/path/to/subtitles", cid === "setLibRoots");
    saveSettingsSoon();
  });
});
document.addEventListener("stylechange", saveSettingsSoon);

$("aiTestBtn").onclick = async () => {
  const s = collectSettings().ai;
  $("aiTestStatus").textContent = "测试中…";
  try {
    const d = await libApi("/ai/test", s);
    $("aiTestStatus").textContent = `连接正常，模型回复：${d.reply}`;
  } catch (err) {
    $("aiTestStatus").textContent = err.message;
  }
};

// ---------- actions ----------

const ACT = {
  nav(p) { if (M) closeModal(); if (L.drawer) closeDrawer(); L.menu = ""; showPage(p); },
  async work(id) {
    L.menu = "";
    try { await selectWork(Number(id)); } catch (err) { toast(err.message); }
  },
  async season(n) {
    L.season = Number(n); L.selected.clear();
    try { await loadEpisodes(); } catch (err) { toast(err.message); }
    renderLibrary();
  },
  filter(f) { L.status = f; loadWorks(true).catch((e) => toast(e.message)); },
  more() { loadWorks(false).catch((e) => toast(e.message)); },
  pager(arg) {
    const [key, p] = String(arg || "").split(":");
    const st = listState(key);
    st.page = Math.max(1, Number(p) || 1);
    rerenderList(key);
  },
  async rescan() {
    try {
      const snap = await libApi("/scan", {});
      L.jobs.set(snap.id, snap);
      L.lib.scanning = true;
      renderLibrary();
      toast("开始扫描媒体库");
    } catch (err) { toast(err.message); }
  },
  menu(which) { L.menu = L.menu === which ? "" : which; renderLibrary(); },
  extract() { L.menu = ""; renderLibrary(); openExtract(); },
  online() { L.menu = ""; renderLibrary(); openLibOnline(); },
  import() { L.menu = ""; renderLibrary(); openImport(); },
  merge() { openMerge(); },
  ai() { openAI(); },
  oneclick() { openOneClick(); },
  glossary() { L.menu = ""; renderLibrary(); openGlossary(); },
  folderRule() { L.menu = ""; renderLibrary(); openFolderRule(); },
  frDel() { if (M && M.remove) M.remove(); },
  search() {
    const input = $("lbQuery");
    if (input) L.q = input.value;
    loadWorks(true).catch((e) => toast(e.message));
  },
  export() {
    L.menu = ""; renderLibrary();
    const ids = scopeIds();
    if (!ids.length) return;
    location.href = `/api/library/export?ids=${ids.join(",")}`;
  },
  async delEpisodeSubs() {
    L.menu = ""; renderLibrary();
    const ids = scopeIds();
    if (!confirm(`确定删除「${scopeText(ids)}」在字幕库和视频旁的所有字幕文件吗？内封字幕不受影响。`)) return;
    try {
      const d = await libApi("/episodes/delete-subs", { episodeIds: ids });
      toast(`已删除 ${d.deleted} 份字幕`);
      L.selected.clear();
      refreshLibrary();
    } catch (err) { toast(err.message); }
  },
  clearSel() { L.selected.clear(); renderLibrary(); },
  missExport() {
    const ids = missTargets().map((e) => e.id);
    if (ids.length) location.href = `/api/library/export?ids=${ids.join(",")}`;
  },
  async missDelete() {
    const ids = (L.missing || []).filter((e) => L.missSel.has(e.id)).map((e) => e.id);
    if (!ids.length) return;
    if (!confirm(`确定删除这 ${ids.length} 集的字幕吗？视频已经不在了，字幕删除后无法恢复。`)) return;
    try {
      const d = await libApi("/episodes/delete-subs", { episodeIds: ids });
      toast(`已删除 ${d.deleted} 份字幕`);
      L.missSel.clear();
      refreshLibrary();
    } catch (err) { toast(err.message); }
  },
  async manageDelWork(id, el) {
    if (!confirm(`确定删除「${el.dataset.title}」在字幕库和视频旁的全部字幕文件吗？视频和作品记录会保留，内封字幕不受影响。`)) return;
    try {
      const d = await libApi(`/works/${id}/delete-subs`, {});
      toast(`已删除 ${d.deleted} 份字幕`);
      await loadManage();
      refreshLibrary();
    } catch (err) { toast(err.message); }
  },
  manageDelOrphans() {
    const paths = [...L.orphanSel].map((i) => L.manage.orphans[i] && L.manage.orphans[i].path).filter(Boolean);
    deleteOrphans(paths, false);
  },
  manageDelAllOrphans() { deleteOrphans([], true); },
  async manageDelPack(key, el) {
    if (!confirm(`确定删除缓存的字幕包「${el.dataset.title}」吗？删除后再次使用该字幕包会重新下载。`)) return;
    try {
      const d = await libApi("/manage/packs/delete", { keys: [key], all: false });
      toast(`已删除 ${d.deleted} 个缓存包`);
      await loadManage();
    } catch (err) { toast(err.message); }
  },
  manageImportPack(key, el) { openCachedPack(key, el.dataset.title); },
  cachePicker() {
    if (!M) return;
    if (M.picking) { M.picking = false; drawModal(); return; }
    M.search();
  },
  cachePickWork(id) { if (M && M.setTarget) M.setTarget(Number(id)); },
  async manageDelAllPacks() {
    if (!confirm("确定清空全部已下载的在线字幕包缓存吗？")) return;
    try {
      const d = await libApi("/manage/packs/delete", { keys: [], all: true });
      toast(`已清空 ${d.deleted} 个缓存包`);
      await loadManage();
    } catch (err) { toast(err.message); }
  },
  ep(id) { openDrawer(Number(id)); },
  closeDrawer() { closeDrawer(); },
  epScope(act) {
    const id = L.drawer && L.drawer.id;
    closeDrawer();
    if (!id) return;
    L.selected = new Set([id]);
    renderLibrary();
    ACT[act]();
  },
  async besideOn(id) {
    try { const s = await libApi(`/subs/${id}/beside`, {}); toast(`已放到视频旁：${s.besidePath.split("/").pop()}`); refreshLibrary(); } catch (err) { toast(err.message); }
  },
  async besideOff(id) {
    try { await libApi(`/subs/${id}/beside`, {}, "DELETE"); toast("已从视频旁移除，字幕库里的仍保留"); refreshLibrary(); } catch (err) { toast(err.message); }
  },
  async delSub(id) {
    if (!confirm("删除这份字幕？字幕库和视频旁的文件都会删除。")) return;
    try { await libApi(`/subs/${id}`, {}, "DELETE"); toast("已删除"); refreshLibrary(); } catch (err) { toast(err.message); }
  },
  previewSub(id) { previewSub(Number(id)); },
  extractOne(id) {
    const e = L.drawer;
    const x = e && e.subs.find((s) => s.id === Number(id));
    if (!x) return;
    runTask(libApi("/extract", { episodeIds: [e.id], langs: [x.lang], beside: (L.settings || {}).besideDefault !== false }), "开始提取");
  },
  async cancelJob(id) {
    try { await api(`/api/jobs/${id}/cancel`, { method: "POST" }); } catch (err) { toast(err.message); }
  },
  close() { closeModal(); },
  mrun() { if (M && M.run) M.run(); },
  msearch() { if (M && M.search) M.search(); },
  pickResult(i) { M.pick(Number(i)); },
  pickFile(p) { M.pick(p); },
  pickAllFiles() { M.pickAll(); },
  browseDir(p) { M.browse(p); },
  browseUp() { M.browse(M.parent); },
  browseGo() { M.browse(M.path); },
  glossAdd() { M.gloss.push({ src: "", dst: "" }); M.glossDirty = true; drawModal(); },
  glossDel(i) { M.gloss.splice(Number(i), 1); M.glossDirty = true; drawModal(); },
};

document.addEventListener("click", (ev) => {
  if (ev.target === $("libModal")) { closeModal(); return; }
  const el = ev.target.closest("[data-act]");
  if (!el) {
    if (L.menu && !ev.target.closest(".lb-menu-wrap")) { L.menu = ""; renderLibrary(); }
    return;
  }
  if (el.disabled) return;
  const fn = ACT[el.dataset.act];
  if (fn) fn(el.dataset.arg, el, ev);
});

document.addEventListener("change", (ev) => {
  const el = ev.target, kind = el.dataset.chg;
  if (!kind) return;
  const val = el.type === "checkbox" ? el.checked : el.value;
  switch (kind) {
    case "sel": {
      const id = Number(el.dataset.arg);
      if (el.checked) L.selected.add(id); else L.selected.delete(id);
      renderLibrary();
      break;
    }
    case "selAll":
      L.selected = el.checked ? new Set(L.episodes.map((e) => e.id)) : new Set();
      renderLibrary();
      break;
    case "type": L.type = val; loadWorks(true).catch((e) => toast(e.message)); break;
    case "sort": L.sort = val; loadWorks(true).catch((e) => toast(e.message)); break;
    case "mset": M[el.dataset.k] = val; drawModal(); break;
    case "mplan": M[el.dataset.k] = val; M.refresh(); break;
    case "fdir": if (M && M.pickDir) M.pickDir(val); break;
    case "cacheSeason": if (M && M.setTarget) M.setTarget(M.workId, Number(val)); break;
    case "slot": {
      const [which, field] = el.dataset.k.split(".");
      M[which][field] = val;
      if (field === "lang") M[which].rule = "auto";
      M.refresh();
      break;
    }
    case "missSel": {
      const id = Number(el.dataset.arg);
      if (el.checked) L.missSel.add(id); else L.missSel.delete(id);
      renderLibrary();
      break;
    }
    case "missAll":
      L.missSel = el.checked ? new Set((L.missing || []).map((e) => e.id)) : new Set();
      renderLibrary();
      break;
    case "orphanSel": {
      const i = Number(el.dataset.arg);
      if (el.checked) L.orphanSel.add(i); else L.orphanSel.delete(i);
      renderManage();
      break;
    }
    case "orphanAll":
      L.orphanSel = el.checked && L.manage ? new Set(L.manage.orphans.map((_, i) => i)) : new Set();
      renderManage();
      break;
    case "lang": M.langs[el.dataset.arg] = el.checked; drawModal(); break;
    case "mver": {
      if (!M || !M.vers) break;
      if (el.checked) M.vers.add(el.dataset.arg); else M.vers.delete(el.dataset.arg);
      drawModal();
      break;
    }
    case "listF": {
      const key = el.dataset.k;
      const st = listState(key);
      st.f = val;
      st.page = 1;
      rerenderList(key);
      break;
    }
  }
});

// 列表内筛选会重绘输入框，输入法组字过程中不能重绘，否则拼音会被直接提交
function onListQuery(el) {
  const key = el.dataset.k;
  const st = listState(key);
  st.q = el.value;
  st.page = 1;
  rerenderList(key);
  const input = $(`lq-${key}`);
  if (input) { input.focus(); input.setSelectionRange(input.value.length, input.value.length); }
}

document.addEventListener("input", (ev) => {
  const el = ev.target, kind = el.dataset.inp;
  if (!kind) return;
  if (kind === "listQ") {
    if (!ev.isComposing) onListQuery(el);
    return;
  }
  if (kind === "q") {
    L.q = el.value;
    if (!el.value && !ev.isComposing) loadWorks(true).catch((e) => toast(e.message));
  }
  if (kind === "mset" && M) M[el.dataset.k] = el.value;
  if (kind === "gloss" && M) { M.gloss[Number(el.dataset.i)][el.dataset.j] = el.value; M.glossDirty = true; }
});

document.addEventListener("compositionend", (ev) => {
  const el = ev.target;
  if (el.dataset && el.dataset.inp === "listQ") onListQuery(el);
});

document.addEventListener("keydown", (ev) => {
  if (ev.key === "Escape") { if (M) closeModal(); else if (L.drawer) closeDrawer(); }
  if (ev.key === "Enter" && !ev.isComposing && ev.keyCode !== 229 && ev.target.id === "lbQuery") ACT.search();
  if (ev.key === "Enter" && !ev.isComposing && M && ev.target.dataset.inp === "mset") {
    if (ev.target.dataset.k === "q") ACT.msearch();
    if (ev.target.dataset.k === "path") ACT.browseGo();
  }
});

$("libMask").onclick = closeDrawer;
document.addEventListener("jobupdate", (ev) => onJob(ev.detail));
document.addEventListener("pagechange", (ev) => {
  if (ev.detail === "library") renderLibrary();
  if (ev.detail === "manage") loadManage();
  if (ev.detail === "tasks") renderTasks();
});

(async function initLibrary() {
  showPage(location.hash.slice(1) || "library");
  try {
    await Promise.all([loadSettings(), loadLibStatus()]);
    await loadWorks(true);
  } catch (err) {
    toast(err.message);
  }
})();
