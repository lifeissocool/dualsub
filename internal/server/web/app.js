const state = {
  path: "",
  parent: "",
  entries: [],
  picked: new Set(),
  scan: [],
  jobId: "",
  scanAbort: null,
  onlineFile: null,
  onlineItems: [],
  onlineFiles: {},
  onlineQuery: {},
  slots: {},
};

const $ = (id) => document.getElementById(id);

function toast(message) {
  const el = $("toast");
  el.textContent = message;
  el.classList.remove("hidden");
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => el.classList.add("hidden"), 2800);
}

const PAGES = ["library", "manage", "tasks", "work", "settings"];

const SETTING_TABS = {
  storage: ["字幕库与目录", "媒体库、字幕库目录和视频旁字幕的命名方式。改动后自动保存。"],
  ai: ["AI 配置", "AI 翻译和 AI 特效字幕共用的接口，可以给两者分别指定模型。改动后自动保存，密钥只保存在本机。"],
  prompts: ["提示词", "AI 翻译和 AI 特效字幕发给模型的提示词。默认内容可以直接改，改完点「保存」；输出格式部分由程序固定追加，保证结果能被正确解析。"],
  style: ["字幕显示与输出", "默认语言和双语字幕样式。改动后自动保存。"],
  fx: ["特效预设", "普通字幕转 ASS 特效字幕所用的预设模板。"],
  sources: ["字幕源", "在线搜索用到的字幕网站和密钥，修改后点「保存字幕源」。"],
  dev: ["开发者", "排查问题用的辅助功能。改动后自动保存。"],
};

function showSettingsTab(tab) {
  if (!SETTING_TABS[tab]) tab = localStorage.getItem("dualsub.setTab") || "storage";
  if (!SETTING_TABS[tab]) tab = "storage";
  localStorage.setItem("dualsub.setTab", tab);
  document.querySelectorAll("#setSubNav [data-set]").forEach((b) => b.classList.toggle("active", b.dataset.set === tab));
  document.querySelectorAll("#page-settings [data-set-sec]").forEach((el) => el.classList.toggle("hidden", el.dataset.setSec !== tab));
  $("setTitle").textContent = SETTING_TABS[tab][0];
  $("setDesc").textContent = SETTING_TABS[tab][1];
  document.dispatchEvent(new CustomEvent("settingstab", { detail: tab }));
  return tab;
}

function showPage(name) {
  let [page, sub] = String(name || "").split("/");
  if (!PAGES.includes(page)) page = "library";
  document.querySelectorAll(".nav-btn").forEach((btn) => {
    btn.classList.toggle("active", btn.dataset.page === page);
  });
  PAGES.forEach((p) => $(`page-${p}`).classList.toggle("hidden", p !== page));
  $("setSubNav").classList.toggle("hidden", page !== "settings");
  let hash = page;
  if (page === "settings") hash += "/" + showSettingsTab(sub);
  if (page !== "work") closeOnline();
  if (location.hash !== `#${hash}`) history.replaceState(null, "", `#${hash}`);
  document.dispatchEvent(new CustomEvent("pagechange", { detail: page }));
}

function openOnlineDrawer() {
  $("onlinePanel").classList.remove("hidden");
  $("onlineMask").classList.remove("hidden");
}

function closeOnline() {
  $("onlinePanel").classList.add("hidden");
  $("onlineMask").classList.add("hidden");
}

async function api(url, options) {
  const res = await fetch(url, options);
  const data = await res.json();
  if (!res.ok) throw new Error(data.error || "请求失败");
  return data;
}

