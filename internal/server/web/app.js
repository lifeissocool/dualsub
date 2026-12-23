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
};

const $ = (id) => document.getElementById(id);

function toast(message) {
  const el = $("toast");
  el.textContent = message;
  el.classList.remove("hidden");
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => el.classList.add("hidden"), 2800);
}

function showPage(name) {
  document.querySelectorAll(".nav-btn").forEach((btn) => {
    btn.classList.toggle("active", btn.dataset.page === name);
  });
  $("page-work").classList.toggle("hidden", name !== "work");
  $("page-settings").classList.toggle("hidden", name !== "settings");
  if (name !== "work") closeOnline();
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
    const kind = f.video ? "视频" : "字幕";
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
}

function saveStyle() {
  localStorage.setItem(styleKey, JSON.stringify(currentStyle()));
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
  try {
    applyStyleToForm(JSON.parse(localStorage.getItem(styleKey) || "null"));
  } catch (_) {}
  ["styleFormat", "styleOrder", "styleColorEnabled", "stylePrimaryColor", "styleSecondaryColor", "styleFontSize", "stylePrimaryBold", "styleSecondaryBold", "styleOutline"].forEach((id) => {
    $(id).addEventListener("input", () => {
      saveStyle();
      renderStylePreview();
      if (id === "styleFormat") clearScan();
    });
    $(id).addEventListener("change", () => {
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
    const onlineBtn = canOnline(file) ? `<button class="linkish" data-online="${idx}">在线字幕</button>` : "";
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

function trackOptions(file) {
  return (file.tracks || []).filter((t) => t.text).map((t) => `<option value="embedded:${t.number}">内封 #${t.number} ${t.language} ${t.codec} ${t.name || ""}</option>`).join("");
}

function resultOptions() {
  return state.onlineItems.map((item, idx) => `<option value="online:${idx}">[${item.provider}] ${item.language || ""} ${item.release || item.title || item.id}</option>`).join("");
}

function refreshOnlinePicks() {
  const file = state.onlineFile;
  if (!file) return;
  const tracks = trackOptions(file);
  const results = resultOptions();
  const primaryKind = $("onlinePrimaryKind").value;
  const secondaryKind = $("onlineSecondaryKind").value;
  $("onlinePrimaryPick").innerHTML = primaryKind === "online" ? (results || `<option value="">请先搜索并选择字幕</option>`) : (tracks || `<option value="">没有可用内封字幕</option>`);
  if (secondaryKind === "none") {
    $("onlineSecondaryPick").innerHTML = `<option value="">不合并</option>`;
  } else if (secondaryKind === "online") {
    $("onlineSecondaryPick").innerHTML = results || `<option value="">请先搜索并选择字幕</option>`;
  } else {
    $("onlineSecondaryPick").innerHTML = tracks || `<option value="">没有可用内封字幕</option>`;
  }
  $("onlineMergeBtn").disabled = false;
}

function openOnline(idx) {
  const file = state.scan[idx];
  if (!file || !canOnline(file)) return;
  state.onlineFile = file;
  state.onlineItems = [];
  state.onlineFiles = {};
  $("onlineFileHint").textContent = file.name;
  $("onlineQuery").value = file.name.replace(/\.[^.]+$/, "");
  $("onlineParsed").textContent = "";
  $("onlineWarnings").textContent = "";
  $("onlineResults").classList.add("hidden");
  $("onlineResults").innerHTML = "";
  const hasText = (file.tracks || []).some((t) => t.text);
  $("onlinePrimaryKind").value = hasText ? "embedded" : "online";
  $("onlineSecondaryKind").value = hasText ? "online" : "online";
  $("onlinePrimaryFile").innerHTML = `<option value="">自动选择</option>`;
  $("onlineSecondaryFile").innerHTML = `<option value="">自动选择</option>`;
  refreshOnlinePicks();
  openOnlineDrawer();
}

function providerLabel(p) {
  return { assrt: "Assrt", opensubtitles: "OpenSubtitles", subdl: "SubDL", shooter: "射手" }[p] || p;
}

function renderOnlineResults(result) {
  state.onlineItems = result.items || [];
  const parsed = result.query || {};
  const bits = [];
  if (parsed.query) bits.push(`搜索词：${parsed.query}`);
  if (parsed.year) bits.push(`年份 ${parsed.year}`);
  if (parsed.season || parsed.episode) bits.push(`S${parsed.season || "?"}E${parsed.episode || "?"}`);
  $("onlineParsed").textContent = bits.join(" · ");
  $("onlineWarnings").textContent = (result.warnings || []).join("；");
  if (!state.onlineItems.length) {
    $("onlineResults").classList.remove("hidden");
    $("onlineResults").innerHTML = `<div class="empty">没有搜到字幕。射手只按文件哈希精确匹配；片名搜索需要先配置 Assrt、OpenSubtitles 或 SubDL。</div>`;
    refreshOnlinePicks();
    return;
  }
  const rows = state.onlineItems.map((item, idx) => {
    const tags = [];
    if (item.hashMatch) tags.push(`<span class="tag ok">哈希匹配</span>`);
    if (item.bilingual) tags.push(`<span class="tag ok">双语</span>`);
    if (item.note) tags.push(`<span class="tag">${item.note}</span>`);
    return `<tr class="online-result" data-result="${idx}">
      <td>${providerLabel(item.provider)}</td>
      <td>${item.title || "-"}<div class="muted">${item.release || ""}</div></td>
      <td>${item.language || "-"}</td>
      <td>${item.downloads || 0}</td>
      <td>${tags.join(" ")}</td>
    </tr>`;
  }).join("");
  $("onlineResults").classList.remove("hidden");
  $("onlineResults").innerHTML = `<table><thead><tr><th>来源</th><th>字幕</th><th>语言</th><th>下载</th><th>标记</th></tr></thead><tbody>${rows}</tbody></table>`;
  $("onlineResults").querySelectorAll("[data-result]").forEach((el) => {
    el.onclick = () => {
      $("onlinePrimaryKind").value = "online";
      refreshOnlinePicks();
      $("onlinePrimaryPick").value = `online:${el.dataset.result}`;
      previewOnlineFile("primary");
      $("onlineResults").querySelectorAll(".online-result").forEach((row) => row.classList.remove("active"));
      el.classList.add("active");
    };
  });
  refreshOnlinePicks();
}

async function searchOnline() {
  if (!state.onlineFile) {
    toast("请先选择一个视频");
    return;
  }
  $("onlineSearchBtn").disabled = true;
  $("onlineSearchBtn").textContent = "搜索中...";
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
    toast(err.message);
  } finally {
    $("onlineSearchBtn").disabled = false;
    $("onlineSearchBtn").textContent = "搜索字幕";
  }
}

function selectedOnlineItem(kind) {
  const pick = kind === "primary" ? $("onlinePrimaryPick").value : $("onlineSecondaryPick").value;
  if (!pick.startsWith("online:")) return null;
  return state.onlineItems[Number(pick.slice(7))] || null;
}

async function previewOnlineFile(kind) {
  const item = selectedOnlineItem(kind);
  const select = kind === "primary" ? $("onlinePrimaryFile") : $("onlineSecondaryFile");
  const keep = select.value;
  select.innerHTML = `<option value="">自动选择</option>`;
  if (!item) return;
  try {
    const data = await api("/api/online/preview", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ provider: item.provider, id: item.id }),
    });
    const files = data.files || [];
    state.onlineFiles[`${item.provider}:${item.id}`] = files;
    select.innerHTML = `<option value="">自动选择</option>` + files.map((name) => `<option value="${name}">${name}</option>`).join("");
    if (keep && files.includes(keep)) select.value = keep;
    else if (files.length > 1) select.value = files.find((n) => n.toLowerCase().endsWith(".srt")) || files[0];
  } catch (err) {
    select.innerHTML = `<option value="">${err.message}</option>`;
  }
}

function buildPick(kind) {
  const source = kind === "primary" ? $("onlinePrimaryKind").value : $("onlineSecondaryKind").value;
  const offset = Number(kind === "primary" ? $("onlinePrimaryOffset").value : $("onlineSecondaryOffset").value) || 0;
  if (kind === "secondary" && source === "none") return { kind: "none", offsetMs: offset };
  const pick = kind === "primary" ? $("onlinePrimaryPick").value : $("onlineSecondaryPick").value;
  if (source === "embedded") {
    const track = Number(String(pick).replace("embedded:", ""));
    return { kind: "embedded", track, offsetMs: offset };
  }
  const item = selectedOnlineItem(kind);
  if (!item) throw new Error(kind === "primary" ? "请选择主字幕" : "请选择副字幕");
  const file = kind === "primary" ? $("onlinePrimaryFile").value : $("onlineSecondaryFile").value;
  return { kind: "online", provider: item.provider, id: item.id, file, offsetMs: offset };
}

async function mergeOnline() {
  if (!state.onlineFile) {
    toast("请先选择一个视频");
    return;
  }
  try {
    if ($("onlinePrimaryKind").value === "online") await previewOnlineFile("primary");
    if ($("onlineSecondaryKind").value === "online") await previewOnlineFile("secondary");
    const snap = await api("/api/jobs", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        files: [state.onlineFile.path],
        primaryLang: $("primaryLang").value,
        secondaryLang: $("secondaryLang").value,
        skipExisting: $("skipExisting").checked,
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
    toast("已开始下载并合并");
  } catch (err) {
    toast(err.message);
  }
}

$("saveOnlineCfg").onclick = () => saveOnlineConfig().then(() => toast("字幕源配置已保存")).catch((err) => toast(err.message));
$("onlineSearchBtn").onclick = searchOnline;
$("onlineMergeBtn").onclick = mergeOnline;
$("onlinePrimaryKind").onchange = () => { refreshOnlinePicks(); if ($("onlinePrimaryKind").value === "online") previewOnlineFile("primary"); };
$("onlineSecondaryKind").onchange = () => { refreshOnlinePicks(); if ($("onlineSecondaryKind").value === "online") previewOnlineFile("secondary"); };
$("onlinePrimaryPick").onchange = () => { if ($("onlinePrimaryKind").value === "online") previewOnlineFile("primary"); };
$("onlineSecondaryPick").onchange = () => { if ($("onlineSecondaryKind").value === "online") previewOnlineFile("secondary"); };

document.querySelectorAll(".nav-btn").forEach((btn) => {
  btn.onclick = () => showPage(btn.dataset.page);
});
$("toggleStyleBtn").onclick = () => $("stylePanel").classList.toggle("hidden");
$("closeOnlineBtn").onclick = closeOnline;
$("onlineMask").onclick = closeOnline;

bindStyleControls();
loadOnlineConfig().catch((err) => { $("onlineCfgStatus").textContent = err.message; });
loadRoots().then(listenJobs).catch((err) => toast(err.message));
