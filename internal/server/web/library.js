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
function besideConflictText(fx) {
  const st = L.settings || {};
  if (fx) {
    return (st.fxConflict || "rename") === "overwrite"
      ? "同名特效文件会覆盖旧文件，开始前会再确认。"
      : "同名特效文件会保留旧文件，新文件另存编号。";
  }
  const mode = st.conflict || "skip";
  if (mode === "overwrite") return "视频旁已有同名文件时会覆盖原文件，开始前会再确认。";
  if (mode === "rename") return "视频旁已有同名文件时会另存一份。";
  return "视频旁已有同名文件时会跳过，原文件保持不变。";
}
function besideOption() {
  return `<label class="check"><input type="checkbox" data-chg="mset" data-k="beside" ${M.beside ? "checked" : ""} /> 同时放到视频旁（按视频名命名）</label><span class="muted">${h(besideConflictText(false))} 字幕库里的同名文件会更新为这次结果。</span>`;
}
function confirmBesideWrite(beside, fx) {
  const st = L.settings || {};
  const overwrite = fx ? (st.fxConflict || "rename") === "overwrite" : (st.conflict || "skip") === "overwrite";
  if (!beside || !overwrite) return true;
  const msg = fx
    ? "当前设置会覆盖已有的同名特效字幕。确定继续？"
    : "当前设置会覆盖视频旁已有的同名文件。确定继续？";
  return confirm(msg);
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
      <button data-act="delEpisodeSubs"><span style="color:var(--danger)">删除字幕</span><small>删除${h(scopeText(ids))}的字幕文件，可选字幕库、视频旁或全部</small></button>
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
      <button data-act="fx">特效字幕</button>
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
      acts = x.bitmap ? `<span class="muted">图形字幕，无法提取为文本</span>`
        : `<button class="sm" data-act="extractOne" data-arg="${x.id}" ${e.missing ? "disabled" : ""}>提取到字幕库</button>
           <button class="sm" data-act="fxOne" data-arg="${x.id}" ${e.missing ? "disabled" : ""}>生成特效字幕</button>`;
    } else {
      acts = `${x.beside ? `<button class="sm" data-act="besideOff" data-arg="${x.id}">从视频旁移除</button>` : `<button class="sm primary" data-act="besideOn" data-arg="${x.id}" ${e.missing || !x.inLibrary ? "disabled" : ""}>放到视频旁</button>`}
        ${x.origin !== "fx" ? `<button class="sm" data-act="fxOne" data-arg="${x.id}">生成特效字幕</button>` : ""}
        <button class="sm" data-act="previewSub" data-arg="${x.id}">查看内容</button>
        ${x.bitmap ? "" : `<button class="sm" data-act="renderSub" data-arg="${x.id}">预览效果</button>`}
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
        <button class="sm" data-act="epScope" data-arg="fx">特效字幕</button>
      </div>
    </div>`;
}

// ---------- modal ----------

function openModal(m) {
  M = m;
  $("libModal").classList.remove("hidden");
  drawModal();
}
let fxPreviewTimer = null;
function stopFxPreviewLoop() {
  if (fxPreviewTimer) { clearTimeout(fxPreviewTimer); fxPreviewTimer = null; }
}
function closeModal() {
  stopFxPreviewLoop();
  stopRenderPreview();
  M = null;
  $("libModal").classList.add("hidden");
  $("libModal").innerHTML = "";
}
function drawModal() {
  if (!M) return;
  if (M.kind === "render") stopRenderPreview();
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
  if (M && M.afterDraw) M.afterDraw();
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
    renderTasks();
    ensureJobPoll();
  } catch (err) {
    toast(err.message);
  }
}

