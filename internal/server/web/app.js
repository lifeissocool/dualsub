const state = {
  path: "",
  parent: "",
  entries: [],
  picked: new Set(),
  scan: [],
  jobId: "",
  scanAbort: null,
};

const $ = (id) => document.getElementById(id);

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
  return !file.error && !(file.suggest && file.suggest.alreadyDual);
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
      return `<tr><td class="pick"><input type="checkbox" data-scan="${idx}" ${disabled} /></td><td>${file.name}</td><td colspan="3"><span class="tag warn">${file.error}</span></td></tr>`;
    }
    const tracks = file.tracks || [];
    const options = tracks.map((t) => `<option value="${t.number}">${trackLabel(t)}</option>`).join("");
    const dual = file.suggest && file.suggest.alreadyDual ? `<span class="tag ok">已有双语字幕</span>` : "";
    const existed = file.hasOutput ? `<span class="tag">已有输出</span>` : "";
    return `<tr>
      <td class="pick"><input type="checkbox" data-scan="${idx}" ${checked} ${disabled} /></td>
      <td>${file.name}<div class="muted">${formatSize(file.size)} · ${formatDuration(file.duration)}</div>${dual} ${existed}</td>
      <td><select data-primary="${idx}">${options}</select></td>
      <td><select data-secondary="${idx}"><option value="-1">不合并，仅导出主轨</option>${options}</select></td>
      <td class="muted">${(file.suggest && file.suggest.reason) || ""}</td>
    </tr>`;
  }).join("");
  $("scanTable").innerHTML = `<table><thead><tr><th class="pick"></th><th>文件</th><th>主字幕</th><th>副字幕</th><th>说明</th></tr></thead><tbody>${rows}</tbody></table>`;
  state.scan.forEach((file, idx) => {
    if (file.error) return;
    const p = $("scanTable").querySelector(`[data-primary="${idx}"]`);
    const s = $("scanTable").querySelector(`[data-secondary="${idx}"]`);
    if (file.suggest && file.suggest.primary) p.value = String(file.suggest.primary.number);
    s.value = !file.suggest || file.suggest.alreadyDual || !file.suggest.secondary ? "-1" : String(file.suggest.secondary.number);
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
    if (err.name !== "AbortError") alert(err.message);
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
    const p = Number($("scanTable").querySelector(`[data-primary="${idx}"]`).value);
    const s = Number($("scanTable").querySelector(`[data-secondary="${idx}"]`).value);
    overrides[file.path] = { primary: p, secondary: s };
  });
  return overrides;
}

async function startJob() {
  const files = selectedScanFiles().map((f) => f.path);
  if (!files.length) {
    alert("请先勾选要处理的文件");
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
$("startBtn").onclick = () => startJob().catch((err) => alert(err.message));
$("cancelBtn").onclick = async () => {
  if (!state.jobId) return;
  $("cancelBtn").disabled = true;
  try {
    await api(`/api/jobs/${state.jobId}/cancel`, { method: "POST" });
  } catch (err) {
    $("cancelBtn").disabled = false;
    alert(err.message);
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

bindStyleControls();
loadRoots().then(listenJobs).catch((err) => alert(err.message));
