const state = {
  path: "",
  parent: "",
  entries: [],
  picked: new Set(),
  scan: [],
  jobId: "",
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

async function browse(path) {
  const data = await api(`/api/browse?path=${encodeURIComponent(path || "")}`);
  state.path = data.path;
  state.parent = data.parent;
  state.entries = data.entries || [];
  $("pathInput").value = data.path;
  renderBrowser();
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

function trackLabel(t) {
  const name = t.name || "未命名";
  return `#${t.number} ${t.language} ${t.codec} ${name}`;
}

function renderScan() {
  if (!state.scan.length) {
    $("scanEmpty").classList.remove("hidden");
    $("scanTable").classList.add("hidden");
    $("startBtn").disabled = true;
    return;
  }
  $("scanEmpty").classList.add("hidden");
  $("scanTable").classList.remove("hidden");
  const rows = state.scan.map((file, idx) => {
    if (file.error) {
      return `<tr><td>${file.name}</td><td colspan="4"><span class="tag warn">${file.error}</span></td></tr>`;
    }
    const options = file.tracks.map((t) => `<option value="${t.number}">${trackLabel(t)}</option>`).join("");
    const p = file.suggest.primary ? file.suggest.primary.number : "";
    const s = file.suggest.secondary ? file.suggest.secondary.number : "";
    const dual = file.suggest.alreadyDual ? `<span class="tag ok">已是双语轨</span>` : "";
    const existed = file.hasOutput ? `<span class="tag">已有输出</span>` : "";
    return `<tr>
      <td>${file.name}<div class="muted">${formatSize(file.size)} · ${formatDuration(file.duration)}</div>${dual} ${existed}</td>
      <td><select data-primary="${idx}">${options}</select></td>
      <td><select data-secondary="${idx}"><option value="0">不合并，仅导出主轨</option>${options}</select></td>
      <td class="muted">${file.suggest.reason || ""}</td>
    </tr>`;
  }).join("");
  $("scanTable").innerHTML = `<table><thead><tr><th>文件</th><th>主字幕</th><th>副字幕</th><th>说明</th></tr></thead><tbody>${rows}</tbody></table>`;
  state.scan.forEach((file, idx) => {
    if (file.error) return;
    const p = $("scanTable").querySelector(`[data-primary="${idx}"]`);
    const s = $("scanTable").querySelector(`[data-secondary="${idx}"]`);
    if (file.suggest.primary) p.value = String(file.suggest.primary.number);
    s.value = file.suggest.alreadyDual || !file.suggest.secondary ? "0" : String(file.suggest.secondary.number);
  });
  $("startBtn").disabled = state.scan.every((f) => f.error);
}

async function scan() {
  $("scanBtn").disabled = true;
  $("scanBtn").textContent = "扫描中...";
  try {
    const data = await api("/api/scan", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        paths: selectedScanPaths(),
        recursive: $("recursive").checked,
        primaryLang: $("primaryLang").value,
        secondaryLang: $("secondaryLang").value,
      }),
    });
    state.scan = data.files || [];
    renderScan();
  } catch (err) {
    alert(err.message);
  } finally {
    $("scanBtn").disabled = false;
    $("scanBtn").textContent = "扫描字幕轨";
  }
}

function collectOverrides() {
  const overrides = {};
  state.scan.forEach((file, idx) => {
    if (file.error) return;
    const p = Number($("scanTable").querySelector(`[data-primary="${idx}"]`).value);
    const s = Number($("scanTable").querySelector(`[data-secondary="${idx}"]`).value);
    overrides[file.path] = { primary: p, secondary: s };
  });
  return overrides;
}

async function startJob() {
  const files = state.scan.filter((f) => !f.error).map((f) => f.path);
  const snap = await api("/api/jobs", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({
      files,
      primaryLang: $("primaryLang").value,
      secondaryLang: $("secondaryLang").value,
      skipExisting: $("skipExisting").checked,
      overrides: collectOverrides(),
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
$("cancelBtn").onclick = () => state.jobId && api(`/api/jobs/${state.jobId}/cancel`, { method: "POST" });
$("selectAllVideos").onchange = () => {
  state.entries.filter((e) => e.video).forEach((e) => {
    if ($("selectAllVideos").checked) state.picked.add(e.path);
    else state.picked.delete(e.path);
  });
  renderBrowser();
};

loadRoots().then(listenJobs).catch((err) => alert(err.message));