// askDeleteScope asks whether to delete library files, beside-video files or both, then runs fn(scope) -> deleted count.
function askDeleteScope(title, note, fn) {
  openModal({
    running: false,
    view() {
      return {
        title,
        body: `<div class="lb-note">${h(note)}选择要删除的位置：</div>
          <div class="lb-toolbar" style="flex-direction:column;align-items:stretch;gap:8px;margin-top:10px">
            <button class="danger" data-act="delScopeRun" data-arg="all" ${M.running ? "disabled" : ""}>全部删除（字幕库和视频旁）</button>
            <button data-act="delScopeRun" data-arg="lib" ${M.running ? "disabled" : ""}>只删字幕库里的（保留视频旁）</button>
            <button data-act="delScopeRun" data-arg="beside" ${M.running ? "disabled" : ""}>只删视频旁的（保留字幕库）</button>
          </div>`,
        foot: `<span></span><button data-act="close" ${M.running ? "disabled" : ""}>取消</button>`,
      };
    },
    async runScope(scope) {
      M.running = true;
      drawModal();
      const me = M;
      try {
        const n = await fn(scope);
        if (M === me) closeModal();
        toast(`已删除 ${n} 份字幕`);
      } catch (err) {
        if (M === me) { M.running = false; drawModal(); }
        toast(err.message);
      }
    },
  });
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
      if (!confirmBesideWrite(M.beside, false)) return;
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
  if (!confirmBesideWrite(M.beside, false)) return;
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
          <option value="auto" ${slot.rule === "auto" ? "selected" : ""}>自动挑选（外挂优先）</option>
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
          <div class="muted">颜色、字号、排列顺序在「设置 → 字幕显示与输出」里调整 <button class="link" data-act="nav" data-arg="settings/style">去设置</button></div>`,
        foot: `${besideOption()}<span class="lb-spacer"></span><span class="muted">${plan && plan.counts.fill ? `其中 ${plan.counts.fill} 集需要 AI 补齐` : ""}</span><button class="primary" data-act="mrun" ${n && !M.loading ? "" : "disabled"}>开始合并（${n} 集）</button>`,
      };
    },
    run() {
      if (!confirmBesideWrite(M.beside, false)) return;
      runTask(libApi("/merge/run", M.req()), `开始合并 ${M.n} 集`);
    },
  }));
  M.refresh();
}

// --- AI translate ---
function openAI() {
  const st = L.settings || {};
  openModal(baseModal({
    from: "en", mode: "bi", skip: true, rule: "auto", plan: null, loading: true, gloss: [], glossDirty: false,
    req() {
      return { episodeIds: M.scope, from: M.from, rule: M.rule || "auto", mode: M.mode, skipDone: M.skip, format: M.fmt, beside: M.beside };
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
        body: `<div class="lb-note">接口：${h(ai.baseUrl || "未配置")} · 模型 ${h(ai.model || "未配置")} · 每批 ${ai.batchSize || 40} 条、并发 ${ai.concurrency || 2}，带上下文翻译，按编号回填时间轴，中断后重跑会接着翻 <button class="link" data-act="nav" data-arg="settings/ai">修改</button></div>
          ${plan && plan.ready ? `<div class="lb-note warn">${h(plan.ready)}</div>` : ""}
          ${M.err ? `<div class="lb-note warn">${h(M.err)}</div>` : ""}
          <div class="lb-opts">
            <span class="lb-field">方向 <select data-chg="mplan" data-k="from"><option value="en" ${M.from === "en" ? "selected" : ""}>英文 → 中文</option><option value="zh" ${M.from === "zh" ? "selected" : ""}>简体中文 → 英文</option><option value="zh-tw" ${M.from === "zh-tw" ? "selected" : ""}>繁体中文 → 英文</option></select></span>
            <span class="lb-field">输出 <select data-chg="mset" data-k="mode"><option value="bi" ${M.mode === "bi" ? "selected" : ""}>双语（原文 + 译文）</option><option value="only" ${M.mode === "only" ? "selected" : ""}>只要译文</option></select></span>
            <label class="check"><input type="checkbox" data-chg="mplan" data-k="skip" ${M.skip ? "checked" : ""} /> 跳过已有双语的集</label>
            ${formatSelect()}
            <span class="lb-field">翻译来源 <select data-chg="mplan" data-k="rule">
              <option value="auto" ${!M.rule || M.rule === "auto" ? "selected" : ""}>自动挑选（外挂优先）</option>
              ${(plan ? plan.options : []).map((o) => `<option value="${h(o.value)}" ${M.rule === o.value ? "selected" : ""}>${h(o.label)} · ${o.count}/${M.scope.length} 集</option>`).join("")}
            </select></span>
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
      if (!confirmBesideWrite(M.beside, false)) return;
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

// --- 特效字幕 (FX) ---
const FX_ENTER_OPTS = [
  ["none", "无动画"],
  ["fade", "淡入"],
  ["rise", "上浮进入"],
  ["drop", "从上落下"],
  ["slide-left", "从右滑入"],
  ["slide-right", "从左滑入"],
  ["pop", "弹出放大"],
  ["bounce", "弹跳（综艺）"],
  ["zoom-out", "由大缩小落定（综艺）"],
  ["spin-in", "旋转进入（综艺）"],
  ["blur", "模糊渐显"],
  ["typewriter", "打字机逐字显现"],
];
const FX_EXIT_OPTS = [
  ["none", "无"],
  ["fade", "淡出"],
  ["shrink", "缩小消失"],
];
const FX_ACCENT_OPTS = [
  ["none", "无"],
  ["shake", "抖动"],
  ["pulse", "放大回弹"],
  ["flash", "闪白"],
  ["jelly", "果冻回弹"],
];
const FX_PERCHAR_OPTS = [
  ["none", "关闭"],
  ["karaoke", "卡拉 OK 填色（\\kf）"],
  ["highlight", "逐字跳变高亮（\\k）"],
  ["rainbow", "彩虹字（综艺）"],
];
const FX_AI_MODES = [
  ["director", "AI 导演（推荐）", "AI 逐句挑选入场 / 出场 / 强调动作 / 颜色 / 描边 / 倾斜 / 彩虹字等参数，程序按白名单校验后渲染"],
  ["assist", "辅助标注", "AI 只判断类型、语气和关键词，动效沿用当前预设"],
  ["raw", "实验：AI 直写 ASS", "AI 直接写 ASS 特效标签，程序严格校验（禁止绘图、裁剪等），不合格的句子自动回退到预设；效果最自由，但不同播放器表现可能不一致"],
];
const FX_AI_STYLES = [
  ["auto", "自动（按剧情判断）"],
  ["variety", "综艺花字（活泼大胆）"],
  ["cinematic", "电影感（克制）"],
];
const FX_POS_OPTS = [
  ["bottom", "底部"],
  ["top", "顶部"],
  ["center", "屏幕居中"],
];
const FX_SOURCE_LABEL = { builtin: "内置", user: "自定义", file: "来自文件" };

function cloneObj(x) { return JSON.parse(JSON.stringify(x)); }

function isCommonFxFont(font) {
  const f = String(font || "").trim().toLowerCase();
  return (L.fxFonts || []).some((x) => x.value.toLowerCase() === f);
}

async function loadFxPresets() {
  const d = await libApi("/fx/presets");
  L.fxPresets = d.presets || [];
  L.fxFonts = d.fonts || [];
  renderSettingsFxPresets();
  return d;
}

function fxAIModel() {
  const ai = (L.settings && L.settings.ai) || {};
  return ai.fxModel || ai.model || "";
}

function fxSummaryText(cfg) {
  const b = (cfg && cfg.base) || {};
  const en = (FX_ENTER_OPTS.find((x) => x[0] === (cfg.enter && cfg.enter.type)) || ["", "无"])[1];
  const parts = [`${b.font || "默认字体"} · ${b.fontSize || 26}px`, `入场：${en}`];
  if (cfg.perChar && cfg.perChar.type !== "none") parts.push("逐字特效");
  if (cfg.useAI) {
    const mode = cfg.aiMode || "director";
    parts.push(mode === "assist" ? "AI 标注" : mode === "raw" ? "AI 直写 ASS（实验）" : `AI 导演 · ${((FX_AI_STYLES.find((x) => x[0] === (cfg.aiStyle || "auto")) || ["", "自动"])[1]).replace(/（.*）/, "")}`);
  }
  return parts.join(" · ");
}

function renderSettingsFxPresets() {
  const box = $("fxPresetsList");
  if (!box) return;
  const list = L.fxPresets || [];
  if (!list.length) {
    box.innerHTML = `<div class="muted">还没有加载到预设。</div>`;
    return;
  }
  box.innerHTML = list.map((p) => {
    const srcChip = p.source === "builtin" ? `<span class="chip mute">内置</span>`
      : p.source === "file" ? `<span class="chip accent">来自文件</span>` : `<span class="chip ok">自定义</span>`;
    const fontWarn = p.customFont ? `<div class="lb-fx-font-tip">字体「${h(p.config.base.font)}」需播放设备安装支持</div>` : "";
    const sum = fxSummaryText(p.config);
    return `<div class="lb-fx-mgmt-card">
      <div class="lb-fx-preset-top"><strong>${h(p.name)}</strong>${srcChip}</div>
      ${p.description && p.description !== sum ? `<div class="lb-fx-preset-desc">${h(p.description)}</div>` : ""}
      <div class="muted" style="font-size:12px">${h(sum)}</div>
      ${fontWarn}
      <div class="lb-fx-mgmt-foot">
        <button type="button" class="sm" data-act="fxExportOne" data-arg="${h(p.id)}">导出 JSON</button>
        ${p.source !== "builtin" ? `<button type="button" class="sm danger" data-act="fxDelPreset" data-arg="${h(p.id)}" data-title="${h(p.name)}">删除</button>` : `<span class="muted" style="font-size:12px">只读模板</span>`}
      </div>
    </div>`;
  }).join("");
}

function fxLangOptions(cur) {
  const top = [
    ["any", "自动（双语优先）"],
    ["bi", "双语字幕"],
    ["zh", "简体中文"],
    ["zh-tw", "繁体中文"],
    ["en", "英文"],
  ];
  return top.map(([v, t]) => `<option value="${v}" ${cur === v ? "selected" : ""}>${t}</option>`).join("")
    + `<optgroup label="其他常用语言">${OTHER_LANGS.map(([v, t]) => `<option value="${v}" ${cur === v ? "selected" : ""}>${t}</option>`).join("")}</optgroup>`;
}

function setFxPath(cfg, path, val) {
  const parts = path.split(".");
  let cur = cfg;
  for (let i = 0; i < parts.length - 1; i++) {
    if (!cur[parts[i]]) cur[parts[i]] = {};
    cur = cur[parts[i]];
  }
  cur[parts[parts.length - 1]] = val;
}

const FX_RAINBOW = ["#FF5A5A", "#FFB347", "#FFE066", "#5CE07A", "#4FC3FF", "#B57BFF"];
const FX_ANIM_CLASSES = ["fade", "rise", "drop", "slide-left", "slide-right", "pop", "bounce", "zoom-out", "spin-in", "blur"];

function renderFxCueLineHtml(text, cue, cfg, isPrimary) {
  if (!text) return "";
  const pcMode = isPrimary ? cue.perChar : (cue.perCharSec || (cfg.perChar.target === "both" ? cfg.perChar.type : "none"));
  const dur = Math.max(800, (cue.endMs || 2400) - (cue.startMs || 0));
  if (pcMode === "karaoke" || pcMode === "highlight") {
    const chars = [...text];
    const step = Math.max(40, Math.floor((dur * 0.75) / Math.max(1, chars.length)));
    return chars.map((ch, idx) => `<span class="lb-fx-kara" data-kara-delay="${idx * step}">${h(ch === " " ? "\u00a0" : ch)}</span>`).join("");
  }
  if (pcMode === "rainbow") {
    let k = 0;
    return [...text].map((ch) => ch.trim() ? `<span style="color:${FX_RAINBOW[k++ % FX_RAINBOW.length]}">${h(ch)}</span>` : "\u00a0").join("");
  }
  if (isPrimary && cue.enter === "typewriter") {
    const chars = [...text];
    const step = Math.max(35, Math.min(90, Math.floor((dur * 0.6) / Math.max(1, chars.length))));
    return chars.map((ch, idx) => `<span class="lb-fx-char" style="animation-delay:${idx * step}ms">${h(ch === " " ? "\u00a0" : ch)}</span>`).join("");
  }
  // AI-picked keyword colour/scale apply to the primary line even when keyword emphasis is off.
  const aiKw = isPrimary && !!(cue.kwColor || cue.kwScale);
  const emp = cfg.emphasis || {};
  const kws = emp.enabled || aiKw ? ((isPrimary ? cue.keywords : cue.keywordsSec) || []) : [];
  if (!kws.length) return h(text);
  let html = h(text);
  const boost = cue.emphasis >= 2 ? 10 : 0;
  const kwScale = isPrimary && cue.kwScale ? cue.kwScale : (emp.keywordScale || 118) + boost;
  const scale = Math.max(1, Math.min(1.6, kwScale / 100));
  const kwColor = (isPrimary && cue.kwColor) || emp.keywordColor || "#FFE08A";
  const kwStyle = `color:${h(kwColor)};font-weight:${emp.keywordBold || boost || aiKw ? "700" : "inherit"};--fx-kw-scale:${scale}`;
  kws.forEach((kw) => {
    const ek = h(kw);
    if (!ek) return;
    const pos = html.indexOf(ek);
    if (pos >= 0) {
      html = html.slice(0, pos) + `<span class="lb-fx-kw" style="${kwStyle}">${ek}</span>` + html.slice(pos + ek.length);
    }
  });
  return html;
}

const FX_TONE_SCALE = { shout: 1.14, excited: 1.08, whisper: 0.88, sad: 0.96 };

function paintFxStage() {
  if (!M || M.kind !== "fx") return;
  const stage = $("fxStage");
  if (!stage) return;
  stopFxPreviewLoop();
  const list = (M.plan && M.plan.preview && M.plan.preview.length) ? M.plan.preview : [
    { startMs: 0, endMs: 2600, primary: "是的主厨，我们厨房得再快一点！", secondary: "Yes chef, we need to move faster!", lineType: "dialogue", tone: "shout", keywords: ["快一点"], enter: M.cfg.enter.type, enterMs: M.cfg.enter.ms, exit: M.cfg.exit.type, exitMs: M.cfg.exit.ms, perChar: "none" },
  ];
  const idx = ((M.cueIdx || 0) % list.length + list.length) % list.length;
  M.cueIdx = idx;
  const cue = { ...list[idx] };
  const emp = M.cfg.emphasis || {};
  const toneOn = emp.enabled && emp.toneStyle;
  const lineType = M.cfg.specialRules ? (cue.lineType || "dialogue") : "dialogue";
  // Directed / raw cues and AI calm cues come fully resolved from the server; otherwise follow the live (unsaved) parameters.
  const directed = !!(cue.directed || cue.raw);
  if (!directed && !cue.calm) {
    cue.enter = M.cfg.enter.type;
    cue.enterMs = M.cfg.enter.ms;
    cue.exit = M.cfg.exit.type;
    cue.exitMs = M.cfg.exit.ms;
    cue.perChar = M.cfg.perChar.type !== "none" && (M.cfg.perChar.target === "primary" || M.cfg.perChar.target === "both" || (M.cfg.perChar.target === "song" && lineType === "song"))
      ? M.cfg.perChar.type : "none";
    cue.perCharSec = M.cfg.perChar.type !== "none" && M.cfg.perChar.target === "both" ? M.cfg.perChar.type : "none";
    cue.scale = toneOn ? Math.round((FX_TONE_SCALE[cue.tone] || 1) * 100) : 100;
    cue.bold = toneOn && cue.tone === "shout";
    cue.color = ""; cue.outlineColor = ""; cue.outline = 0; cue.rotate = 0; cue.position = "";
    // Tone steers the entrance animation (mirrors the backend's toneAnimation).
    if (toneOn && cue.tone && cue.tone !== "normal" && ["dialogue", "narration", "thought"].includes(lineType) && ["fade", "rise", "pop", "blur"].includes(cue.enter)) {
      const em = cue.enterMs || 0;
      if (cue.tone === "shout") { cue.enter = "pop"; cue.enterMs = Math.min(260, Math.max(160, em)); }
      else if (cue.tone === "excited") { cue.enter = "pop"; cue.enterMs = Math.min(220, Math.max(140, em)); }
      else if (cue.tone === "whisper") { cue.enter = "blur"; cue.enterMs = Math.max(320, Math.round(em * 1.5)); }
      else if (cue.tone === "sad") { cue.enter = "fade"; cue.enterMs = Math.max(380, Math.round(em * 1.5)); }
    }
    const loud = cue.tone === "shout" || cue.tone === "excited" || cue.emphasis >= 2;
    cue.accent = M.cfg.accent && M.cfg.accent !== "none" && loud && (lineType === "dialogue" || lineType === "narration") ? M.cfg.accent : "";
  }
  if (emp.enabled && emp.keywords && emp.keywords.length) {
    const merged = [...(cue.keywords || [])];
    emp.keywords.forEach((kw) => { if (kw && cue.primary.includes(kw) && !merged.includes(kw) && merged.length < 2) merged.push(kw); });
    cue.keywords = merged;
    const mergedSec = [...(cue.keywordsSec || [])];
    emp.keywords.forEach((kw) => { if (kw && (cue.secondary || "").includes(kw) && !mergedSec.includes(kw) && mergedSec.length < 2) mergedSec.push(kw); });
    cue.keywordsSec = mergedSec;
  }

  const b = M.cfg.base;
  const pos = lineType === "title" ? "center" : (cue.position || b.position || "bottom");
  stage.className = `lb-fx-stage pos-${pos}`;
  const basePx = Math.max(13, Math.min(34, Math.round((b.fontSize || 26) * 0.72)));
  const secPx = Math.max(11, basePx - 3);
  const priScale = Math.max(0.6, Math.min(1.8, (cue.scale || 100) / 100));
  let priAlpha = 1;
  if (!directed && toneOn) {
    if (cue.tone === "whisper") priAlpha = 0.74;
    if (cue.tone === "sad") priAlpha = 0.8;
  }
  const outColor = cue.outlineColor || b.outlineColor || "#000";
  const outW = cue.outline > 0 ? cue.outline : b.outline;
  let outlineCss = outW > 0
    ? `0 0 ${Math.max(1, Math.round(outW))}px ${outColor}, 0 0 ${Math.max(1, Math.round(outW))}px ${outColor}, 0 1px ${Math.max(2, Math.round(outW * 1.4))}px ${outColor}`
    : (b.shadow > 0 ? `0 1px 3px rgba(0,0,0,0.85)` : "none");
  if (cue.glow) {
    const gc = cue.outlineColor || "#4FC3FF";
    outlineCss = `0 0 4px ${gc}, 0 0 10px ${gc}, 0 0 18px ${gc}`;
  }
  const boxBg = b.backBox ? `rgba(0,0,0,${Math.max(0.15, Math.min(0.92, (b.backOpacity || 55) / 100))})` : "transparent";
  const animCls = FX_ANIM_CLASSES.includes(cue.enter) ? `anim-${cue.enter}` : "";
  const italic = (lineType === "song" || lineType === "narration" || lineType === "thought") ? "italic" : "normal";
  if (lineType === "thought") priAlpha = Math.min(priAlpha, 0.7);
  const priColor = cue.color || b.primaryColor;

  const priDiv = cue.primary ? `<div style="font-family:${h(b.font)},sans-serif;font-size:${Math.round(basePx * priScale)}px;color:${h(priColor)};font-weight:${b.primaryBold || cue.bold ? "700" : "500"};font-style:${italic};opacity:${priAlpha};text-shadow:${outlineCss}">${renderFxCueLineHtml(cue.primary, cue, M.cfg, true)}</div>` : "";
  const secDiv = cue.secondary ? `<div style="font-family:${h(b.font)},sans-serif;font-size:${Math.round(secPx * Math.min(priScale, 1.3))}px;color:${h(b.secondaryColor)};font-weight:${b.secondaryBold ? "700" : "400"};text-shadow:${outlineCss};margin-top:2px">${renderFxCueLineHtml(cue.secondary, cue, M.cfg, false)}</div>` : "";
  const inner = b.order === "secondary-first" ? secDiv + priDiv : priDiv + secDiv;
  const accCls = cue.accent ? `acc-${cue.accent}` : "";
  const accDelay = (cue.enterMs || 0) + 80;

  stage.innerHTML = `<div class="lb-fx-rot" style="transform:rotate(${cue.rotate || 0}deg)">
      <div class="lb-fx-box ${animCls}" style="background:${boxBg};--fx-enter:${Math.max(80, cue.enterMs || 180)}ms">
        <div class="lb-fx-acc ${accCls}" style="animation-delay:${accDelay}ms">${inner}</div>
      </div>
    </div>${cue.raw ? `<span class="lb-fx-stage-tag">实验 ASS · 近似预览，以 ASS 片段为准</span>` : cue.directed ? `<span class="lb-fx-stage-tag">AI 导演</span>` : ""}`;

  const hl = (M.cfg.perChar && M.cfg.perChar.highlightColor) || "#66E3FF";
  stage.querySelectorAll(".lb-fx-kara").forEach((sp) => {
    const d = Number(sp.dataset.karaDelay) || 0;
    setTimeout(() => { if (stage.contains(sp)) sp.style.color = hl; }, d);
  });

  const counter = $("fxCueCounter");
  if (counter) {
    const enterLabel = (FX_ENTER_OPTS.find((x) => x[0] === cue.enter) || ["", ""])[1];
    const bits = [];
    if (lineType !== "dialogue") bits.push(lineType);
    if (cue.tone && cue.tone !== "normal") bits.push(cue.tone);
    if (directed && enterLabel) bits.push(enterLabel);
    if (cue.calm) bits.push("轻量淡入");
    if (cue.glow) bits.push("发光");
    if (cue.accent) bits.push((FX_ACCENT_OPTS.find((x) => x[0] === cue.accent) || ["", cue.accent])[1]);
    counter.textContent = `预览第 ${idx + 1} / ${list.length} 句${bits.length ? " · " + bits.join(" · ") : ""}`;
  }

  const stay = Math.max(2200, Math.min(4200, (cue.endMs || 2600) - (cue.startMs || 0)));
  fxPreviewTimer = setTimeout(() => {
    if (!M || M.kind !== "fx") return;
    M.cueIdx = (idx + 1) % list.length;
    paintFxStage();
  }, stay);
}

async function openFx(opts = {}) {
  try {
    if (!L.fxPresets || !L.fxPresets.length) await loadFxPresets();
  } catch (err) {
    toast(err.message);
    return;
  }
  const presets = L.fxPresets || [];
  const def = presets[0] || { id: "clean-fade", name: "简洁淡入", source: "builtin", config: { base: { font: "Source Han Sans SC", fontSize: 26, primaryColor: "#FFFFFF", secondaryColor: "#FFE08A", outlineColor: "#000000", outline: 2, shadow: 1, backBox: false, backOpacity: 55, position: "bottom", marginV: 48, order: "primary-first" }, enter: { type: "fade", ms: 150 }, exit: { type: "fade", ms: 150 }, perChar: { type: "none", target: "primary", highlightColor: "#FFE08A" }, emphasis: { enabled: false, keywordColor: "#FFE08A", keywordScale: 118, keywordBold: true, toneStyle: false, keywords: [] }, specialRules: true, useAI: false } };

  const scope = opts.episodeIds || scopeIds();
  openModal(baseModal({
    kind: "fx",
    scope,
    subId: opts.subId || 0,
    subLabel: opts.subLabel || "",
    lang: "any",
    rule: "auto",
    presetId: def.id,
    presetSource: def.source,
    saveName: "",
    customFontMode: !isCommonFxFont(def.config.base.font),
    cfg: cloneObj(def.config),
    plan: null,
    loading: true,
    cueIdx: 0,
    showAss: false,
    assSnippet: "",
    req() {
      const p = (L.fxPresets || []).find((x) => x.id === M.presetId);
      return {
        episodeIds: M.scope,
        subId: M.subId || 0,
        lang: M.lang,
        rule: M.rule,
        presetId: M.presetId,
        presetName: p ? p.name : "自定义特效",
        config: M.cfg,
        beside: M.beside,
      };
    },
    async refresh() {
      M.loading = true; M.err = "";
      drawModal();
      const me = M;
      try {
        const plan = await libApi("/fx/plan", M.req());
        if (M !== me) return;
        M.plan = plan;
        if (M.showAss) {
          const pv = await libApi("/fx/preview", M.req());
          if (M === me) M.assSnippet = pv.ass || "";
        }
      } catch (err) {
        if (M !== me) return;
        M.plan = null; M.err = err.message;
      }
      M.loading = false;
      drawModal();
    },
    pickPreset(id) {
      const p = (L.fxPresets || []).find((x) => x.id === id);
      if (!p) return;
      const prevAI = `${M.cfg.useAI}|${M.cfg.aiMode}|${M.cfg.aiStyle}`;
      M.presetId = p.id;
      M.presetSource = p.source;
      M.saveName = p.source === "user" ? p.name : "";
      M.cfg = cloneObj(p.config);
      M.customFontMode = !isCommonFxFont(M.cfg.base.font);
      if (prevAI !== `${M.cfg.useAI}|${M.cfg.aiMode}|${M.cfg.aiStyle}` || M.showAss) M.refresh();
      else drawModal();
    },
    afterDraw() {
      paintFxStage();
    },
    view() {
      const plan = M.plan;
      const b = M.cfg.base;
      const emp = M.cfg.emphasis || {};
      const pc = M.cfg.perChar || {};
      const fonts = L.fxFonts || [];
      const fontInList = isCommonFxFont(b.font);
      const useCustomInput = M.customFontMode || !fontInList;
      const aiMode = M.cfg.aiMode || "director";
      const aiDirected = M.cfg.useAI && aiMode !== "assist";
      const n = plan ? (plan.counts.fx || 0) : 0;
      M.n = n;

      const srcSection = M.subId
        ? `<div class="lb-opts"><span>已指定源字幕：<span class="lb-subchip">${h(M.subLabel || `#${M.subId}`)}</span></span><button class="sm" data-act="fxClearSub">改为按规则挑选</button></div>`
        : `<div class="lb-rule-grid">
            <div class="lb-slot">
              <div class="lb-slot-head"><strong>源字幕语言</strong></div>
              <select data-chg="fxsrc" data-k="lang">${fxLangOptions(M.lang)}</select>
            </div>
            <div class="lb-slot">
              <div class="lb-slot-head"><strong>来源优先级</strong></div>
              <select data-chg="fxsrc" data-k="rule">
                <option value="auto" ${M.rule === "auto" ? "selected" : ""}>自动挑选（已有双语/外挂优先）</option>
                ${(plan ? plan.options : []).map((o) => `<option value="${h(o.value)}" ${M.rule === o.value ? "selected" : ""}>${h(o.label)} · ${o.count}/${M.scope.length} 集</option>`).join("")}
              </select>
            </div>
          </div>`;

      const presetCards = (L.fxPresets || []).map((p) => {
        const badge = `<span class="chip ${p.source === "builtin" ? "mute" : p.source === "file" ? "accent" : "ok"}">${FX_SOURCE_LABEL[p.source] || "自定义"}</span>`;
        return `<button type="button" class="lb-fx-preset ${p.id === M.presetId ? "active" : ""}" data-act="fxPreset" data-arg="${h(p.id)}">
          <div class="lb-fx-preset-top"><strong>${h(p.name)}</strong>${badge}</div>
          <div class="lb-fx-preset-desc">${h(p.description || fxSummaryText(p.config))}</div>
        </button>`;
      }).join("");

      // Settings for the secondary (translation) line only matter for bilingual sources.
      const fxRows = plan ? plan.rows.filter((r) => r.action === "fx" && r.primary) : [];
      const biN = fxRows.filter((r) => r.primary.bilingual).length;
      const monoN = fxRows.length - biN;
      const monoOnly = fxRows.length > 0 && biN === 0;
      const biNote = !fxRows.length ? ""
        : monoOnly ? `<div class="lb-note">所选源字幕都是<strong>单语</strong>：副字幕颜色、双语顺序、逐字「主副两行」对它们不生效（已置灰）；单语字幕只使用主字幕的样式、动画和关键词。想要双语特效，请先合并/翻译出双语字幕，或在上面改选双语源。</div>`
        : monoN > 0 ? `<div class="lb-note">其中 <strong>${monoN}</strong> 集源字幕是单语：这些集只使用主字幕样式，副字幕相关设置只作用于其余 ${biN} 集双语字幕。</div>`
        : "";

      const aiStatus = M.cfg.useAI && plan ? (
        plan.ready ? `<div class="lb-note warn">${h(plan.ready)} <button class="link" data-act="nav" data-arg="settings/ai">去配置 AI</button></div>`
        : plan.allCached ? `<div class="lb-note">已有 AI 标注缓存（共 ${plan.totalBatches} 批），本次生成<strong>不会调用接口</strong>。</div>`
        : `<div class="lb-note">预计调用 AI <strong>${plan.uncachedBatches}</strong> 批（共 ${plan.cues} 条字幕${plan.totalBatches > plan.uncachedBatches ? `，其中 ${plan.totalBatches - plan.uncachedBatches} 批已命中缓存` : ""}）。标注结果会缓存，换预设或调参数不重复调用。</div>`
      ) : "";

      const epRows = plan ? plan.rows.map((r) => `<tr>
          <td>${h(r.code)}</td>
          <td>${r.primary ? `<span class="lb-subchip">${h(r.primary.label)}</span>` : `<span class="lb-miss">缺</span>`}</td>
          <td>${r.action === "fx" ? `<span class="chip ok">生成 .fx.ass</span>` : `<span class="chip danger">${h(r.note)}</span>`}</td>
        </tr>`).join("") : "";

      return {
        wide: true,
        title: `特效字幕 · ${seasonLabel()}`,
        sub: `${h(scopeText(M.scope))}。将普通单语或双语字幕转为带动画的 ASS 特效字幕，作为新字幕入库，原字幕保留不动。`,
        body: `
          <div class="lb-section-title">① 选择源字幕 <span class="muted">${plan ? `${n}/${M.scope.length} 集可转换` : "正在检查…"}</span></div>
          ${srcSection}
          ${M.err ? `<div class="lb-note warn">${h(M.err)}</div>` : ""}

          <div class="lb-section-title">② 选择预设与调整参数</div>
          <div class="lb-fx-grid">
            <div class="lb-fx-presets">${presetCards}</div>
            <div class="lb-fx-params">
              <div class="lb-fx-sec">
                <div class="lb-fx-sec-title"><span>基础样式</span><span class="muted">输出固定为 ASS</span></div>
                <div class="lb-fx-row2">
                  <label class="lb-f">字体
                    <select data-chg="fxfont">
                      ${fonts.map((f) => `<option value="${h(f.value)}" ${!useCustomInput && f.value.toLowerCase() === String(b.font || "").toLowerCase() ? "selected" : ""}>${h(f.label)}</option>`).join("")}
                      <option value="__custom__" ${useCustomInput ? "selected" : ""}>自定义字体…</option>
                    </select>
                  </label>
                  <label class="lb-f">字号
                    <input type="number" min="12" max="96" data-chg="fxcfg" data-t="num" data-k="base.fontSize" value="${b.fontSize || 26}" />
                  </label>
                </div>
                ${useCustomInput ? `<label class="lb-f">自定义字体名
                    <input spellcheck="false" data-chg="fxcfg" data-k="base.font" value="${h(b.font)}" placeholder="例如 霞鹜文楷 / LXGW WenKai" />
                  </label>
                  <div class="lb-fx-font-tip">提示：需要播放设备（电视、盒子、电脑）安装了该字体才能正确显示，否则会回退为播放器的默认字体。</div>` : ""}
                <div class="lb-fx-row3">
                  <label class="lb-f">位置
                    <select data-chg="fxcfg" data-k="base.position">${FX_POS_OPTS.map(([v, t]) => `<option value="${v}" ${b.position === v ? "selected" : ""}>${t}</option>`).join("")}</select>
                  </label>
                  <label class="lb-f">主字幕颜色
                    <input type="color" data-chg="fxcfg" data-k="base.primaryColor" value="${h(b.primaryColor || "#ffffff")}" />
                  </label>
                  <label class="lb-f">副字幕颜色
                    <input type="color" data-chg="fxcfg" data-k="base.secondaryColor" value="${h(b.secondaryColor || "#ffe08a")}" ${monoOnly ? "disabled" : ""} />
                  </label>
                </div>
                <div class="lb-fx-row3">
                  <label class="lb-f">描边粗细
                    <input type="number" min="0" max="8" step="0.5" data-chg="fxcfg" data-t="float" data-k="base.outline" value="${b.outline ?? 2}" />
                  </label>
                  <label class="lb-f">上下边距
                    <input type="number" min="0" max="240" step="4" data-chg="fxcfg" data-t="num" data-k="base.marginV" value="${b.marginV ?? 48}" />
                  </label>
                  <label class="lb-f">双语顺序
                    <select data-chg="fxcfg" data-k="base.order" ${monoOnly ? "disabled" : ""}>
                      <option value="primary-first" ${b.order !== "secondary-first" ? "selected" : ""}>主字幕在上</option>
                      <option value="secondary-first" ${b.order === "secondary-first" ? "selected" : ""}>副字幕在上</option>
                    </select>
                  </label>
                </div>
                ${biNote}
                <div class="lb-opts">
                  <label class="check"><input type="checkbox" data-chg="fxcfg" data-k="base.primaryBold" ${b.primaryBold ? "checked" : ""} /> 主字幕加粗</label>
                  <label class="check"><input type="checkbox" data-chg="fxcfg" data-k="base.backBox" ${b.backBox ? "checked" : ""} /> 半透明底框</label>
                  <label class="check"><input type="checkbox" data-chg="fxcfg" data-k="specialRules" ${M.cfg.specialRules ? "checked" : ""} /> 特殊行样式（歌词/音效/标题）</label>
                </div>
              </div>

              <div class="lb-fx-sec">
                <div class="lb-fx-sec-title"><span>入场与出场动画</span><span class="muted">短句自动缩短动画时长</span></div>
                <div class="lb-fx-row2">
                  <label class="lb-f">入场效果
                    <select data-chg="fxcfg" data-k="enter.type">${FX_ENTER_OPTS.map(([v, t]) => `<option value="${v}" ${M.cfg.enter.type === v ? "selected" : ""}>${t}</option>`).join("")}</select>
                  </label>
                  <label class="lb-f">入场时长 (ms)
                    <input type="number" min="50" max="2000" step="20" data-chg="fxcfg" data-t="num" data-k="enter.ms" value="${M.cfg.enter.ms || 150}" ${M.cfg.enter.type === "none" ? "disabled" : ""} />
                  </label>
                </div>
                <div class="lb-fx-row2">
                  <label class="lb-f">出场效果
                    <select data-chg="fxcfg" data-k="exit.type">${FX_EXIT_OPTS.map(([v, t]) => `<option value="${v}" ${M.cfg.exit.type === v ? "selected" : ""}>${t}</option>`).join("")}</select>
                  </label>
                  <label class="lb-f">出场时长 (ms)
                    <input type="number" min="50" max="2000" step="20" data-chg="fxcfg" data-t="num" data-k="exit.ms" value="${M.cfg.exit.ms || 150}" ${M.cfg.exit.type === "none" ? "disabled" : ""} />
                  </label>
                </div>
                <label class="lb-f">强调动作（喊叫 / 兴奋 / 重点句入场后触发）
                  <select data-chg="fxcfg" data-k="accent">${FX_ACCENT_OPTS.map(([v, t]) => `<option value="${v}" ${(M.cfg.accent || "none") === v ? "selected" : ""}>${t}</option>`).join("")}</select>
                </label>
                ${aiDirected ? `<div class="muted" style="font-size:12px">AI 导演模式下，AI 会逐句重新挑选动画和强调动作；这里的设置作为 AI 未覆盖句子的默认值。</div>` : ""}
              </div>

              <div class="lb-fx-sec">
                <div class="lb-fx-sec-title"><span>逐字效果与关键词强调</span></div>
                <div class="lb-fx-row3">
                  <label class="lb-f">逐字效果
                    <select data-chg="fxcfg" data-k="perChar.type">${FX_PERCHAR_OPTS.map(([v, t]) => `<option value="${v}" ${pc.type === v ? "selected" : ""}>${t}</option>`).join("")}</select>
                  </label>
                  <label class="lb-f">作用范围
                    <select data-chg="fxcfg" data-k="perChar.target" ${pc.type === "none" ? "disabled" : ""}>
                      <option value="song" ${pc.target === "song" ? "selected" : ""}>仅歌词行</option>
                      <option value="primary" ${pc.target === "primary" ? "selected" : ""}>主字幕行</option>
                      <option value="both" ${pc.target === "both" ? "selected" : ""} ${monoOnly ? "disabled" : ""}>主副两行（仅双语）</option>
                    </select>
                  </label>
                  <label class="lb-f">逐字高亮色
                    <input type="color" data-chg="fxcfg" data-k="perChar.highlightColor" value="${h(pc.highlightColor || "#ffe08a")}" ${pc.type === "none" ? "disabled" : ""} />
                  </label>
                </div>
                <div class="lb-opts">
                  <label class="check"><input type="checkbox" data-chg="fxcfg" data-k="emphasis.enabled" ${emp.enabled ? "checked" : ""} /> 启用关键词放大变色</label>
                  <label class="check"><input type="checkbox" data-chg="fxcfg" data-k="emphasis.toneStyle" ${emp.toneStyle ? "checked" : ""} ${emp.enabled ? "" : "disabled"} /> 语气驱动（喊叫弹出放大加粗 / 兴奋弹出 / 耳语虚化淡入 / 悲伤缓慢淡入变暗）</label>
                  <label class="check">强调色 <input type="color" data-chg="fxcfg" data-k="emphasis.keywordColor" value="${h(emp.keywordColor || "#ff6b8b")}" ${emp.enabled ? "" : "disabled"} /></label>
                </div>
                ${emp.enabled ? `<label class="lb-f">手动关键词（逗号分隔，句中出现时高亮，每句最多 2 个）
                  <input spellcheck="false" data-chg="fxkw" value="${h((emp.keywords || []).join("，"))}" placeholder="例如：主厨，快跑，小心" />
                </label>` : ""}
              </div>

              <div class="lb-fx-sec">
                <div class="lb-fx-sec-title"><span>③ AI 特效（可选）</span></div>
                <label class="check"><input type="checkbox" data-chg="fxai" ${M.cfg.useAI ? "checked" : ""} /> 启用 AI：结合上下文、台词节奏和双语对照逐句设计特效</label>
                ${M.cfg.useAI ? `<div class="muted" style="font-size:12px">使用模型：<strong>${h(fxAIModel() || "未配置")}</strong> <button class="link" data-act="nav" data-arg="settings/ai">更换</button></div>` : ""}
                ${M.cfg.useAI ? `<div class="lb-fx-aimodes">
                  ${FX_AI_MODES.map(([v, t, d]) => `<label class="lb-fx-aimode ${aiMode === v ? "active" : ""} ${v === "raw" ? "exp" : ""}">
                    <input type="radio" name="fxAiMode" data-chg="fxaiopt" data-k="aiMode" value="${v}" ${aiMode === v ? "checked" : ""} />
                    <span><strong>${t}</strong><span class="muted">${d}</span></span>
                  </label>`).join("")}
                </div>
                ${aiMode === "director" ? `<label class="lb-f">导演风格
                  <select data-chg="fxaiopt" data-k="aiStyle">${FX_AI_STYLES.map(([v, t]) => `<option value="${v}" ${(M.cfg.aiStyle || "auto") === v ? "selected" : ""}>${t}</option>`).join("")}</select>
                </label>` : ""}
                ${aiMode === "raw" ? `<div class="lb-note warn">实验模式：AI 生成的 ASS 标签只允许淡入淡出、移动、缩放、旋转、颜色、描边、模糊与 \\t 动画，禁止绘图/裁剪/卡拉 OK 标签，时间会被限制在句子时长内；校验失败的句子自动回退到当前预设。网页预览只能近似显示，请以「查看 ASS 片段」和播放器实际效果为准。</div>` : ""}
                <div class="muted" style="font-size:12px">${aiMode === "assist" ? "语气会驱动入场动画与字号（需勾选「语气驱动」），关键词需开启「关键词放大变色」才会高亮。" : "关键词高亮需开启「关键词放大变色」。"}单语字幕只处理主行。不同模式和风格分别缓存，切换后首次生成需要重新调用 AI。</div>` : ""}
                ${aiStatus}
              </div>

              <div class="lb-fx-sec">
                <div class="lb-dir-row">
                  <input spellcheck="false" data-inp="mset" data-k="saveName" value="${h(M.saveName)}" placeholder="输入名称，将当前参数保存为自定义预设" />
                  <div class="lb-pager-btns">
                    ${M.presetSource === "user" ? `<button type="button" class="sm" data-act="fxUpdatePreset">更新当前预设</button>` : ""}
                    <button type="button" class="sm" data-act="fxSavePreset">另存为预设</button>
                  </div>
                </div>
              </div>
            </div>
          </div>

          <div class="lb-section-title" style="margin-top:4px">
            <span>④ 效果预览 <span class="muted">近似预览，循环播放示例句</span></span>
            <div class="lb-pager-btns">
              <span id="fxCueCounter" class="muted" style="align-self:center;margin-right:4px"></span>
              <button type="button" class="sm" data-act="fxPrevCue">上一句</button>
              <button type="button" class="sm" data-act="fxReplayCue">重播</button>
              <button type="button" class="sm" data-act="fxNextCue">下一句</button>
              <button type="button" class="sm" data-act="fxToggleAss">${M.showAss ? "隐藏 ASS 片段" : "查看 ASS 片段"}</button>
            </div>
          </div>
          <div id="fxStage" class="lb-fx-stage"></div>
          ${M.showAss && M.assSnippet ? `<pre class="lb-preview" style="max-height:160px;font-size:11px">${h(M.assSnippet)}</pre>` : ""}

          <details style="margin-top:4px">
            <summary class="muted" style="cursor:pointer;font-size:13px">展开各集源字幕明细（${n}/${M.scope.length} 集）</summary>
            <div class="lb-table-wrap" style="margin-top:6px"><table><thead><tr><th>集</th><th>选中源字幕</th><th>操作</th></tr></thead><tbody>${epRows}</tbody></table></div>
          </details>`,
        foot: `<label class="check"><input type="checkbox" data-chg="mset" data-k="beside" ${M.beside ? "checked" : ""} /> 同时放到视频旁（额外保存为 .fx.ass，不替换普通字幕）</label>
          <span class="muted">${h(besideConflictText(true))}</span>
          <span class="lb-spacer"></span>
          <button class="primary" data-act="mrun" ${n && !M.loading && !(M.cfg.useAI && plan && plan.ready) ? "" : "disabled"}>生成特效字幕（${n} 集）</button>`,
      };
    },
    run() {
      if (!confirmBesideWrite(M.beside, true)) return;
      runTask(libApi("/fx/run", M.req()), `开始生成特效字幕（${M.n} 集）`);
    },
  }));
  M.refresh();
}

function openFxImportModal() {
  openModal({
    kind: "fxImport",
    json: "",
    conflict: "copy",
    dry: null,
    err: "",
    loading: false,
    async check() {
      if (!M.json.trim()) { M.err = "请先选择 JSON 文件或粘贴预设包内容"; drawModal(); return; }
      M.loading = true; M.err = "";
      drawModal();
      try {
        M.dry = await libApi("/fx/presets/import", { json: M.json, dryRun: true, conflict: M.conflict });
      } catch (err) {
        M.dry = null; M.err = err.message;
      }
      M.loading = false;
      drawModal();
    },
    view() {
      const dry = M.dry;
      const actLabel = { add: ["新增", "ok"], copy: ["另存副本", "accent"], overwrite: ["覆盖同名", "warn"] };
      const items = dry ? dry.items.map((it) => `<tr>
          <td><strong>${h(it.name)}</strong><div class="muted">${h(it.description || it.id)}</div></td>
          <td>${h(it.font)}${it.customFont ? ` <span class="chip warn">需设备支持</span>` : ""}</td>
          <td><span class="chip ${(actLabel[it.action] || actLabel.add)[1]}">${(actLabel[it.action] || actLabel.add)[0]}</span></td>
        </tr>`).join("") : "";
      const warns = dry && dry.warnings && dry.warnings.length
        ? `<div class="lb-fx-font-tip">${dry.warnings.map((w) => `<div>• ${h(w)}</div>`).join("")}</div>` : "";
      return {
        title: "导入特效预设包（JSON）",
        sub: "只导入样式与动效参数（schema=dualsub-fx-preset），不包含可执行代码或原始 ASS 标签；内置预设不会被覆盖。",
        body: `
          <div class="lb-opts">
            <label class="sm" style="border:1px solid var(--line);border-radius:8px;padding:5px 10px;cursor:pointer">
              选择本地 .json 文件 <input type="file" accept=".json,application/json" data-chg="fxJsonFile" style="display:none" />
            </label>
            <button type="button" class="sm" data-act="fxDryImport">校验预览</button>
            ${dry && dry.conflicts > 0 ? `<span class="lb-field">同名自定义预设处理
              <select data-chg="fxConflict">
                <option value="copy" ${M.conflict === "copy" ? "selected" : ""}>另存为副本（推荐）</option>
                <option value="overwrite" ${M.conflict === "overwrite" ? "selected" : ""}>覆盖已有自定义预设</option>
              </select></span>` : ""}
          </div>
          <textarea class="lb-fx-textarea" data-inp="mset" data-k="json" spellcheck="false" placeholder='粘贴预设包 JSON，例如 {"schema":"dualsub-fx-preset","version":1,"presets":[...]}'>${h(M.json)}</textarea>
          ${M.err ? `<div class="lb-note warn">${h(M.err)}</div>` : ""}
          ${warns}
          ${dry ? `<div class="lb-table-wrap"><table><thead><tr><th>预设</th><th>字体</th><th>导入方式</th></tr></thead><tbody>${items}</tbody></table></div>` : ""}`,
        foot: `<span class="muted">${dry ? `校验通过，共 ${dry.items.length} 套预设` : "建议先点「校验预览」核对"}</span>
          <span class="lb-spacer"></span>
          <button class="primary" data-act="mrun" ${M.json.trim() && !M.loading ? "" : "disabled"}>确认导入</button>`,
      };
    },
    async run() {
      if (M.conflict === "overwrite" && !confirm("同名自定义预设将被覆盖。确定继续？")) return;
      try {
        const res = await libApi("/fx/presets/import", { json: M.json, dryRun: false, conflict: M.conflict });
        await loadFxPresets();
        closeModal();
        toast(`已导入 ${res.saved} 套特效预设`);
      } catch (err) {
        M.err = err.message;
        drawModal();
      }
    },
  });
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
      const aiWarn = plan && plan.aiReady ? `<div class="lb-note warn">${h(plan.aiReady)} <button class="link" data-act="nav" data-arg="settings/ai">去设置</button></div>` : "";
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
      if (!confirmBesideWrite(M.beside, false)) return;
      runTask(libApi("/oneclick/run", M.req()), `开始处理 ${M.todo} 集`);
    },
  }));
  M.refresh();
}