function formatSize(n) {
  if (!n) return "0 B";
  const units = ["B", "KB", "MB", "GB", "TB"];
  let i = 0;
  let v = n;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v.toFixed(i ? 1 : 0)} ${units[i]}`;
}

function formatDuration(sec) {
  if (!sec) return "-";
  const s = Math.round(sec);
  const h = Math.floor(s / 3600);
  const m = Math.floor((s % 3600) / 60);
  const r = s % 60;
  return `${h}:${String(m).padStart(2, "0")}:${String(r).padStart(2, "0")}`;
}

async function loadRoots() {
  const data = await api("/api/roots");
  $("roots").innerHTML = data.roots.map((root) => `<button data-root="${root}">${root}</button>`).join("");
  $("roots").querySelectorAll("button").forEach((btn) => {
    btn.onclick = () => browse(btn.dataset.root);
  });
  if (data.roots[0]) await browse(data.roots[0]);
}

function abortScan() {
  if (state.scanAbort) {
    state.scanAbort.abort();
    state.scanAbort = null;
  }
  $("scanBtn").disabled = false;
  $("scanBtn").textContent = "扫描字幕轨";
}

function clearScan() {
  abortScan();
  state.scan = [];
  renderScan();
}

async function browse(path) {
  const data = await api(`/api/browse?path=${encodeURIComponent(path || "")}`);
  state.path = data.path;
  state.parent = data.parent;
  state.entries = data.entries || [];
  $("pathInput").value = data.path;
  $("selectAllVideos").checked = false;
  state.picked.clear();
  renderBrowser();
  clearScan();
}

function renderBrowser() {
  const dirs = state.entries.filter((e) => e.dir);
  const files = state.entries.filter((e) => !e.dir);
  $("dirList").innerHTML = dirs.map((d) => `<button class="item dir-item" data-dir="${d.path}"><span>${d.name}</span><span class="muted">目录</span></button>`).join("") || `<div class="empty">没有子目录</div>`;
  $("dirList").querySelectorAll("[data-dir]").forEach((el) => {
    el.onclick = () => browse(el.dataset.dir);
  });
  $("fileList").innerHTML = files.map((f) => {
    const checked = state.picked.has(f.path) ? "checked" : "";
    const kind = f.video ? "视频" : f.pack ? "压缩包" : "字幕";
    return `<label class="item"><span><input type="checkbox" data-file="${f.path}" ${checked} ${f.video ? "" : "disabled"} /> ${f.name}<div class="muted">${kind} · ${formatSize(f.size)}</div></span></label>`;
  }).join("") || `<div class="empty">这个目录里没有视频</div>`;
  $("fileList").querySelectorAll("input[data-file]").forEach((el) => {
    el.onchange = () => {
      if (el.checked) state.picked.add(el.dataset.file);
      else state.picked.delete(el.dataset.file);
      updatePicked();
      clearScan();
    };
  });
  updatePicked();
}

function updatePicked() {
  $("pickedCount").textContent = `已选 ${state.picked.size} 项`;
}

function selectedScanPaths() {
  if (state.picked.size) return [...state.picked];
  return [state.path];
}

const styleKey = "dualsub-style";

function currentStyle() {
  return {
    format: $("styleFormat").value,
    order: $("styleOrder").value,
    colorEnabled: $("styleColorEnabled").checked,
    primaryColor: $("stylePrimaryColor").value,
    secondaryColor: $("styleSecondaryColor").value,
    fontSize: Number($("styleFontSize").value) || 22,
    primaryBold: $("stylePrimaryBold").checked,
    secondaryBold: $("styleSecondaryBold").checked,
    outline: $("styleOutline").checked,
    fade: $("styleFade").checked,
    fadeMs: Number($("styleFadeMs").value) || 200,
  };
}

function applyStyleToForm(style) {
  if (!style) return;
  if (style.format) $("styleFormat").value = style.format;
  if (style.order) $("styleOrder").value = style.order;
  $("styleColorEnabled").checked = !!style.colorEnabled;
  if (style.primaryColor) $("stylePrimaryColor").value = style.primaryColor;
  if (style.secondaryColor) $("styleSecondaryColor").value = style.secondaryColor;
  if (style.fontSize) $("styleFontSize").value = style.fontSize;
  $("stylePrimaryBold").checked = !!style.primaryBold;
  $("styleSecondaryBold").checked = !!style.secondaryBold;
  $("styleOutline").checked = style.outline !== false;
  $("styleFade").checked = !!style.fade;
  if (style.fadeMs) $("styleFadeMs").value = style.fadeMs;
  $("styleFadeMs").disabled = !style.fade;
}

function saveStyle() {
  document.dispatchEvent(new CustomEvent("stylechange", { detail: currentStyle() }));
}

// Older versions kept the style in the browser; hand it to the server once.
function legacyStyle() {
  try {
    const raw = localStorage.getItem(styleKey);
    if (!raw) return null;
    localStorage.removeItem(styleKey);
    return JSON.parse(raw);
  } catch (_) {
    return null;
  }
}

function renderStylePreview() {
  const style = currentStyle();
  const preview = $("stylePreview");
  const primary = $("previewPrimary");
  const secondary = $("previewSecondary");
  const size = Math.max(12, Math.min(72, style.fontSize || 22));
  preview.style.fontSize = `${Math.round(size * 0.9)}px`;
  primary.style.color = style.colorEnabled ? style.primaryColor : "#ffffff";
  secondary.style.color = style.colorEnabled ? style.secondaryColor : "#ffffff";
  primary.style.fontWeight = style.primaryBold ? "700" : "500";
  secondary.style.fontWeight = style.secondaryBold ? "700" : "500";
  primary.style.textShadow = style.outline ? "0 1px 2px rgba(0,0,0,.8)" : "none";
  secondary.style.textShadow = style.outline ? "0 1px 2px rgba(0,0,0,.8)" : "none";
  if (style.order === "secondary-first") {
    preview.appendChild(secondary);
    preview.appendChild(primary);
  } else {
    preview.appendChild(primary);
    preview.appendChild(secondary);
  }
}

function bindStyleControls() {
  ["styleFormat", "styleOrder", "styleColorEnabled", "stylePrimaryColor", "styleSecondaryColor", "styleFontSize", "stylePrimaryBold", "styleSecondaryBold", "styleOutline", "styleFade", "styleFadeMs"].forEach((id) => {
    $(id).addEventListener("input", () => {
      renderStylePreview();
      if (id === "styleFormat") clearScan();
    });
    $(id).addEventListener("change", () => {
      if (id === "styleFade") $("styleFadeMs").disabled = !$("styleFade").checked;
      saveStyle();
      renderStylePreview();
      if (id === "styleFormat") clearScan();
    });
  });
  renderStylePreview();
}

function trackLabel(t) {
  const name = t.name || "未命名";
  return `#${t.number} ${t.language} ${t.codec} ${name}`;
}

