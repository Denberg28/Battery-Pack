import { renderPackDiagramSVG } from "./diagram.js";

/* App — Pure helpers (exported for Node unit tests)
   Parses CSV cell logs and builds default cell templates cleanly. */

export function parseCellCSV(rawText, defaultCapacityMah = 3000) {
  const lines = String(rawText || "")
    .split(/\r?\n/)
    .map((l) => l.trim())
    .filter((l) => l.length > 0 && !l.startsWith("#"));

  const cells = [];
  for (let idx = 0; idx < lines.length; idx++) {
    const parts = lines[idx].split(/[,\t;]+/).map((p) => p.trim());
    if (parts.length < 2) continue;

    // Support either "ID, V, mAh, IR" or "V, mAh, IR"
    let id = parts[0];
    let vIdx = 1;
    if (/^\d+(\.\d+)?$/.test(parts[0]) && parts.length <= 3) {
      id = `C${String(idx + 1).padStart(2, "0")}`;
      vIdx = 0;
    }

    const voltageV = Number.parseFloat(parts[vIdx]);
    if (!Number.isFinite(voltageV)) continue;
    const capacityMah = Number.parseFloat(parts[vIdx + 1]);
    const internalMohm = Number.parseFloat(parts[vIdx + 2]);

    cells.push({
      id: id || `C${String(idx + 1).padStart(2, "0")}`,
      voltageV,
      capacityMah: Number.isFinite(capacityMah) && capacityMah > 0 ? capacityMah : defaultCapacityMah,
      internalMohm: Number.isFinite(internalMohm) && internalMohm >= 0 ? internalMohm : 0,
      damagedWrap: false,
      quarantined: false,
    });
  }
  return cells;
}

export function generateCellTemplate(series, parallel, nominalV, capacityMah, internalMohm = 28) {
  const total = Math.max(1, series * parallel);
  const cells = [];
  for (let i = 1; i <= total; i++) {
    cells.push({
      id: `C${String(i).padStart(2, "0")}`,
      voltageV: Number(nominalV.toFixed(3)),
      capacityMah: Number(capacityMah),
      internalMohm: Number(internalMohm) || 0,
      damagedWrap: false,
      quarantined: false,
    });
  }
  return cells;
}

/* App — Client state & lifecycle
   All authoritative calculations come from the Go backend (/api/*).
   State updates debounce saves cleanly so rapid edits stay snappy. */

const state = {
  catalog: null,
  projects: [],
  activeProject: null,
  evaluation: null,
  activeView: "spec",
  diagramSide: "top",
  activeTapPin: null,
  errorFilter: "ALL",
  saveTimer: null,
  openPhases: new Set([1, 2, 8]),
  lifecycleSource: null,
};