function previewOutputs(f) {
  if (!f || f.status !== "done" || !f.output || f.error) return [];
  return String(f.output).split("、").map((p) => p.trim()).filter((p) => /\.(ass|ssa|srt|vtt)$/i.test(p));
}

let renderPreviewTimer = null;
let renderKaraTimers = [];
let renderClipSeq = 0;
let renderClipURL = "";
function stopRenderPreview(keepImage) {
  if (renderPreviewTimer) { clearTimeout(renderPreviewTimer); renderPreviewTimer = null; }
  renderKaraTimers.forEach((id) => clearTimeout(id));
  renderKaraTimers = [];
  renderClipSeq += 1;
  if (!keepImage && renderClipURL) {
    URL.revokeObjectURL(renderClipURL);
    renderClipURL = "";
  }
}

function cueStayMs(cue) {
  return Math.max(1600, Math.min(5000, ((cue && cue.endMs) || 0) - ((cue && cue.startMs) || 0) || 2200));
}

function scheduleNextCue(idx, cues, delayMs) {
  renderPreviewTimer = setTimeout(() => {
    if (!M || M.kind !== "render") return;
    M.cueIdx = (idx + 1) % cues.length;
    paintRenderStage();
  }, delayMs == null ? cueStayMs(cues[idx]) : delayMs);
}