function canProcess(file) {
  if (file.error || (file.suggest && file.suggest.alreadyDual)) return false;
  return (file.tracks || []).some((t) => t.text);
}

function canOnline(file) {
  return !file.error;
}

function selectedScanFiles() {
  return state.scan.filter((f) => f.checked && canProcess(f));
}

function updateStartBtn() {
  $("startBtn").disabled = selectedScanFiles().length === 0;
  const selectable = state.scan.filter(canProcess);
  $("selectAllScan").disabled = selectable.length === 0;
  $("selectAllScan").checked = selectable.length > 0 && selectable.every((f) => f.checked);
}

function renderScan() {
  if (!state.scan.length) {
    $("scanEmpty").classList.remove("hidden");
    $("scanTable").classList.add("hidden");
    $("selectAllScan").checked = false;
    $("selectAllScan").disabled = true;
    $("startBtn").disabled = true;
    return;
  }
  $("scanEmpty").classList.add("hidden");
  $("scanTable").classList.remove("hidden");
  const rows = state.scan.map((file, idx) => {
    const checked = file.checked ? "checked" : "";
    const disabled = canProcess(file) ? "" : "disabled";
    if (file.error) {
      return `<tr><td class="pick"><input type="checkbox" data-scan="${idx}" ${disabled} /></td><td>${file.name}</td><td colspan="4"><span class="tag warn">${file.error}</span></td></tr>`;
    }
    const tracks = file.tracks || [];
    const options = tracks.map((t) => `<option value="${t.number}">${trackLabel(t)}</option>`).join("");
    const dual = file.suggest && file.suggest.alreadyDual ? `<span class="tag ok">已有双语字幕</span>` : "";
    const existed = file.hasOutput ? `<span class="tag">已有输出</span>` : "";
    const onlineBtn = "";
    return `<tr>
      <td class="pick"><input type="checkbox" data-scan="${idx}" ${checked} ${disabled} /></td>
      <td class="file-cell">${file.name}<div class="muted">${formatSize(file.size)} · ${formatDuration(file.duration)}</div><div class="file-actions">${dual}${existed}${onlineBtn}</div></td>
      <td><select data-primary="${idx}">${options || `<option value="-1">无内封字幕</option>`}</select></td>
      <td><select data-secondary="${idx}"><option value="-1">不合并，仅导出主轨</option>${options}</select></td>
      <td class="muted">${(file.suggest && file.suggest.reason) || ""}</td>
    </tr>`;
  }).join("");
  $("scanTable").innerHTML = `<table><thead><tr><th class="pick"></th><th>文件</th><th>主字幕</th><th>副字幕</th><th>说明</th></tr></thead><tbody>${rows}</tbody></table>`;
  state.scan.forEach((file, idx) => {
    if (file.error) return;
    const p = $("scanTable").querySelector(`[data-primary="${idx}"]`);
    const s = $("scanTable").querySelector(`[data-secondary="${idx}"]`);
    if (p && file.suggest && file.suggest.primary) p.value = String(file.suggest.primary.number);
    if (s) s.value = !file.suggest || file.suggest.alreadyDual || !file.suggest.secondary ? "-1" : String(file.suggest.secondary.number);
  });
  $("scanTable").querySelectorAll("[data-online]").forEach((el) => {
    el.onclick = () => openOnline(Number(el.dataset.online));
  });
  $("scanTable").querySelectorAll("input[data-scan]").forEach((el) => {
    el.onchange = () => {
      state.scan[Number(el.dataset.scan)].checked = el.checked;
      updateStartBtn();
    };
  });
  updateStartBtn();
}

async function scan() {
  abortScan();
  const ac = new AbortController();
  state.scanAbort = ac;
  $("scanBtn").disabled = true;
  $("scanBtn").textContent = "扫描中...";
  $("scanEmpty").textContent = "正在扫描字幕轨...";
  state.scan = [];
  renderScan();
  try {
    const res = await fetch("/api/scan", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        paths: selectedScanPaths(),
        recursive: $("recursive").checked,
        primaryLang: $("primaryLang").value,
        secondaryLang: $("secondaryLang").value,
        format: $("styleFormat").value,
      }),
      signal: ac.signal,
    });
    if (!res.ok) {
      let message = "请求失败";
      try {
        const data = await res.json();
        if (data.error) message = data.error;
      } catch (_) {}
      throw new Error(message);
    }
    const reader = res.body.getReader();
    const decoder = new TextDecoder();
    let buf = "";
    while (true) {
      const { value, done } = await reader.read();
      if (done) break;
      buf += decoder.decode(value, { stream: true });
      const lines = buf.split("\n");
      buf = lines.pop();
      for (const line of lines) {
        if (!line.trim()) continue;
        const ev = JSON.parse(line);
        if (ev.type === "start") {
          $("scanBtn").textContent = ev.total ? `扫描中 0/${ev.total}` : "扫描中...";
          if (!ev.total) $("scanEmpty").textContent = "没有找到视频文件。";
        } else if (ev.type === "file" && ev.file) {
          state.scan.push({ ...ev.file, checked: canProcess(ev.file) });
          $("scanBtn").textContent = `扫描中 ${ev.index}/${ev.total}`;
          renderScan();
        } else if (ev.type === "error") {
          throw new Error(ev.error || "扫描失败");
        }
      }
    }
  } catch (err) {
    if (err.name !== "AbortError") toast(err.message);
  } finally {
    if (state.scanAbort === ac) {
      state.scanAbort = null;
      $("scanBtn").disabled = false;
      $("scanBtn").textContent = "扫描字幕轨";
      if (!state.scan.length) $("scanEmpty").textContent = "先选择目录或文件，再扫描字幕轨。";
    }
  }
}