async function apiFetch(url, options = {}) {
  const res = await fetch(url, {
    headers: { "Content-Type": "application/json", ...(options.headers || {}) },
    ...options,
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) {
    throw new Error(data.error || `Request failed (${res.status})`);
  }
  return data;
}

function showToast(msg) {
  const el = document.getElementById("toast");
  if (!el) return;
  el.textContent = msg;
  el.classList.remove("hidden");
  clearTimeout(showToast._t);
  showToast._t = setTimeout(() => el.classList.add("hidden"), 3000);
}

function setSaveStatus(text) {
  const el = document.getElementById("save-status");
  if (el) el.textContent = text;
}

/* App — Initialization & SSE window lifecycle */

async function init() {
  applySavedTheme();
  wireGlobalEvents();
  connectLifecycleStream();

  try {
    const [health, catalog, listResp] = await Promise.all([
      apiFetch("/api/health"),
      apiFetch("/api/catalog"),
      apiFetch("/api/projects"),
    ]);

    state.catalog = catalog;
    state.projects = listResp.projects || [];

    const storageNote = document.getElementById("storage-path-note");
    if (storageNote && health.dataPath) {
      storageNote.textContent = `Local file: ${health.dataPath}`;
    }

    if (health.recoveryNotice) {
      document.getElementById("recovery-text").textContent = health.recoveryNotice;
      document.getElementById("recovery-banner").classList.remove("hidden");
    }

    populateCatalogSelects();
    renderErrorFilters();
    renderCommonErrors();

    if (state.projects.length > 0) {
      await loadProject(state.projects[0].id);
    } else {
      await createNewProject();
    }
  } catch (err) {
    showToast(`Startup error: ${err.message}`);
  }
}

function connectLifecycleStream() {
  if (typeof EventSource === "undefined") return;
  try {
    state.lifecycleSource = new EventSource("/api/lifecycle/stream");
  } catch {
    // Non-fatal in headless/test contexts
  }
}

/* App — Project loading, saving, creation, import/export */

async function loadProject(id) {
  const resp = await apiFetch(`/api/projects/${encodeURIComponent(id)}`);
  state.activeProject = resp.project;
  state.evaluation = resp.evaluation;
  state.activeTapPin = null;
  renderAll();
}

async function refreshProjectList() {
  const resp = await apiFetch("/api/projects");
  state.projects = resp.projects || [];
  renderProjectList();
}

function scheduleSave(immediate = false) {
  if (!state.activeProject) return;
  setSaveStatus("Saving...");
  clearTimeout(state.saveTimer);
  const run = async () => {
    try {
      const resp = await apiFetch(`/api/projects/${encodeURIComponent(state.activeProject.id)}`, {
        method: "PUT",
        body: JSON.stringify(state.activeProject),
      });
      state.activeProject = resp.project;
      state.evaluation = resp.evaluation;
      setSaveStatus("Saved locally");
      await refreshProjectList();
      renderEvaluationViews();
    } catch (err) {
      setSaveStatus("Save error");
      showToast(`Validation error: ${err.message}`);
    }
  };
  if (immediate) {
    run();
  } else {
    state.saveTimer = setTimeout(run, 280);
  }
}

async function createNewProject() {
  const newPack = {
    name: `New Pack ${state.projects.length + 1}`,
    notes: "",
    spec: {
      chemistry: "li-ion",
      cellFormat: "18650",
      series: 4,
      parallel: 2,
      cellCapacityMah: 3000,
      cellMaxDischargeA: 10,
      cellInternalMohm: 28,
      targetLoadA: 12,
      peakLoadA: 18,
      referenceCellV: 3.7,
    },
    cells: [],
    checkedSteps: {},
    harnessReadings: [],
  };

  const resp = await apiFetch("/api/projects", {
    method: "POST",
    body: JSON.stringify(newPack),
  });
  state.activeProject = resp.project;
  state.evaluation = resp.evaluation;
  await refreshProjectList();
  renderAll();
  showToast("Created new local pack project");
}

async function deleteActiveProject() {
  if (!state.activeProject) return;
  if (!window.confirm(`Delete "${state.activeProject.name}" from local storage?`)) return;
  const id = state.activeProject.id;
  await apiFetch(`/api/projects/${encodeURIComponent(id)}`, { method: "DELETE" });
  await refreshProjectList();
  if (state.projects.length > 0) {
    await loadProject(state.projects[0].id);
  } else {
    await createNewProject();
  }
  showToast("Pack deleted");
}

/* App — Theme & global event bindings */

function applySavedTheme() {
  const saved = window.localStorage.getItem("bpg-theme") || "light";
  document.documentElement.setAttribute("data-theme", saved);
  const btn = document.getElementById("theme-toggle-btn");
  if (btn) btn.textContent = saved === "dark" ? "Light Mode" : "Dark Mode";
}

function wireGlobalEvents() {
  document.querySelectorAll(".nav-item").forEach((btn) => {
    btn.addEventListener("click", () => switchView(btn.dataset.view));
  });

  document.getElementById("dismiss-recovery-btn").addEventListener("click", () => {
    document.getElementById("recovery-banner").classList.add("hidden");
  });

  document.getElementById("theme-toggle-btn").addEventListener("click", () => {
    const next = document.documentElement.getAttribute("data-theme") === "dark" ? "light" : "dark";
    document.documentElement.setAttribute("data-theme", next);
    window.localStorage.setItem("bpg-theme", next);
    document.getElementById("theme-toggle-btn").textContent = next === "dark" ? "Light Mode" : "Dark Mode";
  });

  document.getElementById("new-project-btn").addEventListener("click", createNewProject);
  document.getElementById("delete-project-btn").addEventListener("click", deleteActiveProject);

  document.getElementById("print-btn").addEventListener("click", () => {
    renderPrintSheet();
    window.print();
  });

  document.getElementById("export-btn").addEventListener("click", () => {
    if (!state.activeProject) return;
    window.location.href = `/api/export/${encodeURIComponent(state.activeProject.id)}`;
  });

  const fileInput = document.getElementById("import-file-input");
  document.getElementById("import-btn").addEventListener("click", () => fileInput.click());
  fileInput.addEventListener("change", async (e) => {
    const file = e.target.files?.[0];
    if (!file) return;
    try {
      const text = await file.text();
      const resp = await apiFetch("/api/import", { method: "POST", body: text });
      state.activeProject = resp.project;
      state.evaluation = resp.evaluation;
      await refreshProjectList();
      renderAll();
      showToast(`Imported "${resp.project.name}"`);
    } catch (err) {
      showToast(`Import failed: ${err.message}`);
    } finally {
      fileInput.value = "";
    }
  });

  document.getElementById("exit-app-btn").addEventListener("click", async () => {
    if (!window.confirm("Shut down the local offline Battery Pack Builder Guide server?")) return;
    try {
      if (state.lifecycleSource) state.lifecycleSource.close();
      await apiFetch("/api/shutdown", { method: "POST" });
      document.body.innerHTML = `<div style="font-family:Segoe UI,sans-serif;padding:48px;max-width:520px;margin:0 auto;text-align:center;">
        <h2>Battery Pack Builder Guide Stopped</h2>
        <p>All changes were saved locally. You may safely close this window.</p>
      </div>`;
      window.close();
    } catch {
      showToast("Could not reach server; it may already be stopped.");
    }
  });

  // Project name & notes
  document.getElementById("project-name-input").addEventListener("input", (e) => {
    if (!state.activeProject) return;
    state.activeProject.name = e.target.value;
    scheduleSave();
  });

  document.getElementById("project-notes-input").addEventListener("input", (e) => {
    if (!state.activeProject) return;
    state.activeProject.notes = e.target.value;
    scheduleSave();
  });

  // Pack spec form controls
  const bindSpecField = (id, key, parser) => {
    document.getElementById(id).addEventListener("input", (e) => {
      if (!state.activeProject) return;
      const val = parser(e.target.value);
      if (typeof val === "number" && !Number.isFinite(val)) return;
      state.activeProject.spec[key] = val;
      if (key === "chemistry") {
        const chem = state.catalog.chemistries.find((c) => c.id === val);
        if (chem) {
          state.activeProject.spec.referenceCellV = chem.storageV;
          document.getElementById("spec-ref-v").value = chem.storageV;
        }
      }
      if (key === "cellFormat") {
        const fmt = state.catalog.cellFormats.find((f) => f.id === val);
        if (fmt) {
          state.activeProject.spec.cellCapacityMah = fmt.defaultMah;
          state.activeProject.spec.cellMaxDischargeA = fmt.defaultDischargeA;
          document.getElementById("spec-mah").value = fmt.defaultMah;
          document.getElementById("spec-cdr").value = fmt.defaultDischargeA;
        }
      }
      scheduleSave();
    });
  };

  bindSpecField("spec-chemistry", "chemistry", (v) => v);
  bindSpecField("spec-format", "cellFormat", (v) => v);
  bindSpecField("spec-ref-v", "referenceCellV", (v) => (v === "" ? 0 : Number.parseFloat(v)));
  bindSpecField("spec-series", "series", (v) => Number.parseInt(v, 10));
  bindSpecField("spec-parallel", "parallel", (v) => Number.parseInt(v, 10));
  bindSpecField("spec-mah", "cellCapacityMah", (v) => Number.parseFloat(v));
  bindSpecField("spec-cdr", "cellMaxDischargeA", (v) => Number.parseFloat(v));
  bindSpecField("spec-ir", "cellInternalMohm", (v) => (v === "" ? 0 : Number.parseFloat(v)));
  bindSpecField("spec-target-load", "targetLoadA", (v) => Number.parseFloat(v));
  bindSpecField("spec-peak-load", "peakLoadA", (v) => Number.parseFloat(v));

  // Cell grading actions
  document.getElementById("generate-cells-btn").addEventListener("click", () => {
    if (!state.activeProject) return;
    const s = state.activeProject.spec;
    const chem = state.catalog.chemistries.find((c) => c.id === s.chemistry) || state.catalog.chemistries[0];
    const refV = s.referenceCellV > 0 ? s.referenceCellV : chem.storageV;
    state.activeProject.cells = generateCellTemplate(s.series, s.parallel, refV, s.cellCapacityMah, s.cellInternalMohm);
    renderCellsTable();
    scheduleSave(true);
    showToast(`Generated ${s.series * s.parallel} cell rows`);
  });

  document.getElementById("add-cell-btn").addEventListener("click", () => {
    if (!state.activeProject) return;
    const s = state.activeProject.spec;
    const chem = state.catalog.chemistries.find((c) => c.id === s.chemistry) || state.catalog.chemistries[0];
    const nextNum = state.activeProject.cells.length + 1;
    state.activeProject.cells.push({
      id: `C${String(nextNum).padStart(2, "0")}`,
      voltageV: s.referenceCellV > 0 ? s.referenceCellV : chem.storageV,
      capacityMah: s.cellCapacityMah,
      internalMohm: s.cellInternalMohm || 0,
      damagedWrap: false,
      quarantined: false,
    });
    renderCellsTable();
    scheduleSave(true);
  });

  document.getElementById("clear-cells-btn").addEventListener("click", () => {
    if (!state.activeProject || state.activeProject.cells.length === 0) return;
    if (!window.confirm("Clear all logged cell measurements for this pack?")) return;
    state.activeProject.cells = [];
    renderCellsTable();
    scheduleSave(true);
  });

  document.getElementById("import-csv-btn").addEventListener("click", () => {
    if (!state.activeProject) return;
    const raw = document.getElementById("bulk-csv-input").value;
    const parsed = parseCellCSV(raw, state.activeProject.spec.cellCapacityMah);
    if (parsed.length === 0) {
      showToast("No valid cell rows found in CSV text");
      return;
    }
    state.activeProject.cells = parsed;
    renderCellsTable();
    scheduleSave(true);
    showToast(`Imported ${parsed.length} cells`);
  });

  // Diagram side toggle
  document.getElementById("side-top-btn").addEventListener("click", () => {
    state.diagramSide = "top";
    renderDiagramView();
  });
  document.getElementById("side-bottom-btn").addEventListener("click", () => {
    state.diagramSide = "bottom";
    renderDiagramView();
  });

  // Phase accordion controls
  document.getElementById("expand-all-phases-btn").addEventListener("click", () => {
    state.catalog.phases.forEach((ph) => state.openPhases.add(ph.number));
    renderPhasesView();
  });
  document.getElementById("collapse-all-phases-btn").addEventListener("click", () => {
    state.openPhases.clear();
    renderPhasesView();
  });
}

function switchView(viewName) {
  state.activeView = viewName;
  document.querySelectorAll(".nav-item").forEach((btn) => {
    const active = btn.dataset.view === viewName;
    btn.classList.toggle("active", active);
    btn.setAttribute("aria-selected", active ? "true" : "false");
  });
  document.querySelectorAll(".view-section").forEach((sec) => {
    sec.classList.toggle("active", sec.id === `view-${viewName}`);
  });
}

/* App — Rendering */

function populateCatalogSelects() {
  const chemSel = document.getElementById("spec-chemistry");
  chemSel.innerHTML = state.catalog.chemistries
    .map((c) => `<option value="${escapeHTML(c.id)}">${escapeHTML(c.name)}</option>`)
    .join("");

  const fmtSel = document.getElementById("spec-format");
  fmtSel.innerHTML = state.catalog.cellFormats
    .map((f) => `<option value="${escapeHTML(f.id)}">${escapeHTML(f.name)}</option>`)
    .join("");
}

function renderAll() {
  renderProjectList();
  renderSpecForm();
  renderCellsTable();
  renderEvaluationViews();
}

function renderEvaluationViews() {
  renderTopStatus();
  renderSpecOutputs();
  renderGradingSummary();
  renderDiagramView();
  renderPhasesView();
}

function renderProjectList() {
  const list = document.getElementById("project-list");
  list.innerHTML = "";
  for (const p of state.projects) {
    const li = document.createElement("li");
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = `project-item ${state.activeProject?.id === p.id ? "active" : ""}`;
    btn.innerHTML = `
      <span class="project-item-title">${escapeHTML(p.name)}</span>
      <span class="project-item-meta">
        <span>${escapeHTML(p.configLabel)} · ${p.nominalVoltageV}V</span>
        <span>${p.completedSteps}/${p.totalSteps}</span>
      </span>
    `;
    btn.addEventListener("click", () => loadProject(p.id));
    li.appendChild(btn);
    list.appendChild(li);
  }
}

function renderTopStatus() {
  const ev = state.evaluation;
  const p = state.activeProject;
  if (!ev || !p) return;

  const badge = document.getElementById("overall-status-badge");
  badge.textContent = ev.overallStatus;
  badge.className = `status-pill status-${ev.overallStatus.toLowerCase()}`;

  document.getElementById("progress-label").textContent = `${ev.completedSteps} / ${ev.totalSteps} steps`;

  const chem = state.catalog.chemistries.find((c) => c.id === p.spec.chemistry);
  document.getElementById("project-config-pill").textContent =
    `${p.spec.series}S${p.spec.parallel}P · ${chem ? chem.id.toUpperCase() : p.spec.chemistry} · ${ev.nominalVoltageV}V`;

  // Sidebar status badges
  const cellsBadge = document.getElementById("nav-badge-cells");
  if (ev.cellGrading.deltaStatus === "BLOCKED" || ev.cellGrading.flaggedCellIds.length > 0) {
    cellsBadge.textContent = "BLOCK";
    cellsBadge.className = "mini-badge status-blocked";
  } else if (ev.cellGrading.deltaStatus === "SAFE") {
    cellsBadge.textContent = "OK";
    cellsBadge.className = "mini-badge status-pass";
  } else {
    cellsBadge.className = "mini-badge hidden";
  }

  const guideBadge = document.getElementById("nav-badge-guide");
  if (ev.harnessCheck.hasErrors) {
    guideBadge.textContent = "STOP";
    guideBadge.className = "mini-badge status-blocked";
  } else if (ev.completedSteps === ev.totalSteps && ev.totalSteps > 0) {
    guideBadge.textContent = "DONE";
    guideBadge.className = "mini-badge status-pass";
  } else {
    guideBadge.className = "mini-badge hidden";
  }
}

function renderSpecForm() {
  const p = state.activeProject;
  if (!p) return;
  document.getElementById("project-name-input").value = p.name || "";
  document.getElementById("project-notes-input").value = p.notes || "";
  document.getElementById("spec-chemistry").value = p.spec.chemistry;
  document.getElementById("spec-format").value = p.spec.cellFormat;
  document.getElementById("spec-ref-v").value = p.spec.referenceCellV || "";
  document.getElementById("spec-series").value = p.spec.series;
  document.getElementById("spec-parallel").value = p.spec.parallel;
  document.getElementById("spec-mah").value = p.spec.cellCapacityMah;
  document.getElementById("spec-cdr").value = p.spec.cellMaxDischargeA;
  document.getElementById("spec-ir").value = p.spec.cellInternalMohm || "";
  document.getElementById("spec-target-load").value = p.spec.targetLoadA;
  document.getElementById("spec-peak-load").value = p.spec.peakLoadA;
}

function renderSpecOutputs() {
  const ev = state.evaluation;
  const p = state.activeProject;
  if (!ev || !p) return;

  const chem = state.catalog.chemistries.find((c) => c.id === p.spec.chemistry);
  document.getElementById("chemistry-guidance").textContent = chem ? chem.guidance : "";

  document.getElementById("spec-kpis").innerHTML = `
    <div class="kpi-card">
      <div class="kpi-label">Nominal / Full</div>
      <div class="kpi-value">${ev.nominalVoltageV}V / ${ev.fullChargeVoltageV}V</div>
      <div class="kpi-sub">Cutoff: ${ev.cutoffVoltageV}V</div>
    </div>
    <div class="kpi-card">
      <div class="kpi-label">Capacity &amp; Energy</div>
      <div class="kpi-value">${ev.packCapacityAh} Ah</div>
      <div class="kpi-sub">${ev.packEnergyWh} Wh total energy</div>
    </div>
    <div class="kpi-card">
      <div class="kpi-label">Total Cells</div>
      <div class="kpi-value">${ev.totalCells}</div>
      <div class="kpi-sub">${p.spec.series}S × ${p.spec.parallel}P</div>
    </div>
    <div class="kpi-card">
      <div class="kpi-label">Continuous CDR</div>
      <div class="kpi-value">${ev.packMaxDischargeA} A</div>
      <div class="kpi-sub">Load utilization: ${ev.loadUtilizationPct}%</div>
    </div>
    <div class="kpi-card">
      <div class="kpi-label">Est. Pack IR</div>
      <div class="kpi-value">${ev.packInternalMohm > 0 ? `${ev.packInternalMohm} mΩ` : "—"}</div>
      <div class="kpi-sub">${ev.highVoltageHazard ? "Elevated DC Shock Risk" : "Sub-50V DC Range"}</div>
    </div>
  `;

  const c = ev.conductors;
  document.getElementById("conductor-list").innerHTML = `
    <div class="spec-row">
      <dt>Pure Nickel / Busbar</dt>
      <dd>
        <div class="spec-main">${escapeHTML(c.nickelSpec)}</div>
        <div class="spec-note">${escapeHTML(c.nickelNote)}</div>
      </dd>
    </div>
    <div class="spec-row">
      <dt>Main Power Wire</dt>
      <dd>
        <div class="spec-main">${escapeHTML(c.wireAwg)}</div>
        <div class="spec-note">${escapeHTML(c.wireNote)}</div>
      </dd>
    </div>
    <div class="spec-row">
      <dt>Main Inline DC Fuse</dt>
      <dd>
        <div class="spec-main mono">${c.mainFuseA} A DC Fuse</div>
        <div class="spec-note">${escapeHTML(c.fuseNote)}</div>
      </dd>
    </div>
    <div class="spec-row">
      <dt>BMS &amp; Balance Harness</dt>
      <dd>
        <div class="spec-main">${escapeHTML(c.bmsSpec)}</div>
        <div class="spec-note">${c.balanceLeadCount} total balance wires (B− plus B1..B${p.spec.series}).</div>
      </dd>
    </div>
  `;

  document.getElementById("findings-count").textContent = `${ev.findings.length} check(s)`;
  document.getElementById("findings-list").innerHTML = ev.findings
    .map(
      (f) => `
      <div class="finding-card finding-${escapeHTML(f.severity)}">
        <div class="finding-head">
          <span class="status-pill status-${escapeHTML(f.severity.toLowerCase())}">${escapeHTML(f.severity)}</span>
          <span class="finding-cat">${escapeHTML(f.category)}</span>
          <span class="finding-title">${escapeHTML(f.title)}</span>
        </div>
        <p class="finding-detail">${escapeHTML(f.detail)}</p>
        <p class="finding-action"><strong>Action:</strong> ${escapeHTML(f.action)}</p>
      </div>`
    )
    .join("");
}

function renderCellsTable() {
  const p = state.activeProject;
  const ev = state.evaluation;
  if (!p) return;

  const flagged = new Set(ev?.cellGrading?.flaggedCellIds || []);
  const tbody = document.getElementById("cells-table-body");
  tbody.innerHTML = "";

  if (p.cells.length === 0) {
    tbody.innerHTML = `<tr><td colspan="8" style="text-align:center;color:var(--text-muted);padding:20px;">No cells logged yet. Click <strong>Generate S×P Template</strong> or <strong>+ Add Cell</strong> to begin voltage matching.</td></tr>`;
    return;
  }

  p.cells.forEach((cell, idx) => {
    const tr = document.createElement("tr");
    const isFlagged = flagged.has(cell.id);
    if (cell.quarantined) tr.className = "cell-row-quarantined";
    else if (isFlagged) tr.className = "cell-row-flagged";

    const statusBadge = cell.quarantined
      ? `<span class="status-pill status-pending">QUARANTINED</span>`
      : isFlagged
      ? `<span class="status-pill status-blocked">UNSAFE</span>`
      : `<span class="status-pill status-pass">OK</span>`;

    tr.innerHTML = `
      <td><input class="cell-input mono" type="text" data-field="id" value="${escapeHTML(cell.id)}"></td>
      <td><input class="cell-input" type="number" step="0.001" min="0" max="5" data-field="voltageV" value="${cell.voltageV}"></td>
      <td><input class="cell-input" type="number" step="10" min="0" data-field="capacityMah" value="${cell.capacityMah}"></td>
      <td><input class="cell-input" type="number" step="1" min="0" data-field="internalMohm" value="${cell.internalMohm || 0}"></td>
      <td><input type="checkbox" data-field="damagedWrap" ${cell.damagedWrap ? "checked" : ""} aria-label="Torn wrap on ${escapeHTML(cell.id)}"></td>
      <td><input type="checkbox" data-field="quarantined" ${cell.quarantined ? "checked" : ""} aria-label="Quarantine ${escapeHTML(cell.id)}"></td>
      <td>${statusBadge}</td>
      <td><button type="button" class="btn btn-sm btn-ghost" data-remove="${idx}">Remove</button></td>
    `;

    tr.querySelectorAll("input").forEach((inp) => {
      inp.addEventListener("change", (e) => {
        const field = e.target.dataset.field;
        if (e.target.type === "checkbox") {
          p.cells[idx][field] = e.target.checked;
        } else if (e.target.type === "number") {
          const num = Number.parseFloat(e.target.value);
          if (Number.isFinite(num)) p.cells[idx][field] = num;
        } else {
          p.cells[idx][field] = e.target.value.trim() || `C${idx + 1}`;
        }
        scheduleSave(true);
      });
    });

    tr.querySelector("[data-remove]").addEventListener("click", () => {
      p.cells.splice(idx, 1);
      renderCellsTable();
      scheduleSave(true);
    });

    tbody.appendChild(tr);
  });
}

function renderGradingSummary() {
  const g = state.evaluation?.cellGrading;
  if (!g) return;

  // Refresh row highlight statuses without losing focus when editing
  const flagged = new Set(g.flaggedCellIds || []);
  const rows = document.querySelectorAll("#cells-table-body tr");
  state.activeProject.cells.forEach((cell, idx) => {
    const tr = rows[idx];
    if (!tr) return;
    tr.className = cell.quarantined ? "cell-row-quarantined" : flagged.has(cell.id) ? "cell-row-flagged" : "";
    const statusCell = tr.children[6];
    if (statusCell) {
      statusCell.innerHTML = cell.quarantined
        ? `<span class="status-pill status-pending">QUARANTINED</span>`
        : flagged.has(cell.id)
        ? `<span class="status-pill status-blocked">UNSAFE</span>`
        : `<span class="status-pill status-pass">OK</span>`;
    }
  });

  document.getElementById("grading-summary-bar").innerHTML = `
    <div class="kpi-card">
      <div class="kpi-label">Usable / Required</div>
      <div class="kpi-value">${g.usableCount} / ${g.requiredCells}</div>
      <div class="kpi-sub">Quarantined: ${g.quarantinedCount} · Unsafe: ${g.flaggedCellIds.length}</div>
    </div>
    <div class="kpi-card">
      <div class="kpi-label">Voltage Spread (ΔV)</div>
      <div class="kpi-value">${g.totalEntered > 0 ? `${g.voltageDeltaV.toFixed(3)} V` : "—"}</div>
      <div class="kpi-sub"><span class="status-pill status-${g.deltaStatus.toLowerCase()}">${g.deltaStatus}</span> (≤ 0.050V safe)</div>
    </div>
    <div class="kpi-card">
      <div class="kpi-label">Min / Max Voltage</div>
      <div class="kpi-value">${g.usableCount > 0 ? `${g.minVoltageV.toFixed(3)} – ${g.maxVoltageV.toFixed(3)}V` : "—"}</div>
      <div class="kpi-sub">Average: ${g.usableCount > 0 ? `${g.avgVoltageV.toFixed(3)}V` : "—"}</div>
    </div>
    <div class="kpi-card">
      <div class="kpi-label">Series Group Spread</div>
      <div class="kpi-value">${g.groupSpreadPct.toFixed(2)}%</div>
      <div class="kpi-sub">Target ≤ 3.0% (Block > 5.0%)</div>
    </div>
  `;

  const spreadBadge = document.getElementById("group-spread-badge");
  spreadBadge.textContent = `${g.groupStatus} (${g.groupSpreadPct.toFixed(2)}%)`;
  spreadBadge.className = `status-pill status-${g.groupStatus.toLowerCase()}`;

  const grid = document.getElementById("group-binning-grid");
  if (!g.groups || g.groups.length === 0) {
    grid.innerHTML = `<p class="panel-sub">Log cells above to compute balanced series group assignments.</p>`;
    return;
  }
  grid.innerHTML = g.groups
    .map(
      (grp) => `
      <div class="group-card">
        <div class="group-card-head">
          <strong>Group G${grp.groupIndex}</strong>
          <span class="status-pill status-${grp.status.toLowerCase()}">${grp.status}</span>
        </div>
        <div class="mono" style="font-size:0.85rem;">${grp.totalCapacityMah} mAh · avg ${grp.avgVoltageV.toFixed(3)}V</div>
        <div style="font-size:0.75rem;color:var(--text-muted);">Group ΔV: ${grp.voltageDeltaV.toFixed(3)}V</div>
        <div class="group-cells-list">
          ${grp.cellIds.map((id) => `<span class="cell-chip">${escapeHTML(id)}</span>`).join("") || `<span class="panel-hint">Unassigned</span>`}
        </div>
      </div>`
    )
    .join("");
}

function renderDiagramView() {
  const p = state.activeProject;
  const ev = state.evaluation;
  if (!p || !ev) return;

  document.getElementById("side-top-btn").classList.toggle("active", state.diagramSide === "top");
  document.getElementById("side-bottom-btn").classList.toggle("active", state.diagramSide === "bottom");

  const refV = ev.harnessCheck.referenceCellV || 3.7;
  const { svg, layout } = renderPackDiagramSVG(p.spec, state.diagramSide, refV, state.activeTapPin);

  const flipBar = document.getElementById("flip-warning-bar");
  if (state.diagramSide === "bottom") {
    flipBar.className = "banner banner-warning";
    flipBar.innerHTML = `<strong>BOTTOM SIDE (MIRRORED L↔R):</strong> Pack is flipped horizontally—G1 is now on the RIGHT and every terminal polarity is inverted compared to the Top Side. Verify physical markers before welding!`;
  } else {
    flipBar.className = "banner banner-info";
    flipBar.innerHTML = `<strong>TOP SIDE (INITIAL):</strong> Group 1 starts on the LEFT with B− facing up. Follow the green positive rings and fish paper barriers carefully.`;
  }

  document.getElementById("diagram-svg-host").innerHTML = svg;

  const tapHost = document.getElementById("tap-table-host");
  tapHost.innerHTML = "";
  layout.taps.forEach((tap) => {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = `tap-row ${state.activeTapPin === tap.pinIndex ? "active" : ""}`;
    btn.innerHTML = `
      <span>
        <strong class="mono">${escapeHTML(tap.label)}</strong>
        <span style="display:block;color:var(--text-muted);">${escapeHTML(tap.location)} (${tap.side})</span>
      </span>
      <span class="mono" style="font-weight:700;">${tap.expectedV.toFixed(2)} V</span>
    `;
    btn.addEventListener("click", () => {
      state.activeTapPin = tap.pinIndex;
      state.diagramSide = tap.side;
      renderDiagramView();
    });
    tapHost.appendChild(btn);
  });
}

function renderPhasesView() {
  const p = state.activeProject;
  const ev = state.evaluation;
  if (!p || !ev || !state.catalog) return;

  const container = document.getElementById("phases-container");
  container.innerHTML = "";

  const statusById = new Map(ev.phaseStatuses.map((ps) => [ps.phaseId, ps]));

  state.catalog.phases.forEach((phase) => {
    const ps = statusById.get(phase.id);
    const details = document.createElement("details");
    details.className = "phase-card";
    details.open = state.openPhases.has(phase.number);
    details.addEventListener("toggle", () => {
      if (details.open) state.openPhases.add(phase.number);
      else state.openPhases.delete(phase.number);
    });

    const summary = document.createElement("summary");
    summary.className = "phase-summary";
    summary.innerHTML = `
      <div class="phase-head-left">
        <span class="phase-num">${phase.number}</span>
        <div>
          <h3 class="phase-title">${escapeHTML(phase.title)}</h3>
          <p class="phase-sub">${escapeHTML(phase.summary)}</p>
        </div>
      </div>
      <div class="phase-head-right">
        <span class="mono" style="font-size:0.78rem;color:var(--text-secondary);">${ps.completedSteps}/${ps.totalSteps}</span>
        <span class="status-pill status-${ps.gateStatus.toLowerCase()}">${ps.gateStatus}</span>
      </div>
    `;
    details.appendChild(summary);

    const body = document.createElement("div");
    body.className = "phase-body";

    body.innerHTML = `
      <div class="tag-row">
        ${phase.errorTags.map((t) => `<span class="tag-chip">${escapeHTML(t)}</span>`).join("")}
      </div>
      <div class="banner ${ps.gateStatus === "BLOCKED" ? "banner-danger" : ps.gateStatus === "CAUTION" ? "banner-warning" : "banner-info"}">
        <span><strong>Safety Gate:</strong> ${escapeHTML(ps.gateMessage)}</span>
      </div>
    `;

    // Checklist steps
    const stepList = document.createElement("div");
    stepList.className = "step-list";
    phase.steps.forEach((step) => {
      const checked = Boolean(p.checkedSteps[step.id]);
      const row = document.createElement("label");
      row.className = `step-item ${checked ? "step-done" : ""}`;
      row.innerHTML = `
        <input type="checkbox" ${checked ? "checked" : ""} data-step-id="${escapeHTML(step.id)}">
        <div class="step-content">
          <div class="step-title">${escapeHTML(step.title)} ${step.critical ? `<span class="tag-chip">CRITICAL</span>` : ""}</div>
          <p class="step-action">${escapeHTML(step.action)}</p>
          <p class="step-prevented"><strong>Prevents:</strong> ${escapeHTML(step.errorPrevented)}</p>
        </div>
      `;
      row.querySelector("input").addEventListener("change", (e) => {
        p.checkedSteps[step.id] = e.target.checked;
        scheduleSave(true);
      });
      stepList.appendChild(row);
    });
    body.appendChild(stepList);

    // Embedded Phase 8 Pre-Plug BMS Harness Multimeter Verification Gate
    if (phase.gateType === "harness-verify") {
      body.appendChild(buildHarnessGateWidget(p, ev.harnessCheck));
    }

    // Recovery guidance
    const rec = document.createElement("div");
    rec.className = "recovery-box";
    rec.innerHTML = `<strong>Recovery / If Something Goes Wrong:</strong> ${escapeHTML(phase.recoveryNote)}`;
    body.appendChild(rec);

    details.appendChild(body);
    container.appendChild(details);
  });
}

function buildHarnessGateWidget(project, report) {
  const box = document.createElement("div");
  box.className = "harness-gate-box";
  box.innerHTML = `
    <div class="panel-head">
      <div>
        <h4 style="margin:0;">Pre-Plug Multimeter Harness Check (Black Probe on B−)</h4>
        <p class="panel-sub">Reference cell voltage: <span class="mono">${report.referenceCellV.toFixed(2)}V</span>. Keep JST harness <strong>UNPLUGGED</strong> from BMS until every pin passes.</p>
      </div>
      <span class="status-pill status-${report.status.toLowerCase()}">${report.status}</span>
    </div>
    <div class="banner ${report.hasErrors ? "banner-danger" : report.allVerified ? "banner-info" : "banner-warning"}">
      <span>${escapeHTML(report.summary)}</span>
    </div>
    <div class="table-wrap">
      <table class="data-table">
        <thead>
          <tr>
            <th>Pin</th>
            <th>Expected (B− to Pin)</th>
            <th>Measured Voltage (V)</th>
            <th>Step ΔV</th>
            <th>Status &amp; Diagnosis</th>
          </tr>
        </thead>
        <tbody id="harness-table-body"></tbody>
      </table>
    </div>
  `;

  const tbody = box.querySelector("#harness-table-body");
  report.pins.forEach((pin) => {
    const tr = document.createElement("tr");
    if (pin.status === "BLOCKED") tr.className = "cell-row-flagged";
    tr.innerHTML = `
      <td class="mono"><strong>${escapeHTML(pin.label)}</strong></td>
      <td class="mono">${pin.expectedCumulativeV.toFixed(2)} V</td>
      <td><input class="pin-input" type="number" step="0.01" placeholder="${pin.expectedCumulativeV.toFixed(2)}" value="${pin.measuredV ?? ""}" aria-label="Measured voltage for ${escapeHTML(pin.label)}"></td>
      <td class="mono">${pin.measuredStepV !== null && pin.measuredStepV !== undefined ? `${pin.measuredStepV >= 0 ? "+" : ""}${pin.measuredStepV.toFixed(2)} V` : "—"}</td>
      <td>
        <span class="status-pill status-${pin.status.toLowerCase()}">${pin.status}</span>
        <span style="margin-left:6px;font-size:0.78rem;">${escapeHTML(pin.message)}</span>
      </td>
    `;

    tr.querySelector("input").addEventListener("change", (e) => {
      const raw = e.target.value.trim();
      const idx = project.harnessReadings.findIndex((r) => r.pinIndex === pin.pinIndex);
      if (raw === "") {
        if (idx >= 0) project.harnessReadings.splice(idx, 1);
      } else {
        const val = Number.parseFloat(raw);
        if (!Number.isFinite(val)) return;
        if (idx >= 0) project.harnessReadings[idx].measuredV = val;
        else project.harnessReadings.push({ pinIndex: pin.pinIndex, measuredV: val });
      }
      scheduleSave(true);
    });

    tbody.appendChild(tr);
  });

  return box;
}

function renderErrorFilters() {
  const tags = ["ALL", "SHORT", "POLARITY", "MISMATCH", "WIRING", "ISOLATION", "THERMAL", "BMS", "SAFETY"];
  const bar = document.getElementById("error-filter-bar");
  bar.innerHTML = "";
  tags.forEach((tag) => {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className = `filter-btn ${state.errorFilter === tag ? "active" : ""}`;
    btn.textContent = tag;
    btn.addEventListener("click", () => {
      state.errorFilter = tag;
      renderErrorFilters();
      renderCommonErrors();
    });
    bar.appendChild(btn);
  });
}

function renderCommonErrors() {
  if (!state.catalog) return;
  const grid = document.getElementById("errors-grid");
  const filtered = state.catalog.commonErrors.filter(
    (err) => state.errorFilter === "ALL" || err.tags.includes(state.errorFilter)
  );
  grid.innerHTML = filtered
    .map(
      (err) => `
      <article class="error-card">
        <div class="panel-head">
          <h3>${escapeHTML(err.title)}</h3>
          <span class="status-pill status-${err.severity.toLowerCase()}">${escapeHTML(err.severity)}</span>
        </div>
        <div class="tag-row" style="padding-top:0;">
          ${err.tags.map((t) => `<span class="tag-chip">${escapeHTML(t)}</span>`).join("")}
        </div>
        <p><strong>Symptom:</strong> ${escapeHTML(err.symptom)}</p>
        <p><strong>Root Cause:</strong> ${escapeHTML(err.rootCause)}</p>
        <p><strong>Prevention:</strong> ${escapeHTML(err.prevention)}</p>
        <p><strong>Safe Recovery:</strong> ${escapeHTML(err.recovery)}</p>
      </article>`
    )
    .join("");
}

/* App — Offline workshop print bench sheet */

function renderPrintSheet() {
  const p = state.activeProject;
  const ev = state.evaluation;
  if (!p || !ev) return;

  const sheet = document.getElementById("print-sheet");
  sheet.innerHTML = `
    <div class="print-section">
      <h1>Battery Pack Workshop Bench Sheet — ${escapeHTML(p.name)}</h1>
      <p>Config: ${p.spec.series}S${p.spec.parallel}P (${escapeHTML(p.spec.chemistry)}) · Nominal ${ev.nominalVoltageV}V / Full ${ev.fullChargeVoltageV}V / Cutoff ${ev.cutoffVoltageV}V · ${ev.packCapacityAh}Ah (${ev.packEnergyWh}Wh) · Overall Safety Status: <strong>${ev.overallStatus}</strong></p>
      ${p.notes ? `<p><strong>Notes:</strong> ${escapeHTML(p.notes)}</p>` : ""}
    </div>
    <div class="print-section">
      <h2>Conductor, Fuse &amp; BMS Specification</h2>
      <table class="print-table">
        <tr><th>Pure Nickel / Busbar</th><td>${escapeHTML(ev.conductors.nickelSpec)}</td></tr>
        <tr><th>Main Power Wire</th><td>${escapeHTML(ev.conductors.wireAwg)}</td></tr>
        <tr><th>Main Inline DC Fuse</th><td>${ev.conductors.mainFuseA} A (${escapeHTML(ev.conductors.fuseNote)})</td></tr>
        <tr><th>BMS &amp; Balance Harness</th><td>${escapeHTML(ev.conductors.bmsSpec)} — ${ev.conductors.balanceLeadCount} leads</td></tr>
      </table>
    </div>
    <div class="print-section">
      <h2>Pre-Plug BMS Balance Harness Voltage Table (Black Probe on B−)</h2>
      <table class="print-table">
        <thead><tr><th>Pin</th><th>Expected (V)</th><th>Measured (V)</th><th>Status</th></tr></thead>
        <tbody>
          ${ev.harnessCheck.pins
            .map(
              (pin) => `<tr><td>${escapeHTML(pin.label)}</td><td>${pin.expectedCumulativeV.toFixed(2)} V</td><td>${pin.measuredV ?? "________"}</td><td>${pin.status}</td></tr>`
            )
            .join("")}
        </tbody>
      </table>
    </div>
    <div class="print-section">
      <h2>9-Phase Sign-Off Checklist</h2>
      <table class="print-table">
        <thead><tr><th>Phase</th><th>Step</th><th>Done</th></tr></thead>
        <tbody>
          ${state.catalog.phases
            .flatMap((ph) =>
              ph.steps.map(
                (st) => `<tr><td>${ph.number}. ${escapeHTML(ph.title)}</td><td>${escapeHTML(st.title)}</td><td>${p.checkedSteps[st.id] ? "[X]" : "[ ]"}</td></tr>`
              )
            )
            .join("")}
        </tbody>
      </table>
    </div>
  `;
}

function escapeHTML(str) {
  return String(str ?? "")
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#39;");
}

if (typeof document !== "undefined") {
  document.addEventListener("DOMContentLoaded", init);
}