function renderMediaURL(kind, query) {
  const q = new URLSearchParams({
    ...query,
    stamp: String((M && M.stamp) || 0),
  });
  return M && M.src && M.src.id
    ? `/api/library/subs/${M.src.id}/render/${kind}?${q}`
    : `/api/library/render/${kind}?path=${encodeURIComponent((M && M.src && M.src.path) || "")}&${q}`;
}

function renderFrameURL(cue) {
  return renderMediaURL("frame", { at: String(cueFrameMs(cue)) });
}

function renderAnimURL(clip) {
  return renderMediaURL("anim", {
    from: String(clip.from),
    to: String(clip.to),
    fps: String(clip.fps || 12),
  });
}

function cueEnterEndMs(cue) {
  let end = 0;
  ((cue && cue.events) || []).forEach((ev) => {
    end = Math.max(end, ev.fadeIn || 0);
    if (ev.move) end = Math.max(end, ev.move.t2 || 0);
    (ev.spans || []).forEach((sp) => {
      (sp.tweens || []).forEach((tw) => { end = Math.max(end, tw.t2 || 0); });
    });
  });
  return end;
}

function cueFadeOutMs(cue) {
  return ((cue && cue.events) || []).reduce((max, ev) => Math.max(max, ev.fadeOut || 0), 0);
}