function collectOverrides() {
  const overrides = {};
  state.scan.forEach((file, idx) => {
    if (!file.checked || !canProcess(file)) return;
    const pEl = $("scanTable").querySelector(`[data-primary="${idx}"]`);
    const sEl = $("scanTable").querySelector(`[data-secondary="${idx}"]`);
    if (!pEl || !sEl) return;
    const p = Number(pEl.value);
    const s = Number(sEl.value);
    overrides[file.path] = { primary: p, secondary: s };
  });
  return overrides;
}

async function startJob() {
  const files = selectedScanFiles().map((f) => f.path);
  if (!files.length) {
    toast("请先勾选要处理的文件");
    return;
  }
  const snap = await api("/api/jobs", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      files,
      primaryLang: $("primaryLang").value,
      secondaryLang: $("secondaryLang").value,
      skipExisting: $("skipExisting").checked,
      overrides: collectOverrides(),
      style: currentStyle(),
    }),
  });
  state.jobId = snap.id;
  $("cancelBtn").disabled = false;
  renderJob(snap);
}

function renderJob(job) {
  if (!job) {
    $("jobBox").className = "empty";
    $("jobBox").textContent = "还没有任务。";
    return;
  }
  $("jobBox").className = "";
  const files = job.files.map((f) => {
    const pct = Math.round((f.progress || 0) * 100);
    return `<div class="job-file">
      <div class="job-head"><strong>${f.path.split("/").pop()}</strong><span>${f.message || f.status} ${pct}%</span></div>
      <div class="progress"><span style="width:${pct}%"></span></div>
      <div class="muted">${f.output || f.error || f.path}</div>
    </div>`;
  }).join("");
  $("jobBox").innerHTML = `<div class="job-file"><div class="job-head"><strong>${job.message}</strong><span>${job.done}/${job.total}</span></div></div>${files}`;
  if (["done", "error", "cancelled"].includes(job.status)) $("cancelBtn").disabled = true;
}

function listenJobs() {
  const es = new EventSource("/api/jobs/events");
  es.onmessage = (ev) => {
    const job = JSON.parse(ev.data);
    document.dispatchEvent(new CustomEvent("jobupdate", { detail: job }));
    if (job.kind) return;
    if (!state.jobId || job.id === state.jobId) {
      state.jobId = job.id;
      renderJob(job);
    }
  };
}

$("upBtn").onclick = () => state.parent && browse(state.parent);
$("goBtn").onclick = () => browse($("pathInput").value);
$("pathInput").onkeydown = (e) => { if (e.key === "Enter") browse($("pathInput").value); };
$("scanBtn").onclick = scan;
$("startBtn").onclick = () => startJob().catch((err) => toast(err.message));
$("cancelBtn").onclick = async () => {
  if (!state.jobId) return;
  $("cancelBtn").disabled = true;
  try {
    await api(`/api/jobs/${state.jobId}/cancel`, { method: "POST" });
  } catch (err) {
    $("cancelBtn").disabled = false;
    toast(err.message);
  }
};
$("selectAllVideos").onchange = () => {
  state.entries.filter((e) => e.video).forEach((e) => {
    if ($("selectAllVideos").checked) state.picked.add(e.path);
    else state.picked.delete(e.path);
  });
  renderBrowser();
  clearScan();
};
$("primaryLang").onchange = clearScan;
$("secondaryLang").onchange = clearScan;
$("selectAllScan").onchange = () => {
  state.scan.forEach((file) => {
    if (canProcess(file)) file.checked = $("selectAllScan").checked;
  });
  renderScan();
};

function fillOnlineConfig(cfg) {
  $("enableAssrt").checked = cfg.enableAssrt !== false;
  $("enableOpensubtitles").checked = cfg.enableOpensubtitles !== false;
  $("enableSubdl").checked = cfg.enableSubdl !== false;
  $("enableShooter").checked = cfg.enableShooter !== false;
  $("assrtToken").value = cfg.assrtToken || "";
  $("opensubtitlesKey").value = cfg.opensubtitlesKey || "";
  $("opensubtitlesUser").value = cfg.opensubtitlesUser || "";
  $("opensubtitlesPassword").value = cfg.opensubtitlesPassword || "";
  $("subdlKey").value = cfg.subdlKey || "";
  const bits = [];
  bits.push(cfg.hasAssrt ? "Assrt 已配置" : "Assrt 未配置");
  bits.push(cfg.hasOpensubtitles ? "OpenSubtitles 已配置" : "OpenSubtitles 未配置");
  bits.push(cfg.hasSubdl ? "SubDL 已配置" : "SubDL 未配置");
  $("onlineCfgStatus").textContent = bits.join(" · ");
  document.querySelectorAll(".provider-card").forEach((card) => {
    const title = card.querySelector("h2")?.textContent || "";
    card.classList.toggle("ready",
      (title === "Assrt" && cfg.hasAssrt) ||
      (title === "OpenSubtitles" && cfg.hasOpensubtitles) ||
      (title === "SubDL" && cfg.hasSubdl) ||
      title === "射手"
    );
  });
}