function cueHasKaraoke(cue) {
  return ((cue && cue.events) || []).some((ev) => (ev.k || []).length);
}

function cuePlayerClips(cue) {
  const start = (cue && cue.startMs) || 0;
  const end = (cue && cue.endMs) || start;
  const dur = Math.max(0, end - start);
  const clips = { stillAt: cueFrameMs(cue) };
  if (dur <= 0) return clips;
  if (cueHasKaraoke(cue)) {
    clips.anim = { from: start, to: end, fps: 12 };
    return clips;
  }
  const enter = cueEnterEndMs(cue);
  if (enter >= 60) {
    clips.anim = { from: start, to: start + Math.min(dur, enter + 100), fps: 12 };
  }
  const fadeOut = cueFadeOutMs(cue);
  if (fadeOut >= 60 && dur > fadeOut + 40) {
    clips.exit = { from: end - fadeOut, to: end, fps: 12 };
  }
  return clips;
}

function playerHoldMs(cue, clips) {
  const animMs = clips.anim ? clips.anim.to - clips.anim.from : 0;
  const exitMs = clips.exit ? clips.exit.to - clips.exit.from : 0;
  return Math.max(cueStayMs(cue), animMs + exitMs + 240);
}

function cuePlayerURL(cue) {
  const clips = cuePlayerClips(cue);
  return clips.anim ? renderAnimURL(clips.anim) : renderFrameURL(cue);
}

const RENDER_MODE_KEY = "dualsub.renderMode";
function savedRenderMode() {
  return localStorage.getItem(RENDER_MODE_KEY) === "libass" ? "libass" : "approx";
}
function activeRenderMode() {
  if (!M || M.kind !== "render") return "approx";
  if (M.mode === "libass" && M.accurate && M.accurate.available) return "libass";
  return "approx";
}

function rgba(hex, alpha) {
  const hhex = String(hex || "#FFFFFF").replace("#", "");
  const n = parseInt(hhex.length === 3 ? hhex.split("").map((c) => c + c).join("") : hhex, 16);
  if (!Number.isFinite(n)) return `rgba(255,255,255,${alpha == null ? 1 : alpha})`;
  const a = alpha == null ? 1 : Math.max(0, Math.min(1, alpha));
  return `rgba(${(n >> 16) & 255},${(n >> 8) & 255},${n & 255},${a})`;
}

function outlineShadow(st, scale) {
  const w = Math.max(0, (st.outline || 0) * scale);
  const sh = Math.max(0, (st.shadow || 0) * scale);
  const parts = [];
  if (w > 0) {
    const c = rgba(st.outlineColor, st.outlineAlpha == null ? 1 : st.outlineAlpha);
    const r = Math.max(0.6, w);
    parts.push(`0 0 ${r}px ${c}`, `0 0 ${r}px ${c}`, `${Math.max(0.6, w * 0.7)}px ${Math.max(0.6, w * 0.7)}px 0 ${c}`);
  }
  if (sh > 0) parts.push(`${sh}px ${sh}px ${Math.max(0.6, sh)}px ${rgba(st.backColor, st.backAlpha == null ? 0.6 : st.backAlpha)}`);
  return parts.join(", ") || "none";
}

function spanHtml(span, base, scale, karaColor, drawScale) {
  const st = span.style || base;
  const size = Math.max(1, (st.size || base.size || 24) * scale);
  const sx = (st.scaleX || 100) / 100;
  const sy = (st.scaleY || 100) / 100;
  const fill = karaColor || st.color || base.color || "#FFFFFF";
  const alpha = st.alpha == null ? (base.alpha == null ? 1 : base.alpha) : st.alpha;
  const blur = span.blur || 0;
  const rot = st.angle ? ` rotate(${-st.angle}deg)` : "";
  // \alpha hides the glyph and its outline together. Opacity reveals both, so the outline keeps its visible colour.
  const outlineSt = (span.tweens || []).some((tw) => tw.alpha != null)
    ? { ...st, outlineAlpha: base.outlineAlpha, backAlpha: base.backAlpha }
    : st;
  const style = [
    `font-family:${st.font || base.font || "sans-serif"},sans-serif`,
    `font-size:${size}px`,
    `color:${rgba(fill, 1)}`,
    `opacity:${alpha}`,
    `font-weight:${st.bold ? 700 : 400}`,
    `font-style:${st.italic ? "italic" : "normal"}`,
    `letter-spacing:${(st.spacing || 0) * scale}px`,
    `text-shadow:${outlineShadow(outlineSt, drawScale || scale)}`,
    (sx !== 1 || sy !== 1 || rot) ? `display:inline-block;transform:scale(${sx},${sy})${rot}` : "",
    blur ? `filter:blur(${Math.min(8, blur) * (drawScale || scale)}px)` : "",
  ].filter(Boolean).join(";");
  const text = h(span.text || "").replaceAll("\n", "<br>");
  return `<span style="${style}">${text}</span>`;
}

function spanTransform(st, scaleX, scaleY, angle) {
  const sx = (scaleX == null ? (st.scaleX || 100) : scaleX) / 100;
  const sy = (scaleY == null ? (st.scaleY || 100) : scaleY) / 100;
  const rot = angle == null ? (st.angle || 0) : angle;
  return `scale(${sx},${sy})${rot ? ` rotate(${-rot}deg)` : ""}`;
}

function playSpanTweens(line, ev, scale, drawScale) {
  const base = ev.style || {};
  [...line.children].forEach((el, i) => {
    const span = (ev.spans || [])[i];
    if (!span || !(span.tweens || []).length) return;
    const st = span.style || base;
    let alpha = st.alpha == null ? (base.alpha == null ? 1 : base.alpha) : st.alpha;
    let scaleX = st.scaleX || 100;
    let scaleY = st.scaleY || 100;
    let angle = st.angle || 0;
    let blur = span.blur || 0;
    let size = st.size || base.size || 24;
    let color = st.color || base.color || "#FFFFFF";
    (span.tweens || []).forEach((tw) => {
      const t1 = Math.max(0, tw.t1 || 0);
      const t2 = Math.max(t1 + 1, tw.t2 || t1 + 1);
      const from = {
        opacity: alpha,
        transform: spanTransform(st, scaleX, scaleY, angle),
        filter: blur ? `blur(${Math.min(8, blur) * drawScale}px)` : "blur(0px)",
        fontSize: `${Math.max(1, size * scale)}px`,
        color: rgba(color, 1),
      };
      if (tw.alpha != null) alpha = tw.alpha;
      if (tw.scaleX != null) scaleX = tw.scaleX;
      if (tw.scaleY != null) scaleY = tw.scaleY;
      if (tw.angle != null) angle = tw.angle;
      if (tw.blur != null) blur = tw.blur;
      if (tw.size != null) size = tw.size;
      if (tw.color) color = tw.color;
      const to = {
        opacity: alpha,
        transform: spanTransform(st, scaleX, scaleY, angle),
        filter: blur ? `blur(${Math.min(8, blur) * drawScale}px)` : "blur(0px)",
        fontSize: `${Math.max(1, size * scale)}px`,
        color: rgba(color, 1),
      };
      el.style.display = "inline-block";
      el.animate([from, to], { delay: t1, duration: t2 - t1, fill: "forwards", easing: "linear" });
    });
  });
}

function placeRenderLine(el, ev, doc, stage, scale) {
  const st = ev.style || {};
  const align = st.align || 2;
  const col = (align - 1) % 3;
  const row = Math.floor((align - 1) / 3);
  const w = stage.clientWidth;
  const ht = stage.clientHeight;
  let x;
  let y;
  if (ev.move) {
    x = ev.move.x1 * scale;
    y = ev.move.y1 * scale;
  } else if (ev.pos) {
    x = ev.pos[0] * scale;
    y = ev.pos[1] * scale;
  } else {
    const ml = (st.marginL || 0) * scale;
    const mr = (st.marginR || 0) * scale;
    const mv = (st.marginV || 0) * scale;
    x = col === 0 ? ml : col === 2 ? w - mr : w / 2;
    y = row === 2 ? mv : row === 1 ? ht / 2 : ht - mv;
  }
  const tx = col === 0 ? "0" : col === 2 ? "-100%" : "-50%";
  const ty = row === 2 ? "0" : row === 1 ? "-50%" : "-100%";
  const rot = st.angle ? ` rotate(${-st.angle}deg)` : "";
  el.style.left = `${x}px`;
  el.style.top = `${y}px`;
  el.style.transform = `translate(${tx}, ${ty})${rot}`;
  el.style.transformOrigin = col === 0 ? (row === 2 ? "left top" : row === 1 ? "left center" : "left bottom") : col === 2 ? (row === 2 ? "right top" : row === 1 ? "right center" : "right bottom") : (row === 2 ? "center top" : row === 1 ? "center" : "center bottom");
  if (ev.move) {
    const t1 = Math.max(0, ev.move.t1 || 0);
    const t2 = Math.max(t1 + 1, ev.move.t2 || (M.doc && 0) || 400);
    el.style.transition = "none";
    requestAnimationFrame(() => {
      el.style.transition = `left ${t2 - t1}ms linear ${t1}ms, top ${t2 - t1}ms linear ${t1}ms`;
      el.style.left = `${ev.move.x2 * scale}px`;
      el.style.top = `${ev.move.y2 * scale}px`;
    });
  }
  if (ev.clip && doc.playResX) {
    const [x1, y1, x2, y2] = ev.clip;
    const top = Math.max(0, y1 / doc.playResY * 100);
    const right = Math.max(0, 100 - x2 / doc.playResX * 100);
    const bottom = Math.max(0, 100 - y2 / doc.playResY * 100);
    const left = Math.max(0, x1 / doc.playResX * 100);
    stage.style.clipPath = `inset(${top}% ${right}% ${bottom}% ${left}%)`;
  } else {
    stage.style.clipPath = "";
  }
}

function paintRenderStage() {
  if (!M || M.kind !== "render" || !M.doc) return;
  if (activeRenderMode() === "libass") {
    paintAccurateStage();
    return;
  }
  paintApproxStage();
}

function paintApproxStage() {
  const stage = $("renderStage");
  if (!stage) return;
  stopRenderPreview();
  const cues = M.doc.cues || [];
  if (!cues.length) {
    stage.innerHTML = `<div class="empty">没有可预览的字幕</div>`;
    return;
  }
  const idx = ((M.cueIdx || 0) % cues.length + cues.length) % cues.length;
  M.cueIdx = idx;
  const cue = cues[idx];
  stage.innerHTML = "";
  const scale = stage.clientWidth / (M.doc.playResX || 1920);
  (cue.events || []).forEach((ev) => {
    const st = ev.style || {};
    const line = document.createElement("div");
    line.className = "lb-render-line" + (st.borderStyle === 3 ? " box" : "");
    line.style.zIndex = String(10 + (ev.layer || 0));
    const baseSize = st.size || 24;
    const drawScale = Math.max(scale, 13 / baseSize);
    if (st.borderStyle === 3) line.style.background = rgba(st.backColor || "#000000", st.backAlpha == null ? 0.6 : st.backAlpha);
    const kara = ev.k || [];
    line.innerHTML = (ev.spans || []).map((sp, i) => {
      const hit = kara.find((k) => i >= k.from && i < k.to);
      return spanHtml(sp, st, scale, hit ? hit.color : "", drawScale);
    }).join("");
    if (st.borderStyle === 3) {
      [...line.children].forEach((child) => { child.style.textShadow = "none"; });
    }
    stage.appendChild(line);
    placeRenderLine(line, ev, M.doc, stage, scale);
    playSpanTweens(line, ev, scale, drawScale);
    const fadeIn = ev.fadeIn || 0;
    const fadeOut = ev.fadeOut || 0;
    const dur = Math.max(200, (cue.endMs || 0) - (cue.startMs || 0));
    if (fadeIn) {
      line.style.opacity = "0";
      line.animate([{ opacity: 0 }, { opacity: 1 }], { duration: fadeIn, fill: "forwards" });
    }
    if (fadeOut) {
      renderKaraTimers.push(setTimeout(() => {
        if (line.isConnected) line.animate([{ opacity: 1 }, { opacity: 0 }], { duration: fadeOut, fill: "forwards" });
      }, Math.max(0, dur - fadeOut)));
    }
    kara.forEach((k) => {
      renderKaraTimers.push(setTimeout(() => {
        if (!line.isConnected) return;
        [...line.children].forEach((child, i) => {
          if (i >= k.from && i < k.to) child.style.color = rgba((ev.spans[i] && ev.spans[i].style && ev.spans[i].style.color) || st.color, 1);
        });
      }, k.at || 0));
    });
  });
  const counter = $("renderCueCounter");
  if (counter) {
    const bits = [`${cue.startMs}–${cue.endMs} ms`, `${(cue.events || []).length} 行`];
    if (M.doc.approx) bits.push("部分特效为近似");
    counter.textContent = `第 ${idx + 1} / ${cues.length} 句 · ${bits.join(" · ")}`;
  }
  scheduleNextCue(idx, cues);
}

function renderModeBar() {
  const acc = (M && M.accurate) || {};
  const mode = activeRenderMode();
  const accurateBtn = acc.available
    ? `<button type="button" class="sm${mode === "libass" ? " on" : ""}" data-act="renderModeLibass">播放器效果</button>`
    : `<button type="button" class="sm" disabled title="${h(acc.reason || "播放器效果暂时不可用")}">播放器效果</button>`;
  return `<div class="lb-render-modes">
    <button type="button" class="sm${mode === "approx" ? " on" : ""}" data-act="renderModeApprox">近似预览</button>
    ${accurateBtn}
  </div>`;
}

function cueFrameMs(cue) {
  const start = (cue && cue.startMs) || 0;
  const end = (cue && cue.endMs) || start;
  if (end <= start) return start;
  return Math.round(start + (end - start) / 2);
}

function renderPreviewNote() {
  if (activeRenderMode() === "libass") {
    const bits = ["用 libass 按播放器方式渲染当前这一句。打字机、淡入淡出这类效果会播放一小段动画，静止字幕只画一张静帧。会按句子时长自动切到下一句，也可以点上一句、下一句。"];
    bits.push("SRT / VTT 使用 libass 的默认样式。");
    const warn = M.accurate && M.accurate.warning ? `<div class="lb-note warn">${h(M.accurate.warning)}</div>` : "";
    return `${warn}<div class="muted">${bits.join("")}</div>`;
  }
  if (M.mode === "libass" && M.accurate && !M.accurate.available) {
    return `<div class="lb-note warn">${h(M.accurate.reason || "播放器效果暂时不可用")}</div>`;
  }
  return M.doc && M.doc.approx
    ? `<div class="lb-note">这是按字幕文件近似画出来的效果。打字机、淡入淡出、定位、颜色、描边和常见逐字会尽量还原；绘图和三维旋转不会完整显示。</div>`
    : `<div class="muted">按字幕文件里的样式近似预览，方便检查位置和双语排版。</div>`;
}

async function paintAccurateStage() {
  if (!M || M.kind !== "render" || !M.doc) return;
  const stage = $("renderStage");
  if (!stage) return;
  const cues = M.doc.cues || [];
  if (!cues.length) {
    stopRenderPreview();
    stage.innerHTML = `<div class="empty">没有可预览的字幕</div>`;
    return;
  }
  const idx = ((M.cueIdx || 0) % cues.length + cues.length) % cues.length;
  M.cueIdx = idx;
  const cue = cues[idx];
  const counter = $("renderCueCounter");
  const keepImage = !!stage.querySelector("img");
  stopRenderPreview(keepImage);
  if (!keepImage) {
    if (counter) counter.textContent = "正在按播放器效果渲染…";
    stage.innerHTML = `<div class="empty">正在渲染这一句…</div>`;
  } else if (counter) {
    counter.textContent = "正在切换下一句…";
  }
  const seq = renderClipSeq;
  const clips = cuePlayerClips(cue);
  const holdMs = playerHoldMs(cue, clips);
  try {
    const res = await fetch(clips.anim ? renderAnimURL(clips.anim) : renderFrameURL(cue));
    if (!res.ok) {
      let msg = "渲染失败";
      try { msg = (await res.json()).error || msg; } catch (_) { /* keep default */ }
      throw new Error(msg);
    }
    const blob = await res.blob();
    if (!M || M.kind !== "render" || seq !== renderClipSeq) return;
    showPlayerImage(stage, blob);
    if (counter) {
      counter.textContent = `第 ${idx + 1} / ${cues.length} 句 · ${cue.startMs}–${cue.endMs} ms · 播放器效果`;
    }
    if (clips.exit) {
      const exitMs = clips.exit.to - clips.exit.from;
      fetch(renderAnimURL(clips.exit)).then((r) => r.blob()).catch(() => {});
      renderKaraTimers.push(setTimeout(() => {
        if (!M || M.kind !== "render" || seq !== renderClipSeq) return;
        fetch(renderAnimURL(clips.exit)).then((r) => {
          if (!r.ok) throw new Error("渲染失败");
          return r.blob();
        }).then((exitBlob) => {
          if (!M || M.kind !== "render" || seq !== renderClipSeq) return;
          const live = $("renderStage");
          if (live) showPlayerImage(live, exitBlob);
        }).catch(() => {});
      }, Math.max(0, holdMs - exitMs)));
    }
    scheduleNextCue(idx, cues, holdMs);
    if (cues.length > 1) fetch(cuePlayerURL(cues[(idx + 1) % cues.length])).then((r) => r.blob()).catch(() => {});
  } catch (err) {
    if (!M || M.kind !== "render" || seq !== renderClipSeq) return;
    stage.innerHTML = `<div class="lb-note warn">${h(err.message)}</div>`;
  }
}

function showPlayerImage(stage, blob) {
  const nextURL = URL.createObjectURL(blob);
  if (renderClipURL) URL.revokeObjectURL(renderClipURL);
  renderClipURL = nextURL;
  stage.innerHTML = `<img alt="播放器效果" src="${renderClipURL}">`;
  const img = stage.querySelector("img");
  if (img) {
    img.onload = () => {
      if (img.naturalWidth && img.naturalHeight) stage.style.aspectRatio = `${img.naturalWidth} / ${img.naturalHeight}`;
    };
  }
}