async function loadOnlineConfig() {
  fillOnlineConfig(await api("/api/online/config"));
}

async function saveOnlineConfig() {
  const cfg = await api("/api/online/config", {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      enableAssrt: $("enableAssrt").checked,
      enableOpensubtitles: $("enableOpensubtitles").checked,
      enableSubdl: $("enableSubdl").checked,
      enableShooter: $("enableShooter").checked,
      assrtToken: $("assrtToken").value,
      opensubtitlesKey: $("opensubtitlesKey").value,
      opensubtitlesUser: $("opensubtitlesUser").value,
      opensubtitlesPassword: $("opensubtitlesPassword").value,
      subdlKey: $("subdlKey").value,
    }),
  });
  fillOnlineConfig(cfg);
  $("onlineCfgStatus").textContent += " · 已保存";
}

function escapeHtml(s) {
  return String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));
}

function providerLabel(p) {
  return { assrt: "Assrt", opensubtitles: "OpenSubtitles", subdl: "SubDL", shooter: "射手" }[p] || p;
}

function videoStem(file) {
  return (file?.name || "").replace(/\.[^.]+$/, "");
}

function textTracks(file) {
  return (file?.tracks || []).filter((t) => t.text);
}

function packKind(item) {
  const text = `${item.release || ""} ${item.title || ""}`;
  if (/S\d{1,2}\s*-\s*S\d{1,2}|全\s*\d+\s*季|合集/i.test(text)) return "多季合集";
  if (/E\d{1,3}\s*-\s*E?\d{1,3}|第\s*\d+\s*-\s*\d+\s*集|全\s*\d+\s*集|S\d{1,2}(?![\dE])|S\d{1,2}E(?!\d)/i.test(text)) return "整季/多集";
  return "";
}

function defaultSuffix(meta) {
  const p = $("primaryLang").value;
  const s = $("secondaryLang").value;
  switch (meta.lang) {
    case "bilingual": return `${p}-${s}`;
    case "bilingual-tw": return p === "eng" ? "eng-cht" : `cht-${s}`;
    case "zh": return p === "eng" ? s : p;
    case "zh-tw": return "cht";
    case "en": return "eng";
    default: {
      const codes = { ja: "jpn", ko: "kor", fr: "fra", de: "deu", es: "spa", ru: "rus", pt: "por", it: "ita", zh: "chs", "zh-tw": "cht", en: "eng" };
      const lang = meta.lang || "";
      if (lang.startsWith("bi:")) return lang.slice(3).split("+").map((x) => codes[x] || x).join("-");
      return codes[lang] || p;
    }
  }
}

function resetSlot(kind) {
  const file = state.onlineFile;
  const hasText = textTracks(file).length > 0;
  if (kind === "primary") {
    state.slots.primary = { kind: hasText ? "embedded" : "online", track: hasText ? suggestedTrack(file, "primary") : null, online: null };
  } else {
    state.slots.secondary = { kind: "online", track: hasText ? suggestedTrack(file, "secondary") : null, online: null };
  }
}

function suggestedTrack(file, kind) {
  const tracks = textTracks(file);
  const idx = state.scan.indexOf(file);
  const el = idx >= 0 ? $("scanTable").querySelector(`[data-${kind}="${idx}"]`) : null;
  const picked = el ? Number(el.value) : NaN;
  if (tracks.some((t) => t.number === picked)) return picked;
  const sug = file.suggest && file.suggest[kind];
  if (sug && tracks.some((t) => t.number === sug.number)) return sug.number;
  return tracks[0]?.number ?? null;
}

function openOnline(idx) {
  const file = state.scan[idx];
  if (!file || !canOnline(file)) return;
  state.onlineFile = file;
  state.onlineItems = [];
  state.onlineFiles = {};
  state.slots = {};
  resetSlot("primary");
  resetSlot("secondary");
  $("onlineFileHint").textContent = file.name;
  $("onlineFileHint").title = file.name;
  $("onlineQuery").value = videoStem(file);
  $("onlineSummary").classList.add("hidden");
  $("onlineResults").innerHTML = `<div class="empty">点「搜索」查找字幕。找到合适的双语字幕可以直接保存；只有单语时，再到下方合并。</div>`;
  $("onlinePrimaryOffset").value = 0;
  $("onlineSecondaryOffset").value = 0;
  renderSlots();
  openOnlineDrawer();
  searchOnline();
}

function providerStatus(result) {
  const counts = {};
  (result.items || []).forEach((it) => { counts[it.provider] = (counts[it.provider] || 0) + 1; });
  const chips = [];
  Object.entries(counts).forEach(([p, n]) => chips.push(`<span class="chip ok">${providerLabel(p)} ${n} 条</span>`));
  (result.warnings || []).forEach((w) => {
    const [name, ...rest] = w.split(/[：:]/);
    const msg = rest.join("：").trim();
    const short = /未配置/.test(msg) ? "未配置" : /未匹配/.test(msg) ? "无匹配" : "失败";
    chips.push(`<span class="chip muted-chip" title="${escapeHtml(w)}">${escapeHtml(name.trim())} ${short}</span>`);
  });
  return chips.join("");
}

function renderOnlineResults(result) {
  state.onlineItems = result.items || [];
  state.onlineQuery = result.query || {};
  const q = state.onlineQuery;
  const bits = [];
  if (q.query) bits.push(`<span class="chip query">${escapeHtml(q.query)}</span>`);
  if (q.episode) bits.push(`<span class="chip">S${String(q.season || 1).padStart(2, "0")}E${String(q.episode).padStart(2, "0")}</span>`);
  else if (q.year) bits.push(`<span class="chip">${q.year}</span>`);
  $("onlineSummary").innerHTML = bits.join("") + providerStatus(result);
  $("onlineSummary").classList.remove("hidden");

  if (!state.onlineItems.length) {
    $("onlineResults").innerHTML = `<div class="empty">没有搜到字幕。可以把搜索词改短一些（只留片名和 S01E02）再试；射手只按文件哈希匹配。</div>`;
    return;
  }
  $("onlineResults").innerHTML = state.onlineItems.map((item, idx) => {
    const chips = [];
    if (item.hashMatch) chips.push(`<span class="chip ok">哈希匹配</span>`);
    if (item.bilingual) chips.push(`<span class="chip ok">双语</span>`);
    if (item.language) chips.push(`<span class="chip">${escapeHtml(item.language)}</span>`);
    if (item.format) chips.push(`<span class="chip">${escapeHtml(item.format)}</span>`);
    const pack = packKind(item);
    if (pack) chips.push(`<span class="chip warn">${pack}</span>`);
    if (item.downloads) chips.push(`<span class="chip muted-chip">下载 ${item.downloads}</span>`);
    if (item.note) chips.push(`<span class="chip">${escapeHtml(item.note)}</span>`);
    return `<article class="result-card" data-idx="${idx}">
      <button class="result-head" data-toggle="${idx}">
        <span class="prov prov-${item.provider}">${providerLabel(item.provider)}</span>
        <span class="result-main">
          <span class="result-title">${escapeHtml(item.title || item.release || item.id)}</span>
          ${item.release && item.release !== item.title ? `<span class="result-release">${escapeHtml(item.release)}</span>` : ""}
          <span class="chips">${chips.join("")}</span>
        </span>
        <span class="chev">›</span>
      </button>
      <div class="result-files hidden" id="files-${idx}"></div>
    </article>`;
  }).join("");
  $("onlineResults").querySelectorAll("[data-toggle]").forEach((el) => {
    el.onclick = () => toggleResult(Number(el.dataset.toggle));
  });
  toggleResult(0);
}

async function searchOnline() {
  if (!state.onlineFile) {
    toast("请先选择一个视频");
    return;
  }
  $("onlineSearchBtn").disabled = true;
  $("onlineSearchBtn").textContent = "搜索中...";
  $("onlineResults").innerHTML = `<div class="empty">正在搜索各字幕源…</div>`;
  try {
    const result = await api("/api/online/search", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        text: $("onlineQuery").value,
        videoPath: state.onlineFile.path,
        fileName: state.onlineFile.name,
        languages: `${$("primaryLang").value},${$("secondaryLang").value}`,
      }),
    });
    renderOnlineResults(result);
  } catch (err) {
    $("onlineResults").innerHTML = `<div class="empty">${escapeHtml(err.message)}</div>`;
  } finally {
    $("onlineSearchBtn").disabled = false;
    $("onlineSearchBtn").textContent = "搜索";
  }
}

async function loadFiles(idx) {
  const item = state.onlineItems[idx];
  const key = `${item.provider}:${item.id}`;
  if (state.onlineFiles[key]) return state.onlineFiles[key];
  const data = await api("/api/online/preview", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ provider: item.provider, id: item.id, videoPath: state.onlineFile.path }),
  });
  state.onlineFiles[key] = data.files || [];
  return state.onlineFiles[key];
}

async function toggleResult(idx) {
  const card = $("onlineResults").querySelector(`.result-card[data-idx="${idx}"]`);
  const box = $(`files-${idx}`);
  if (!card || !box) return;
  if (card.classList.contains("open")) {
    card.classList.remove("open");
    box.classList.add("hidden");
    return;
  }
  card.classList.add("open");
  box.classList.remove("hidden");
  if (box.dataset.loaded) return;
  box.innerHTML = `<div class="files-loading">正在下载并解压字幕包…</div>`;
  try {
    const files = await loadFiles(idx);
    box.dataset.loaded = "1";
    renderFiles(idx, files, false);
  } catch (err) {
    box.innerHTML = `<div class="files-error">${escapeHtml(err.message)}</div>`;
  }
}