async function openRenderPreview(src) {
  openModal({
    kind: "render",
    loading: true,
    name: "",
    doc: null,
    cueIdx: 0,
    err: "",
    src,
    stamp: 0,
    mode: savedRenderMode(),
    accurate: null,
    view() {
      return {
        title: "预览渲染效果",
        sub: h(this.name || "外挂字幕"),
        wide: true,
        body: this.loading ? `<div class="empty">正在解析字幕…</div>` : this.err ? `<div class="lb-note warn">${h(this.err)}</div>` : `
          ${renderModeBar()}
          <div class="lb-fx-stage-bar">
            <span id="renderCueCounter" class="muted"></span>
            <span>
              <button type="button" class="sm" data-act="renderPrev">上一句</button>
              <button type="button" class="sm" data-act="renderNext">下一句</button>
              <button type="button" class="sm" data-act="renderReplay">重播</button>
            </span>
          </div>
          <div id="renderStage" class="lb-render-stage"></div>
          ${renderPreviewNote()}`,
        foot: `<span></span><button data-act="close">关闭</button>`,
      };
    },
    afterDraw() { if (!this.loading && this.doc) paintRenderStage(); },
  });
  try {
    const d = src.id
      ? await libApi(`/subs/${src.id}/render`)
      : await libApi(`/render?path=${encodeURIComponent(src.path)}`);
    if (M && M.kind === "render") {
      M.name = d.name;
      M.doc = d.doc;
      M.stamp = d.stamp || 0;
      M.accurate = d.accurate || { available: false, reason: "播放器效果暂时不可用" };
      M.loading = false;
      drawModal();
    }
  } catch (err) {
    if (M && M.kind === "render") {
      M.loading = false;
      M.err = err.message;
      drawModal();
    } else toast(err.message);
  }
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

// ---------- developer mode: task log ----------

async function loadDevLogs() {
  const box = $("devLogs");
  if (!box) return;
  let d;
  try { d = await api("/api/logs"); } catch (err) { box.innerHTML = `<div class="lb-note warn">${h(err.message)}</div>`; return; }
  const files = d.files || [];
  const rows = files.map((f) => `<tr>
      <td class="muted">${logStamp(f.modTime)}</td>
      <td>${h(f.title || f.name)}${f.active ? ' <span class="chip accent">运行中</span>' : ""}<div class="muted lb-log-fname">${h(f.name)}</div></td>
      <td class="num">${formatSize(f.size)}</td>
      <td class="lb-row-acts">
        <button class="sm" data-act="logFileView" data-arg="${h(f.name)}">查看</button>
        <button class="sm" data-act="logFileDownload" data-arg="${h(f.name)}">下载</button>
        <button class="sm danger" data-act="logFileDelete" data-arg="${h(f.name)}" ${f.active ? "disabled" : ""}>删除</button>
      </td></tr>`).join("");
  box.innerHTML = d.dir ? `
    <p class="muted">日志目录：<code>${h(d.dir)}</code>。每个任务一个文件（<code>jobs/</code>），<code>app.log</code> 记录每个任务的开始和结束。超过 30 天的任务日志会在服务启动时自动删除。</p>
    <div class="lb-log-files-bar">
      <span>共 ${files.length} 个任务日志，合计 ${formatSize(d.totalSize || 0)}</span>
      <span class="lb-spacer"></span>
      <button class="sm" data-act="logFileDownload" data-arg="app.log" ${d.appLogSize ? "" : "disabled"}>下载 app.log（${formatSize(d.appLogSize || 0)}）</button>
      <button class="sm" data-act="devLogsRefresh">刷新</button>
      <button class="sm danger" data-act="devLogsClear" ${files.length || d.appLogSize ? "" : "disabled"}>清除全部日志</button>
    </div>
    ${files.length ? `<div class="lb-log-files"><table class="lb-manage-table"><thead><tr><th>时间</th><th>任务</th><th class="num">大小</th><th></th></tr></thead><tbody>${rows}</tbody></table></div>` : '<p class="muted">还没有任务日志。</p>'}`
    : '<div class="lb-note warn">日志目录不可写，任务日志只保存在内存里。</div>';
}

document.addEventListener("settingstab", (ev) => {
  if (ev.detail === "dev") loadDevLogs();
  if (ev.detail === "prompts") loadPrompts();
});

// ---------- custom prompts ----------

const PR = { list: [], sel: "", drafts: {} };

async function loadPrompts() {
  const box = $("promptEditor");
  if (!box) return;
  try { PR.list = await api("/api/library/prompts"); } catch (err) { box.innerHTML = `<div class="lb-note warn">${h(err.message)}</div>`; return; }
  if (!PR.list.some((p) => p.id === PR.sel)) PR.sel = PR.list.length ? PR.list[0].id : "";
  renderPrompts();
}

function promptDirty(p) { return PR.drafts[p.id] !== undefined && PR.drafts[p.id] !== p.value; }

function promptListHtml() {
  let group = "";
  return PR.list.map((p) => {
    const head = p.group !== group ? `<div class="lb-prompt-group">${h((group = p.group))}</div>` : "";
    const mark = promptDirty(p) ? '<span class="chip warn">未保存</span>' : p.custom ? '<span class="chip accent">已自定义</span>' : "";
    return `${head}<button class="lb-prompt-item ${p.id === PR.sel ? "active" : ""}" data-act="promptPick" data-arg="${h(p.id)}"><span>${h(p.label)}</span>${mark}</button>`;
  }).join("");
}

function renderPrompts() {
  const box = $("promptEditor");
  const p = PR.list.find((x) => x.id === PR.sel);
  if (!box || !p) return;
  const text = PR.drafts[p.id] ?? p.value;
  box.innerHTML = `<div class="lb-prompt">
    <div class="lb-prompt-list" id="promptList">${promptListHtml()}</div>
    <div class="lb-prompt-edit">
      <div class="lb-prompt-head"><h2>${h(p.group)} · ${h(p.label)}</h2>${p.custom ? '<span class="chip accent">已自定义</span>' : '<span class="chip mute">默认</span>'}</div>
      <p class="muted">${h(p.desc)}</p>
      <textarea id="promptText" class="lb-fx-textarea lb-prompt-text" spellcheck="false">${h(text)}</textarea>
      <div class="lb-log-files-bar">
        <span class="muted" id="promptCount">${[...text].length} 字</span>
        <span class="lb-spacer"></span>
        <button class="sm" data-act="promptRevert" ${promptDirty(p) ? "" : "disabled"}>撤销修改</button>
        <button class="sm" data-act="promptReset" ${p.custom || promptDirty(p) ? "" : "disabled"}>恢复默认</button>
        <button class="sm primary" data-act="promptSave" ${promptDirty(p) ? "" : "disabled"}>保存</button>
      </div>
      ${p.fixed ? `<details class="lb-prompt-fixed"><summary>程序固定追加的部分（输入说明、输出格式和校验规则，不可修改）</summary><pre>${h(p.fixed)}</pre></details>` : ""}
      <p class="muted">提示词改动后，用到它的 AI 结果不再命中旧缓存，下次生成会重新调用接口；恢复默认后旧缓存仍可复用。</p>
    </div>
  </div>`;
}

async function savePrompts(changes) {
  const body = {};
  PR.list.forEach((p) => { if (p.custom) body[p.id] = p.value; });
  Object.assign(body, changes);
  Object.keys(body).forEach((k) => { if (body[k] === null) delete body[k]; });
  PR.list = await api("/api/library/prompts", { method: "PUT", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
}

document.addEventListener("input", (ev) => {
  if (ev.target.id !== "promptText") return;
  const p = PR.list.find((x) => x.id === PR.sel);
  if (!p) return;
  PR.drafts[p.id] = ev.target.value;
  $("promptCount").textContent = `${[...ev.target.value].length} 字`;
  $("promptList").innerHTML = promptListHtml();
  const dirty = promptDirty(p);
  document.querySelector('[data-act="promptSave"]').disabled = !dirty;
  document.querySelector('[data-act="promptRevert"]').disabled = !dirty;
  document.querySelector('[data-act="promptReset"]').disabled = !(p.custom || dirty);
});

const LOG_LEVELS = { debug: 0, info: 1, warn: 2, error: 3 };
const LOG_LEVEL_LABEL = { debug: "调试", info: "信息", warn: "警告", error: "错误" };

function logTime(t) {
  const d = new Date(t);
  return `${d.toLocaleTimeString("zh-CN", { hour12: false })}.${String(d.getMilliseconds()).padStart(3, "0")}`;
}

function jobLogText(entries) {
  return entries.map((e) => `${logTime(e.time)} [${LOG_LEVEL_LABEL[e.level] || e.level}]${e.item ? ` [${e.item}]` : ""} ${e.msg}`).join("\n");
}

function logStamp(t) {
  const d = new Date(t);
  return `${d.toLocaleDateString("zh-CN")} ${d.toLocaleTimeString("zh-CN", { hour12: false })}`;
}

// openJobLog shows a running/recent task's log (jobId) or a saved log file (file).
function openJobLog(jobId, file = "") {
  const job = jobId ? L.jobs.get(jobId) : null;
  openModal({
    kind: "jobLog",
    jobId,
    file,
    fileTitle: "",
    entries: [],
    dropped: 0,
    level: "debug",
    item: "",
    q: "",
    stick: true,
    err: "",
    loaded: false,
    timer: null,
    visible() {
      const min = LOG_LEVELS[M.level] || 0;
      const q = M.q.trim().toLowerCase();
      return M.entries.filter((e) => (LOG_LEVELS[e.level] ?? 1) >= min
        && (!M.item || e.item === M.item || (M.item === "__job" && !e.item))
        && (!q || `${e.item || ""} ${e.msg}`.toLowerCase().includes(q)));
    },
    async load() {
      const me = M;
      try {
        const d = jobId ? await api(`/api/jobs/${jobId}/log`) : await api(`/api/logs/view?name=${encodeURIComponent(file)}`);
        if (M !== me) return;
        const body = $("libModal").querySelector(".lb-modal-body");
        M.stick = !M.loaded || !body || body.scrollHeight - body.scrollTop - body.clientHeight < 40;
        M.entries = d.entries || [];
        M.dropped = d.dropped || 0;
        if (d.file) M.file = d.file;
        if (d.title) M.fileTitle = d.title;
        M.err = "";
      } catch (err) {
        if (M !== me) return;
        M.err = err.message;
      }
      M.loaded = true;
      drawModal();
      const j = jobId && L.jobs.get(jobId);
      if (j && (j.status === "running" || j.status === "queued")) {
        M.timer = setTimeout(() => { if (M === me) M.load(); }, 1500);
      }
    },
    afterDraw() {
      if (!M.stick) return;
      const body = $("libModal").querySelector(".lb-modal-body");
      if (body) body.scrollTop = body.scrollHeight;
    },
    view() {
      const items = [...new Set(M.entries.map((e) => e.item).filter(Boolean))];
      const rows = M.visible();
      const counts = { warn: 0, error: 0 };
      M.entries.forEach((e) => { if (counts[e.level] !== undefined) counts[e.level]++; });
      const j = (jobId && L.jobs.get(jobId)) || job || {};
      const running = j.status === "running" || j.status === "queued";
      const state = !jobId ? "已保存的日志文件。" : running ? "运行中，每 1.5 秒自动刷新。" : "任务已结束。";
      const where = M.file ? `日志文件：logs/jobs/${h(M.file)}` : "这个任务没有日志文件，只保存在内存里。";
      const lines = rows.map((e) => `<div class="lb-log-line lv-${h(e.level)}"><span class="t">${logTime(e.time)}</span><span class="lv">${LOG_LEVEL_LABEL[e.level] || h(e.level)}</span>${e.item ? `<span class="it" title="${h(e.item)}">${h(e.item)}</span>` : `<span class="it muted">任务</span>`}<span class="m">${h(e.msg)}</span></div>`).join("");
      return {
        wide: true,
        title: `任务日志 · ${h(j.title || M.fileTitle || jobId || M.file)}`,
        sub: `${state}共 ${M.entries.length} 条${counts.warn ? `，<span style="color:#b26a00">警告 ${counts.warn}</span>` : ""}${counts.error ? `，<span style="color:var(--danger)">错误 ${counts.error}</span>` : ""}${M.dropped ? `，页面里省略了中间 ${M.dropped} 条，日志文件里是完整的` : ""}。${where}`,
        body: `<div class="lb-log-bar">
            <select data-chg="joblog" data-k="level">
              ${[["debug", "全部级别"], ["info", "信息及以上"], ["warn", "只看警告和错误"], ["error", "只看错误"]].map(([v, t]) => `<option value="${v}" ${M.level === v ? "selected" : ""}>${t}</option>`).join("")}
            </select>
            <select data-chg="joblog" data-k="item">
              <option value="">全部条目</option>
              <option value="__job" ${M.item === "__job" ? "selected" : ""}>仅任务级</option>
              ${items.map((it) => `<option value="${h(it)}" ${M.item === it ? "selected" : ""}>${h(it)}</option>`).join("")}
            </select>
            <input data-chg="joblog" data-k="q" value="${h(M.q)}" placeholder="筛选关键字，回车生效" spellcheck="false" />
          </div>
          ${M.err ? `<div class="lb-note warn">${h(M.err)}</div>` : ""}
          <div class="lb-log">${lines || `<div class="muted" style="padding:12px">${M.loaded ? "没有符合条件的日志" : "正在读取…"}</div>`}</div>`,
        foot: `<span class="muted">AI 请求会记录模型、参数、耗时和 token 用量；不记录 API Key。</span><span class="lb-spacer"></span>
          <button class="sm" data-act="jobLogCopy">复制当前筛选</button>
          <button class="sm" data-act="jobLogDownload">下载完整日志</button>`,
      };
    },
  });
  M.load();
}

// ---------- tasks page ----------

const JOB_KIND = { scan: "扫描", extract: "提取", import: "入库", merge: "合并", translate: "AI 翻译", oneclick: "一键双语", fx: "特效字幕" };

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
    const active = j.status === "running" || j.status === "queued";
    const partial = active ? j.files.reduce((s, f) => s + (f.status === "running" ? Math.min(1, f.progress || 0) : 0), 0) : 0;
    const pct = j.total ? Math.min(100, Math.round(((j.done + partial) / j.total) * 100)) : 0;
    const chip = active ? `<span class="chip accent">进行中 ${j.done}/${j.total}</span>`
      : j.status === "done" ? `<span class="chip ok">完成</span>`
      : j.status === "cancelled" ? `<span class="chip mute">已取消</span>` : `<span class="chip danger">${h(j.message)}</span>`;
    const title = j.title || `转换合并 · ${j.total} 个文件`;
    const items = j.files.length > 1 || j.kind !== "scan" ? j.files.map((f) => {
      const label = f.label || f.path.split("/").pop();
      const p = Math.round((f.progress || 0) * 100);
      const msg = f.error ? `<span class="msg err">${h(f.error)}</span>` : `<span class="msg" title="${h(f.output || "")}">${h(f.message || f.status)}${f.output ? ` · ${h(f.output.split("、").map((p) => p.split("/").pop()).join("、"))}` : ""}${previewOutputs(f).map((p) => ` <button type="button" class="sm" data-act="renderOutput" data-arg="${h(p)}">预览</button>`).join("")}</span>`;
      return `<div class="lb-job-item"><span title="${h(label)}" style="overflow:hidden;text-overflow:ellipsis;white-space:nowrap">${h(label)}</span>${msg}<span class="muted">${f.status === "running" ? `${p}%` : ""}</span></div>`;
    }).join("") : `<div class="muted">${h(j.files[0] ? j.files[0].message : "")}</div>`;
    return `<div class="lb-job">
      <div class="lb-job-row"><div><strong>${h(title)}</strong><div class="muted">${JOB_KIND[j.kind] || "转换合并"} · ${new Date(j.createdAt).toLocaleString()}</div></div>
        <div class="lb-toolbar">${chip}${(L.settings || {}).devMode ? `<button class="sm" data-act="jobLog" data-arg="${j.id}">日志</button>` : ""}${active ? `<button class="sm" data-act="cancelJob" data-arg="${j.id}">取消</button>` : ""}</div></div>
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
let jobPoll = null;
function ensureJobPoll() {
  if (jobPoll || !runningJobs().length) return;
  jobPoll = setInterval(async () => {
    if (!runningJobs().length) {
      clearInterval(jobPoll);
      jobPoll = null;
      return;
    }
    try {
      const d = await api("/api/jobs");
      (d.jobs || []).forEach(onJob);
    } catch (err) {
      // The event stream remains the primary update path.
    }
  }, 1000);
}
function onJob(job) {
  const prev = L.jobs.get(job.id);
  L.jobs.set(job.id, job);
  renderBadge();
  renderTasks();
  ensureJobPoll();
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
  $("setFxConflict").value = st.fxConflict || "rename";
  $("setPrimaryLang").value = st.primaryLang;
  $("setSecondaryLang").value = st.secondaryLang;
  const ai = st.ai || {};
  $("aiBase").value = ai.baseUrl || "";
  $("aiModel").value = ai.model || "";
  $("aiFxModel").value = ai.fxModel || "";
  $("aiKey").value = ai.apiKey || "";
  $("aiBatch").value = ai.batchSize || 40;
  $("aiConc").value = ai.concurrency || 2;
  $("aiFxConc").value = ai.fxConcurrency || 6;
  $("aiTimeout").value = ai.timeoutSec || 180;
  $("aiAutoGloss").checked = !!ai.autoGlossary;
  $("aiThinking").checked = !!ai.thinking;
  $("setDevMode").checked = !!st.devMode;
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
    fxConflict: $("setFxConflict").value,
    primaryLang: $("setPrimaryLang").value,
    secondaryLang: $("setSecondaryLang").value,
    style: currentStyle(),
    devMode: $("setDevMode").checked,
    ai: {
      baseUrl: $("aiBase").value.trim(),
      model: $("aiModel").value.trim(),
      fxModel: $("aiFxModel").value.trim(),
      apiKey: $("aiKey").value.trim(),
      batchSize: Number($("aiBatch").value) || 40,
      concurrency: Number($("aiConc").value) || 2,
      fxConcurrency: Number($("aiFxConc").value) || 6,
      timeoutSec: Number($("aiTimeout").value) || 180,
      temperature: (st.ai && st.ai.temperature) || 0.3,
      autoGlossary: $("aiAutoGloss").checked,
      thinking: $("aiThinking").checked,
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
  loadFxPresets().catch(() => {});
}

["setShowQuick", "setBeside", "setNaming", "setConflict", "setFxConflict", "setPrimaryLang", "setSecondaryLang", "aiBase", "aiModel", "aiFxModel", "aiKey", "aiBatch", "aiConc", "aiFxConc", "aiTimeout", "aiAutoGloss", "aiThinking", "setDevMode"].forEach((id) => {
  $(id).addEventListener("change", saveSettingsSoon);
});
$("setDevMode").addEventListener("change", () => {
  L.settings = { ...(L.settings || {}), devMode: $("setDevMode").checked };
  renderTasks();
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
  const targets = [["翻译模型", s.model]];
  if (s.fxModel && s.fxModel !== s.model) targets.push(["特效字幕模型", s.fxModel]);
  $("aiTestStatus").textContent = "测试中…";
  const lines = [];
  for (const [label, model] of targets) {
    try {
      const d = await libApi("/ai/test", { ...s, model });
      lines.push(`${label} ${model}：连接正常，回复「${d.reply}」`);
    } catch (err) {
      lines.push(`${label} ${model || "（未填写）"}：${err.message}`);
    }
  }
  $("aiTestStatus").textContent = lines.join("；");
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
  fx() { openFx(); },
  fxOne(subId) {
    const e = L.drawer;
    const x = e && e.subs.find((s) => s.id === Number(subId));
    if (!e || !x) return;
    const epId = e.id;
    const lbl = `${x.originLabel} · ${x.langLabel}（${x.name}）`;
    closeDrawer();
    openFx({ episodeIds: [epId], subId: x.id, subLabel: lbl });
  },
  fxClearSub() { if (M && M.kind === "fx") { M.subId = 0; M.subLabel = ""; M.refresh(); } },
  fxPreset(id) { if (M && M.pickPreset) M.pickPreset(id); },
  async fxSavePreset() {
    if (!M || M.kind !== "fx") return;
    const name = (M.saveName || "").trim() || prompt("新预设名称：", "");
    if (!name || !name.trim()) return;
    try {
      const d = await libApi("/fx/presets", { name: name.trim(), config: M.cfg, asCopy: true });
      await loadFxPresets();
      M.presetId = d.preset.id;
      M.presetSource = "user";
      M.saveName = d.preset.name;
      drawModal();
      toast(`已保存预设「${d.preset.name}」`);
    } catch (err) { toast(err.message); }
  },
  async fxUpdatePreset() {
    if (!M || M.kind !== "fx" || M.presetSource !== "user") return;
    const name = (M.saveName || "").trim();
    if (!name) { toast("请填写预设名称"); return; }
    try {
      const d = await libApi("/fx/presets", { id: M.presetId, name, config: M.cfg, asCopy: false });
      await loadFxPresets();
      M.saveName = d.preset.name;
      drawModal();
      toast(`已更新预设「${d.preset.name}」`);
    } catch (err) { toast(err.message); }
  },
  async fxDelPreset(id, el) {
    if (!confirm(`确定删除自定义预设「${el.dataset.title}」吗？`)) return;
    try {
      await libApi(`/fx/presets/${encodeURIComponent(id)}`, {}, "DELETE");
      await loadFxPresets();
      toast("已删除预设");
    } catch (err) { toast(err.message); }
  },
  fxExportOne(id) { location.href = `/api/library/fx/presets/export?ids=${encodeURIComponent(id)}`; },
  fxExportCustom() {
    const hasCustom = (L.fxPresets || []).some((p) => p.source !== "builtin");
    if (!hasCustom) { toast("还没有自定义预设可导出"); return; }
    location.href = "/api/library/fx/presets/export?custom=1";
  },
  fxExportAll() { location.href = "/api/library/fx/presets/export"; },
  fxImportModal() { openFxImportModal(); },
  fxDryImport() { if (M && M.check) M.check(); },
  fxPrevCue() { if (M && M.kind === "fx") { M.cueIdx = (M.cueIdx || 0) - 1; paintFxStage(); } },
  fxNextCue() { if (M && M.kind === "fx") { M.cueIdx = (M.cueIdx || 0) + 1; paintFxStage(); } },
  fxReplayCue() { if (M && M.kind === "fx") paintFxStage(); },
  async fxToggleAss() {
    if (!M || M.kind !== "fx") return;
    M.showAss = !M.showAss;
    if (M.showAss) {
      try {
        const pv = await libApi("/fx/preview", M.req());
        if (M && M.kind === "fx") M.assSnippet = pv.ass || "";
      } catch (err) { toast(err.message); }
    }
    drawModal();
  },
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
  delEpisodeSubs() {
    L.menu = ""; renderLibrary();
    const ids = scopeIds();
    if (!ids.length) return;
    askDeleteScope(`删除「${scopeText(ids)}」的字幕`, "内封字幕不受影响。", async (scope) => {
      const d = await libApi("/episodes/delete-subs", { episodeIds: ids, scope });
      L.selected.clear();
      refreshLibrary();
      return d.deleted;
    });
  },
  clearSel() { L.selected.clear(); renderLibrary(); },
  missExport() {
    const ids = missTargets().map((e) => e.id);
    if (ids.length) location.href = `/api/library/export?ids=${ids.join(",")}`;
  },
  missDelete() {
    const ids = (L.missing || []).filter((e) => L.missSel.has(e.id)).map((e) => e.id);
    if (!ids.length) return;
    askDeleteScope(`删除这 ${ids.length} 集的字幕`, "视频已经不在了，删除的字幕无法恢复。", async (scope) => {
      const d = await libApi("/episodes/delete-subs", { episodeIds: ids, scope });
      L.missSel.clear();
      refreshLibrary();
      return d.deleted;
    });
  },
  manageDelWork(id, el) {
    const title = el.dataset.title;
    askDeleteScope(`删除「${title}」的全部字幕`, "视频、作品记录和内封字幕会保留。", async (scope) => {
      const d = await libApi(`/works/${id}/delete-subs`, { scope });
      await loadManage();
      refreshLibrary();
      return d.deleted;
    });
  },
  delScopeRun(scope) { if (M && M.runScope) M.runScope(scope); },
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
    if (!confirmBesideWrite(true, false)) return;
    try { const s = await libApi(`/subs/${id}/beside`, {}); toast(`已放到视频旁：${s.besidePath.split("/").pop()}`); refreshLibrary(); } catch (err) { toast(err.message); }
  },
  async besideOff(id) {
    try { await libApi(`/subs/${id}/beside`, {}, "DELETE"); toast("已从视频旁移除，字幕库里的仍保留"); refreshLibrary(); } catch (err) { toast(err.message); }
  },
  delSub(id) {
    const e = L.drawer;
    const x = e && e.subs.find((s) => s.id === Number(id));
    if (!x) return;
    if (!(x.inLibrary && x.beside)) {
      if (!confirm(x.beside ? "删除这份字幕？视频旁的文件会被删除。" : "删除这份字幕？字幕库里的文件会被删除。")) return;
      ACT.delSubDo(`${id}:all`);
      return;
    }
    openModal({
      view() {
        return {
          title: "删除字幕",
          sub: h(x.name),
          body: `<div class="lb-note">这份字幕同时在字幕库和视频旁，选择要删除的位置：</div>
            <div class="lb-loc muted" style="margin:8px 0">字幕库：${h(x.libPath)}<br>视频旁：${h(x.besidePath)}</div>
            <div class="lb-toolbar" style="flex-direction:column;align-items:stretch;gap:8px">
              <button class="danger" data-act="delSubDo" data-arg="${x.id}:all">全部删除（字幕库和视频旁）</button>
              <button data-act="delSubDo" data-arg="${x.id}:lib">只删字幕库里的（保留视频旁）</button>
              <button data-act="delSubDo" data-arg="${x.id}:beside">只删视频旁的（保留字幕库）</button>
            </div>`,
          foot: `<span></span><button data-act="close">取消</button>`,
        };
      },
    });
  },
  async delSubDo(arg) {
    const [id, scope] = String(arg).split(":");
    try {
      await libApi(`/subs/${id}?scope=${scope}`, {}, "DELETE");
      if (M) closeModal();
      toast("已删除");
      refreshLibrary();
    } catch (err) { toast(err.message); }
  },
  previewSub(id) { previewSub(Number(id)); },
  renderSub(id) { openRenderPreview({ id: Number(id) }); },
  renderOutput(path) { openRenderPreview({ path }); },
  renderPrev() {
    if (!M || M.kind !== "render") return;
    M.cueIdx = (M.cueIdx || 0) - 1;
    paintRenderStage();
  },
  renderNext() {
    if (!M || M.kind !== "render") return;
    M.cueIdx = (M.cueIdx || 0) + 1;
    paintRenderStage();
  },
  renderReplay() {
    if (!M || M.kind !== "render") return;
    paintRenderStage();
  },
  renderModeApprox() {
    if (!M || M.kind !== "render") return;
    M.mode = "approx";
    localStorage.setItem(RENDER_MODE_KEY, "approx");
    drawModal();
  },
  renderModeLibass() {
    if (!M || M.kind !== "render" || !(M.accurate && M.accurate.available)) return;
    M.mode = "libass";
    localStorage.setItem(RENDER_MODE_KEY, "libass");
    drawModal();
  },
  extractOne(id) {
    const e = L.drawer;
    const x = e && e.subs.find((s) => s.id === Number(id));
    if (!x) return;
    const beside = (L.settings || {}).besideDefault !== false;
    if (!confirmBesideWrite(beside, false)) return;
    runTask(libApi("/extract", { episodeIds: [e.id], subIds: [x.id], beside }), "开始提取");
  },
  async cancelJob(id) {
    try { await api(`/api/jobs/${id}/cancel`, { method: "POST" }); } catch (err) { toast(err.message); }
  },
  jobLog(id) { openJobLog(id); },
  logFileView(name) { openJobLog("", name); },
  logFileDownload(name) { location.href = `/api/logs/file?name=${encodeURIComponent(name)}&download=1`; },
  async logFileDelete(name) {
    if (!confirm(`删除日志文件 ${name}？`)) return;
    try { await api(`/api/logs/file?name=${encodeURIComponent(name)}`, { method: "DELETE" }); loadDevLogs(); } catch (err) { toast(err.message); }
  },
  devLogsRefresh() { loadDevLogs(); },
  promptPick(id) { PR.sel = id; renderPrompts(); },
  promptRevert() { delete PR.drafts[PR.sel]; renderPrompts(); },
  async promptSave() {
    const text = PR.drafts[PR.sel];
    if (text === undefined) return;
    try {
      await savePrompts({ [PR.sel]: text.trim() ? text : null });
      delete PR.drafts[PR.sel];
      renderPrompts();
      toast("提示词已保存");
    } catch (err) { toast(err.message); }
  },
  async promptReset() {
    if (!confirm("恢复为默认提示词？你的修改会丢失。")) return;
    try {
      await savePrompts({ [PR.sel]: null });
      delete PR.drafts[PR.sel];
      renderPrompts();
      toast("已恢复默认");
    } catch (err) { toast(err.message); }
  },
  async devLogsClear() {
    if (!confirm("清除全部日志？运行中任务的日志会保留，其余任务日志文件、app.log 和任务页里已结束任务的日志都会清空。")) return;
    try {
      const d = await api("/api/logs", { method: "DELETE" });
      toast(`已清除 ${d.removed} 个任务日志文件`);
      loadDevLogs();
    } catch (err) { toast(err.message); }
  },
  async jobLogCopy() {
    if (!M || M.kind !== "jobLog") return;
    try { await navigator.clipboard.writeText(jobLogText(M.visible())); toast("日志已复制"); } catch (err) { toast("复制失败：" + err.message); }
  },
  jobLogDownload() {
    if (!M || M.kind !== "jobLog") return;
    if (M.file) { location.href = `/api/logs/file?name=${encodeURIComponent(M.file)}&download=1`; return; }
    const blob = new Blob([jobLogText(M.entries)], { type: "text/plain;charset=utf-8" });
    const a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = `dualsub-task-${M.jobId}.log`;
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 1000);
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
    case "mplan":
      M[el.dataset.k] = val;
      if (el.dataset.k === "from") M.rule = "auto";
      M.refresh();
      break;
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
    case "fxsrc": {
      if (!M || M.kind !== "fx") break;
      M[el.dataset.k] = val;
      if (el.dataset.k === "lang") M.rule = "auto";
      M.refresh();
      break;
    }
    case "fxfont": {
      if (!M || M.kind !== "fx") break;
      if (val === "__custom__") {
        M.customFontMode = true;
      } else {
        M.customFontMode = false;
        M.cfg.base.font = val;
      }
      if (M.showAss) M.refresh(); else drawModal();
      break;
    }
    case "fxcfg": {
      if (!M || M.kind !== "fx") break;
      let v = val;
      if (el.dataset.t === "num") v = Number(el.value) || 0;
      else if (el.dataset.t === "float") v = parseFloat(el.value) || 0;
      setFxPath(M.cfg, el.dataset.k, v);
      if (el.dataset.k === "base.font") M.customFontMode = !isCommonFxFont(v);
      if (M.showAss) M.refresh(); else drawModal();
      break;
    }
    case "fxkw": {
      if (!M || M.kind !== "fx") break;
      M.cfg.emphasis.keywords = String(el.value || "").split(/[,，、;；]+/).map((s) => s.trim()).filter(Boolean);
      if (M.showAss) M.refresh(); else drawModal();
      break;
    }
    case "fxai": {
      if (!M || M.kind !== "fx") break;
      M.cfg.useAI = !!el.checked;
      if (M.cfg.useAI) {
        // AI results only show up as keyword highlights and tone effects, so make sure those are on.
        M.cfg.emphasis = M.cfg.emphasis || {};
        M.cfg.emphasis.enabled = true;
        M.cfg.emphasis.toneStyle = true;
        M.cfg.specialRules = true;
        if (!M.cfg.aiMode) M.cfg.aiMode = "director";
      }
      M.refresh();
      break;
    }
    case "fxaiopt": {
      if (!M || M.kind !== "fx") break;
      M.cfg[el.dataset.k] = el.value;
      M.refresh();
      break;
    }
    case "joblog": {
      if (!M || M.kind !== "jobLog") break;
      M[el.dataset.k] = el.type === "checkbox" ? el.checked : el.value;
      M.stick = true;
      drawModal();
      break;
    }
    case "fxConflict": {
      if (!M || M.kind !== "fxImport") break;
      M.conflict = val;
      M.check();
      break;
    }
    case "fxJsonFile": {
      if (!M || M.kind !== "fxImport" || !el.files || !el.files[0]) break;
      const reader = new FileReader();
      reader.onload = () => {
        if (!M || M.kind !== "fxImport") return;
        M.json = String(reader.result || "");
        M.check();
      };
      reader.readAsText(el.files[0]);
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
  if (ev.detail !== "library" && L.drawer) closeDrawer();
  if (ev.detail === "library") renderLibrary();
  if (ev.detail === "manage") loadManage();
  if (ev.detail === "tasks") renderTasks();
  if (ev.detail === "settings") loadFxPresets().catch(() => {});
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