function fileRow(idx, meta, fi) {
  const chips = [];
  if (meta.match === "episode") chips.push(`<span class="chip ok">当前集</span>`);
  else if (meta.episode) chips.push(`<span class="chip muted-chip">S${String(meta.season || 0).padStart(2, "0")}E${String(meta.episode).padStart(2, "0")}</span>`);
  if (meta.langLabel) chips.push(`<span class="chip ${/^(bilingual|bi:)/.test(meta.lang || "") ? "ok" : ""}">${meta.langLabel}</span>`);
  if (meta.format) chips.push(`<span class="chip">${meta.format.toUpperCase()}</span>`);
  if (meta.cues) chips.push(`<span class="chip muted-chip">${meta.cues} 条</span>`);
  const sample = (meta.sample || []).map((s) => `<div>${escapeHtml(s)}</div>`).join("");
  const ext = meta.format === "txt" || !meta.format ? "srt" : meta.format;
  return `<div class="file-row ${meta.match === "episode" ? "match" : ""}" data-file="${fi}">
    <div class="file-info">
      <div class="file-name" title="${escapeHtml(meta.name)}">${escapeHtml(meta.name)}</div>
      <div class="chips">${chips.join("")}</div>
      ${sample ? `<div class="file-sample">${sample}</div>` : ""}
    </div>
    <div class="file-ops">
      <button class="primary sm" data-save>保存到视频旁</button>
      <button class="sm" data-use="primary">设为主字幕</button>
      <button class="sm" data-use="secondary">设为副字幕</button>
    </div>
    <div class="save-confirm hidden">
      <span class="save-label">保存为</span>
      <span class="save-name"><span class="stem" title="${escapeHtml(videoStem(state.onlineFile))}">${escapeHtml(videoStem(state.onlineFile))}</span>.<input class="suffix" value="${escapeHtml(defaultSuffix(meta))}" spellcheck="false" />.${escapeHtml(ext)}</span>
      <button class="primary sm" data-confirm>保存</button>
      <button class="sm" data-cancel>取消</button>
    </div>
  </div>`;
}

function renderFiles(idx, files, showAll) {
  const box = $(`files-${idx}`);
  if (!files.length) {
    box.innerHTML = `<div class="files-error">包里没有可用的文本字幕</div>`;
    return;
  }
  const matches = files.filter((f) => f.match === "episode");
  const tv = !!state.onlineQuery?.episode;
  let visible = files;
  let note = "";
  if (tv && matches.length && !showAll) {
    visible = matches;
  } else if (tv && !matches.length) {
    note = `<div class="files-note">包里没有识别到当前这一集，请按文件名手动挑选。</div>`;
  }
  const hidden = files.length - visible.length;
  box.innerHTML = note +
    visible.map((meta) => fileRow(idx, meta, files.indexOf(meta))).join("") +
    (hidden > 0 ? `<button class="ghost more-files" data-more>显示包内其余 ${hidden} 个文件</button>` : "") +
    (showAll && matches.length && files.length > matches.length ? `<button class="ghost more-files" data-less>只看当前集</button>` : "");
  box.querySelectorAll(".file-row").forEach((row) => bindFileRow(idx, files[Number(row.dataset.file)], row));
  box.querySelector("[data-more]")?.addEventListener("click", () => renderFiles(idx, files, true));
  box.querySelector("[data-less]")?.addEventListener("click", () => renderFiles(idx, files, false));
}

function bindFileRow(idx, meta, row) {
  const item = state.onlineItems[idx];
  const confirm = row.querySelector(".save-confirm");
  const saveBtn = row.querySelector("[data-confirm]");
  row.querySelector("[data-save]").onclick = () => {
    confirm.classList.remove("hidden");
    row.querySelector(".suffix").focus();
  };
  row.querySelector("[data-cancel]").onclick = () => {
    confirm.classList.add("hidden");
    saveBtn.textContent = "保存";
    delete saveBtn.dataset.overwrite;
  };
  row.querySelector(".suffix").oninput = () => {
    saveBtn.textContent = "保存";
    delete saveBtn.dataset.overwrite;
  };
  saveBtn.onclick = () => saveFile(item, meta, row);
  row.querySelectorAll("[data-use]").forEach((btn) => {
    btn.onclick = () => useOnline(btn.dataset.use, item, meta);
  });
}

async function saveFile(item, meta, row) {
  const btn = row.querySelector("[data-confirm]");
  const overwrite = btn.dataset.overwrite === "1";
  btn.disabled = true;
  try {
    const res = await fetch("/api/online/save", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        provider: item.provider,
        id: item.id,
        file: meta.name,
        videoPath: state.onlineFile.path,
        suffix: row.querySelector(".suffix").value,
        overwrite,
      }),
    });
    const data = await res.json();
    if (res.status === 409 && data.exists) {
      btn.dataset.overwrite = "1";
      btn.textContent = "覆盖保存";
      toast(`${data.name} 已存在，再点一次覆盖`);
      return;
    }
    if (!res.ok) throw new Error(data.error || "保存失败");
    row.querySelector(".save-confirm").classList.add("hidden");
    row.classList.add("saved");
    row.querySelector("[data-save]").textContent = "已保存 ✓";
    toast(`已保存：${data.name}`);
  } catch (err) {
    toast(err.message);
  } finally {
    btn.disabled = false;
  }
}

function useOnline(slot, item, meta) {
  state.slots[slot] = { ...state.slots[slot], kind: "online", online: { provider: item.provider, id: item.id, file: meta.name, label: providerLabel(item.provider), meta } };
  renderSlots();
  toast(slot === "primary" ? "已设为主字幕" : "已设为副字幕");
  document.querySelector(".merge-box")?.scrollIntoView({ behavior: "smooth", block: "nearest" });
}

function slotBody(slot) {
  const s = state.slots[slot];
  const file = state.onlineFile;
  if (s.kind === "none") return `<div class="slot-empty">只导出主字幕，不合并副字幕。</div>`;
  if (s.kind === "embedded") {
    const tracks = textTracks(file);
    if (!tracks.length) return `<div class="slot-empty">这个视频没有内封文本字幕。</div>`;
    return `<select data-track="${slot}">${tracks.map((t) => `<option value="${t.number}" ${t.number === s.track ? "selected" : ""}>${escapeHtml(trackLabel(t))}</option>`).join("")}</select>`;
  }
  if (!s.online) return `<div class="slot-empty">在上方字幕文件上点「设为${slot === "primary" ? "主" : "副"}字幕」</div>`;
  const m = s.online.meta || {};
  return `<div class="slot-pick">
    <div>
      <div class="file-name" title="${escapeHtml(s.online.file)}">${escapeHtml(s.online.file)}</div>
      <div class="chips"><span class="chip">${escapeHtml(s.online.label)}</span>${m.langLabel ? `<span class="chip">${m.langLabel}</span>` : ""}</div>
    </div>
    <button class="ghost sm" data-clear="${slot}">移除</button>
  </div>`;
}

function slotReady(slot) {
  const s = state.slots[slot];
  if (!s) return false;
  if (s.kind === "none") return slot === "secondary";
  if (s.kind === "embedded") return s.track != null;
  return !!s.online;
}

function renderSlots() {
  if (!state.onlineFile) return;
  ["primary", "secondary"].forEach((slot) => {
    const s = state.slots[slot];
    document.querySelectorAll(`.seg[data-slot="${slot}"] button`).forEach((b) => {
      b.classList.toggle("active", b.dataset.kind === s.kind);
      b.disabled = b.dataset.kind === "embedded" && !textTracks(state.onlineFile).length;
    });
    $(`${slot}Slot`).innerHTML = slotBody(slot);
  });
  document.querySelectorAll("[data-track]").forEach((sel) => {
    sel.onchange = () => { state.slots[sel.dataset.track].track = Number(sel.value); };
  });
  document.querySelectorAll("[data-clear]").forEach((btn) => {
    btn.onclick = () => { state.slots[btn.dataset.clear].online = null; renderSlots(); };
  });
  const ready = slotReady("primary") && slotReady("secondary");
  $("onlineMergeBtn").disabled = !ready;
  $("mergeHint").textContent = ready
    ? (state.slots.secondary.kind === "none" ? "将只导出主字幕" : "将按页面上的输出样式生成双语字幕")
    : "先选好主字幕和副字幕";
}

function buildPick(slot) {
  const s = state.slots[slot];
  const offsetMs = Number(slot === "primary" ? $("onlinePrimaryOffset").value : $("onlineSecondaryOffset").value) || 0;
  if (s.kind === "none") return { kind: "none", offsetMs };
  if (s.kind === "embedded") return { kind: "embedded", track: s.track, offsetMs };
  if (!s.online) throw new Error(slot === "primary" ? "请选择主字幕" : "请选择副字幕");
  return { kind: "online", provider: s.online.provider, id: s.online.id, file: s.online.file, offsetMs };
}

async function mergeOnline() {
  if (!state.onlineFile) {
    toast("请先选择一个视频");
    return;
  }
  try {
    const snap = await api("/api/jobs", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        files: [state.onlineFile.path],
        primaryLang: $("primaryLang").value,
        secondaryLang: $("secondaryLang").value,
        skipExisting: false,
        style: currentStyle(),
        online: {
          primary: buildPick("primary"),
          secondary: buildPick("secondary"),
        },
      }),
    });
    state.jobId = snap.id;
    $("cancelBtn").disabled = false;
    renderJob(snap);
    toast("已开始合并，进度见「处理进度」");
    closeOnline();
  } catch (err) {
    toast(err.message);
  }
}

$("saveOnlineCfg").onclick = () => saveOnlineConfig().then(() => toast("字幕源配置已保存")).catch((err) => toast(err.message));
$("onlineSearchBtn").onclick = searchOnline;
$("onlineQuery").onkeydown = (e) => { if (e.key === "Enter") searchOnline(); };
$("onlineMergeBtn").onclick = mergeOnline;
document.querySelectorAll(".seg button").forEach((btn) => {
  btn.onclick = () => {
    const slot = btn.closest(".seg").dataset.slot;
    const s = state.slots[slot];
    s.kind = btn.dataset.kind;
    if (s.kind === "embedded" && s.track == null) s.track = suggestedTrack(state.onlineFile, slot);
    renderSlots();
  };
});

document.querySelectorAll(".nav-btn").forEach((btn) => {
  btn.onclick = () => showPage(btn.dataset.page);
});
document.querySelectorAll("#setSubNav [data-set]").forEach((btn) => {
  btn.onclick = () => showPage(`settings/${btn.dataset.set}`);
});
$("closeOnlineBtn").onclick = closeOnline;
$("onlineMask").onclick = closeOnline;

bindStyleControls();
loadOnlineConfig().catch((err) => { $("onlineCfgStatus").textContent = err.message; });
loadRoots().then(listenJobs).catch((err) => toast(err.message));
