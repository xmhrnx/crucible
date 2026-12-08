// Crucible in the browser: the same models, queue and outputs as the app,
// served by the app itself. No build step and no dependencies.
"use strict";

const $ = (sel, el = document) => el.querySelector(sel);
const h = (tag, attrs = {}, ...kids) => {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (v == null || v === false) continue;
    if (k === "class") el.className = v;
    else if (k.startsWith("on")) el.addEventListener(k.slice(2), v);
    else if (k === "text") el.textContent = v;
    else el.setAttribute(k, v === true ? "" : v);
  }
  for (const kid of kids.flat()) if (kid != null && kid !== false) el.append(kid.nodeType ? kid : String(kid));
  return el;
};
const icon = (name) => { const i = h("span", { class: "ic" }); i.style.setProperty("--i", `url(icons/${name}.svg)`); return i; };
const store = {
  get(k) { try { return localStorage.getItem(k); } catch { return null; } },
  set(k, v) { try { localStorage.setItem(k, v); } catch { /* private mode */ } },
};

// ---------- API ----------

class AuthError extends Error {}

async function api(path, { method = "GET", body, form } = {}) {
  const opts = { method, headers: { "X-Crucible": "1" }, credentials: "same-origin" };
  if (form) opts.body = form;
  else if (body !== undefined) { opts.body = JSON.stringify(body); opts.headers["Content-Type"] = "application/json"; }
  const res = await fetch(path, opts);
  if (res.status === 401 && path !== "/api/login") { showLogin(); throw new AuthError("sign in first"); }
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || res.statusText);
  return data;
}

function toast(msg, kind = "") {
  const t = h("div", { class: `toast ${kind}`, text: msg });
  $("#toasts").append(t);
  setTimeout(() => t.remove(), kind === "error" ? 7000 : 4000);
}
const fail = (e) => { if (!(e instanceof AuthError)) toast(e.message, "error"); };

// ---------- app state ----------

const S = {
  state: null,        // from /api/events
  modelId: null,
  detail: null,       // the model's form
  values: {},         // input id → value, in the API's encoding
  uploads: {},        // upload id → {id, url, name}
  scope: store.get("scope") || "model",
  gallery: [], galleryTotal: 0, lastRecent: null,
  lightbox: -1,
};

// ---------- sign-in ----------

function showLogin() {
  $("#login").hidden = false;
  $("#password").focus();
}

$("#login-form").addEventListener("submit", async (ev) => {
  ev.preventDefault();
  $("#login-error").textContent = "";
  try {
    await api("/api/login", { method: "POST", body: { password: $("#password").value } });
    $("#login").hidden = true;
    $("#password").value = "";
    start();
  } catch (e) {
    $("#login-error").textContent = e.message;
  }
});

$("#signout").append(icon("lock"));
$("#signout").addEventListener("click", async () => {
  await api("/api/logout", { method: "POST" }).catch(() => {});
  location.reload();
});

// ---------- live state ----------

let events = null;
function connect() {
  if (events) events.close();
  events = new EventSource("/api/events");
  events.onmessage = (ev) => {
    S.state = JSON.parse(ev.data);
    renderState();
  };
  events.onerror = async () => {
    // EventSource reconnects by itself; a 401 needs signing in.
    const a = await fetch("/api/auth").then((r) => r.json()).catch(() => null);
    if (a && a.required && !a.signed_in) { events.close(); showLogin(); }
  };
}

async function start() {
  const a = await fetch("/api/auth").then((r) => r.json()).catch(() => ({}));
  $("#signout").hidden = !a.required;
  if (a.required && !a.signed_in) { showLogin(); return; }
  connect();
}

function renderState() {
  const st = S.state;
  renderModels(st);
  renderEngine(st);
  renderStage(st);
  renderQueue(st);
  renderNotices(st);
  // New outputs: refresh the gallery's first page.
  const key = st.recent.map((j) => j.id + ":" + (j.outputs || []).length).slice(0, 3).join(",");
  if (key !== S.lastRecent) {
    const first = S.lastRecent === null;
    S.lastRecent = key;
    if (!first) loadGallery(true);
  }
  updateHint();
}

function renderModels(st) {
  const sel = $("#model");
  const sig = st.models.map((m) => m.id + m.name).join("|");
  if (sel.dataset.sig !== sig) {
    sel.dataset.sig = sig;
    sel.replaceChildren(...st.models.map((m) => h("option", { value: m.id, text: m.name })));
  }
  if (!S.modelId || !st.models.some((m) => m.id === S.modelId)) {
    const saved = store.get("model");
    const pick = st.models.find((m) => m.id === saved) || st.models.find((m) => m.id === st.active) || st.models[0];
    if (pick) selectModel(pick.id);
  }
  sel.value = S.modelId || "";
  const m = st.models.find((x) => x.id === S.modelId);
  if (m && S.detail && m.problem !== S.detail.problem) { S.detail.problem = m.problem; renderModelInfo(); }
}

function renderEngine(st) {
  const e = st.engine, pill = $("#engine");
  let text = { stopped: "Engine stopped", starting: "Engine starting…", ready: "Ready", crashed: "Engine crashed" }[e.state] || e.state;
  if (e.loading) text = "Loading model…";
  else if (st.current) text = "Working";
  else if (e.loaded && e.state === "ready") text = e.loaded;
  pill.textContent = text;
  pill.className = "pill " + (e.state === "crashed" ? "crashed" : st.current || e.loading ? "busy" : e.state === "ready" ? "ready" : "");
  pill.title = [e.backend, e.device].filter(Boolean).join(" · ");
}

const fmtTime = (s) => {
  s = Math.max(0, Math.round(s));
  return s >= 60 ? `${Math.floor(s / 60)}:${String(s % 60).padStart(2, "0")}` : `${s}s`;
};

function setStageImage(url) {
  const img = $("#stage-img");
  if (!url) { img.hidden = true; img.removeAttribute("src"); $("#stage-empty").hidden = false; return; }
  $("#stage-empty").hidden = true;
  if (img.dataset.url === url) { img.hidden = false; return; }
  img.dataset.url = url;
  // Swap once loaded, so previews don't flash.
  const next = new Image();
  next.onload = () => { if (img.dataset.url === url) { img.src = url; img.hidden = false; } };
  next.src = url;
}

function renderStage(st) {
  const j = st.current;
  $("#stage-bar").hidden = !j;
  if (j) {
    const phase = j.phase ? j.phase[0].toUpperCase() + j.phase.slice(1) : "Starting";
    const parts = [phase];
    if (j.total) parts.push(`step ${j.step || 0}/${j.total}`);
    if (j.eta) parts.push(`${fmtTime(j.eta)} left`);
    if (j.elapsed) parts.push(`${fmtTime(j.elapsed)} elapsed`);
    if (j.group_size > 1) parts.unshift(`${j.group_index + 1} of ${j.group_size}`);
    $("#stage-title").textContent = j.prompt || j.model;
    $("#stage-sub").textContent = j.activity && !j.total ? `${parts.join(" · ")} — ${j.activity}` : parts.join(" · ");
    $("#progress-fill").style.width = `${Math.round(j.fraction * 100)}%`;
    $("#cancel-btn").disabled = !!j.cancelling;
    $("#cancel-btn").textContent = j.cancelling ? "Cancelling…" : "Cancel";
    $("#cancel-btn").onclick = () => api(`/api/jobs/${j.id}/cancel`, { method: "POST" }).catch(fail);
    if (j.preview) setStageImage(j.preview);
    else if (j.outputs?.length) setStageImage(j.outputs[j.outputs.length - 1]);
    return;
  }
  const done = st.recent.find((r) => r.outputs?.length);
  setStageImage(done ? done.outputs[done.outputs.length - 1] : S.gallery[0]?.image);
}

function renderQueue(st) {
  $("#queue-card").hidden = st.queue.length === 0;
  $("#queue-count").textContent = st.queue.length ? `${st.queue.length} waiting${st.paused ? " · paused" : ""}` : "";
  $("#queue").replaceChildren(...st.queue.map((j) => h("li", {},
    h("div", { class: "q-main" },
      h("div", { class: "q-title", text: j.model + (j.group_size > 1 ? ` · ${j.group_index + 1} of ${j.group_size}` : "") }),
      h("div", { class: "q-sub", text: j.prompt || j.input || "" })),
    h("button", { class: "icon-btn", type: "button", title: "Remove", onclick: () => api(`/api/jobs/${j.id}/cancel`, { method: "POST" }).catch(fail) }, icon("x")))));
}

function renderNotices(st) {
  const items = [];
  if (st.engine.crash) items.push(h("div", { class: "notice error", text: st.engine.crash }));
  if (st.engine.notice) items.push(h("div", { class: "notice", text: st.engine.notice }));
  const failed = st.recent.filter((j) => j.status === "failed").slice(0, 2);
  for (const j of failed) items.push(h("div", { class: "notice error", text: `${j.model}: ${j.error || "failed"}` }));
  $("#notices").hidden = items.length === 0;
  $("#notices").replaceChildren(...items);
}

// ---------- the form ----------

async function selectModel(id, values) {
  S.modelId = id;
  store.set("model", id);
  $("#model").value = id;
  try {
    S.detail = await api(`/api/models/${id}`);
  } catch (e) { fail(e); return; }
  S.values = {};
  for (const [k, v] of Object.entries(S.detail.values)) S.values[k] = v;
  if (values) Object.assign(S.values, values);
  S.uploads = {};
  renderModelInfo();
  renderPresets();
  renderForm();
  if (S.scope === "model") loadGallery(true);
}

$("#model").addEventListener("change", (ev) => selectModel(ev.target.value));

function renderModelInfo() {
  const d = S.detail;
  $("#model-info").replaceChildren(
    d.description ? h("p", { class: "desc", text: d.description }) : "",
    d.problem ? h("div", { class: "problem", text: d.problem }) : "");
}

function renderPresets() {
  const p = S.detail.presets || [];
  $("#presets").hidden = p.length === 0;
  $("#presets").replaceChildren(...p.map((name) => h("button", {
    class: "chip", type: "button", text: name,
    onclick: async () => {
      try {
        const r = await api(`/api/models/${S.modelId}/preset`, { method: "POST", body: { name } });
        Object.assign(S.values, r.values);
        renderForm();
        toast(`Preset “${name}” applied`, "ok");
      } catch (e) { fail(e); }
    },
  })));
}

// visible mirrors the app's visible_if: every listed input must hold the
// value, or one of the values.
function visible(f) {
  if (!f.visible_if) return true;
  return Object.entries(f.visible_if).every(([id, want]) => {
    let got = S.values[id];
    if (got && typeof got === "object" && "seed" in got) got = got.seed;
    got = String(got);
    return Array.isArray(want) ? want.some((w) => String(w) === got) : String(want) === got;
  });
}

function renderForm() {
  const form = $("#form");
  const basic = [], advanced = [];
  for (const f of S.detail.fields) {
    if (!visible(f)) continue;
    const el = field(f);
    if (!el) continue;
    (f.advanced ? advanced : basic).push(el);
  }
  const wasOpen = $("details.advanced", form)?.open;
  form.replaceChildren(...basic,
    advanced.length ? h("details", { class: "advanced", open: wasOpen }, h("summary", { text: "Advanced" }), h("div", {}, ...advanced)) : "");
  updateHint();
}

function set(id, v, rerender) {
  S.values[id] = v;
  if (rerender || S.detail.fields.some((f) => f.visible_if && id in f.visible_if)) renderForm();
  else updateHint();
}

function label(f, extra) {
  return h("div", { class: "field-label" }, f.label, f.required ? h("span", { class: "req", text: "*" }) : "", extra || "");
}

function wrap(f, ...kids) {
  return h("div", { class: "field" }, ...kids, f.help ? h("div", { class: "help", text: f.help }) : "");
}

function field(f) {
  const v = S.values[f.id];
  switch (f.type) {
    case "text": {
      const big = f.multiline || f.bind === "prompt" || f.bind === "negative_prompt";
      const el = big
        ? h("textarea", { class: f.bind === "prompt" ? "prompt" : "", placeholder: f.placeholder || "", rows: 3 })
        : h("input", { type: "text", placeholder: f.placeholder || "" });
      el.value = v ?? "";
      el.addEventListener("input", () => set(f.id, el.value));
      return wrap(f, label(f), el);
    }
    case "int": case "float": return numberField(f, v);
    case "bool": {
      const cb = h("input", { type: "checkbox" });
      cb.checked = !!v;
      cb.addEventListener("change", () => set(f.id, cb.checked));
      return wrap(f, h("label", { class: "toggle" }, cb, f.label));
    }
    case "enum": {
      const sel = h("select", {}, ...(f.options || []).map((o) => h("option", { value: o.value, text: o.label })));
      sel.value = v ?? "";
      sel.addEventListener("change", () => set(f.id, sel.value));
      return wrap(f, label(f), sel);
    }
    case "size": return sizeField(f, v);
    case "seed": return seedField(f, v);
    case "image": return imageField(f, v);
    case "mask": return maskField(f, v);
    case "lora_stack": return loraField(f, v);
  }
  return null;
}

function numberField(f, v) {
  const isInt = f.type === "int";
  const step = f.step || (isInt ? 1 : 0.01);
  const num = h("input", { type: "number", step, min: f.min, max: f.max });
  num.value = v ?? "";
  const parse = (x) => (isInt ? Math.round(Number(x)) : Number(x));
  if (f.min != null && f.max != null) {
    const range = h("input", { type: "range", step, min: f.min, max: f.max });
    range.value = v ?? f.min;
    range.addEventListener("input", () => { num.value = range.value; set(f.id, parse(range.value)); });
    num.addEventListener("input", () => { if (num.value !== "") { range.value = num.value; set(f.id, parse(num.value)); } });
    return wrap(f, label(f), h("div", { class: "inline" }, range, num));
  }
  num.addEventListener("input", () => { if (num.value !== "") set(f.id, parse(num.value)); });
  return wrap(f, label(f), num);
}

function sizeField(f, v) {
  const opts = f.options || [];
  const custom = !opts.some((o) => o.value === v);
  const sel = h("select", {}, ...opts.map((o) => h("option", { value: o.value, text: o.label })), h("option", { value: "__custom", text: "Custom…" }));
  sel.value = custom ? "__custom" : v;
  const [w0, h0] = String(v || "1024x1024").split("x").map(Number);
  const step = f.multiple_of || 16;
  const w = h("input", { type: "number", min: step, step, value: w0 || 1024 });
  const hh = h("input", { type: "number", min: step, step, value: h0 || 1024 });
  const box = h("div", { class: "size-custom", hidden: !custom }, w, "×", hh);
  const apply = () => set(f.id, `${Math.round(w.value)}x${Math.round(hh.value)}`);
  w.addEventListener("change", apply);
  hh.addEventListener("change", apply);
  sel.addEventListener("change", () => {
    box.hidden = sel.value !== "__custom";
    if (sel.value === "__custom") apply(); else set(f.id, sel.value);
  });
  return wrap(f, label(f), sel, box);
}

function seedField(f, v) {
  v = v && typeof v === "object" ? v : { seed: -1, mode: "random" };
  const modes = f.seed_modes?.length ? f.seed_modes : ["random", "fixed", "increment"];
  const mode = h("select", {}, ...modes.map((m) => h("option", { value: m, text: m[0].toUpperCase() + m.slice(1) })));
  mode.value = v.mode;
  const num = h("input", { type: "number", min: 0, step: 1, disabled: v.mode === "random" });
  num.value = v.seed >= 0 ? v.seed : "";
  num.placeholder = "random";
  const dice = h("button", { class: "icon-btn", type: "button", title: "New random seed" }, icon("dice"));
  const update = () => set(f.id, { seed: num.value === "" ? -1 : Math.round(Number(num.value)), mode: mode.value });
  mode.addEventListener("change", () => {
    num.disabled = mode.value === "random";
    if (mode.value !== "random" && num.value === "") num.value = Math.floor(Math.random() * 2 ** 32);
    update();
  });
  num.addEventListener("input", update);
  dice.addEventListener("click", () => {
    num.value = Math.floor(Math.random() * 2 ** 32);
    if (mode.value === "random") { mode.value = "fixed"; num.disabled = false; }
    update();
  });
  return wrap(f, label(f), h("div", { class: "inline" }, mode, num, dice));
}

const modeLabel = { single: "Single", batch: "Batch", multi_ref: "References" };

function imageField(f, v) {
  v = v && typeof v === "object" ? v : { mode: f.modes[0], uploads: [] };
  v.uploads ||= [];
  const multi = v.mode !== "single";
  const children = [];
  if (f.modes.length > 1) {
    children.push(h("div", { class: "seg" }, ...f.modes.map((m) => h("button", {
      type: "button", class: m === v.mode ? "on" : "", text: modeLabel[m] || m,
      onclick: () => {
        const nv = { ...v, mode: m };
        if (m === "single") nv.uploads = nv.uploads.slice(0, 1);
        set(f.id, nv, true);
      },
    }))));
  }
  const input = h("input", { type: "file", accept: "image/png,image/jpeg,image/webp", multiple: multi });
  const drop = h("label", { class: "drop" }, icon("upload"),
    h("span", { text: multi ? "Add images — tap or drop here" : v.uploads.length ? "Replace image" : "Add an image — tap or drop here" }), input);
  const add = (files) => uploadImages(f, [...files]);
  input.addEventListener("change", () => add(input.files));
  drop.addEventListener("dragover", (e) => { e.preventDefault(); drop.classList.add("over"); });
  drop.addEventListener("dragleave", () => drop.classList.remove("over"));
  drop.addEventListener("drop", (e) => { e.preventDefault(); drop.classList.remove("over"); add(e.dataTransfer.files); });
  const batch = v.mode === "batch";
  const thumbs = h("div", { class: "thumbs" + (batch ? " batch" : "") }, ...v.uploads.map((id) => {
    const u = S.uploads[id] || { url: "" };
    const kids = [h("img", { src: u.url ? u.url + "?w=256" : "", alt: u.name || "" }),
      h("button", { class: "x", type: "button", title: "Remove", onclick: () => {
        const per = { ...(v.per_image || {}) };
        delete per[id];
        set(f.id, { ...v, uploads: v.uploads.filter((x) => x !== id), per_image: per }, true);
      } }, icon("x"))];
    if (batch) {
      const ta = h("textarea", { placeholder: "Its own prompt (optional)" });
      ta.value = v.per_image?.[id]?.prompt || "";
      ta.addEventListener("input", () => {
        const per = { ...(v.per_image || {}) };
        if (ta.value.trim()) per[id] = { prompt: ta.value }; else delete per[id];
        v.per_image = per;
        S.values[f.id] = { ...v, per_image: per };
        updateHint();
      });
      kids.push(ta);
    }
    return h("div", { class: "thumb" }, ...kids);
  }));
  return wrap(f, label(f), ...children, v.uploads.length ? thumbs : "", drop);
}

async function upload(file) {
  const form = new FormData();
  form.append("file", file);
  const r = await api("/api/uploads", { method: "POST", form });
  S.uploads[r.id] = r;
  return r;
}

async function uploadImages(f, files) {
  if (!files.length) return;
  const v = { ...S.values[f.id] };
  const single = v.mode === "single";
  toast(files.length > 1 ? `Uploading ${files.length} images…` : "Uploading…");
  const ids = [];
  for (const file of single ? files.slice(0, 1) : files) {
    try { ids.push((await upload(file)).id); } catch (e) { fail(new Error(`${file.name}: ${e.message}`)); }
  }
  if (!ids.length) return;
  v.uploads = single ? ids : [...(v.uploads || []), ...ids];
  if (f.max_refs && v.mode === "multi_ref") v.uploads = v.uploads.slice(0, f.max_refs);
  set(f.id, v, true);
}

function maskField(f, v) {
  const input = h("input", { type: "file", accept: "image/png,image/jpeg,image/webp" });
  input.addEventListener("change", async () => {
    if (!input.files.length) return;
    try { set(f.id, (await upload(input.files[0])).id, true); } catch (e) { fail(e); }
  });
  const u = v && S.uploads[v];
  return wrap(f, label(f),
    u ? h("div", { class: "thumbs" }, h("div", { class: "thumb" }, h("img", { src: u.url + "?w=256", alt: "" }),
      h("button", { class: "x", type: "button", title: "Remove", onclick: () => set(f.id, "", true) }, icon("x")))) : "",
    h("label", { class: "drop" }, icon("upload"), h("span", { text: u ? "Replace mask" : "Add a mask image (white is changed)" }), input));
}

function loraField(f, v) {
  const list = Array.isArray(v) ? v : [];
  const opts = f.loras || [];
  if (!opts.length) return null;
  const r = f.strength || { min: -2, max: 2, step: 0.05 };
  const rows = opts.map((o) => {
    const cur = list.find((l) => l.id === o.id);
    const cb = h("input", { type: "checkbox" });
    cb.checked = !!cur?.enabled;
    const strength = cur ? cur.strength : o.strength;
    const num = h("span", { class: "num", text: Number(strength).toFixed(2) });
    const range = h("input", { type: "range", min: r.min, max: r.max, step: r.step || 0.05, value: strength });
    const update = () => {
      num.textContent = Number(range.value).toFixed(2);
      const next = list.filter((l) => l.id !== o.id);
      next.push({ id: o.id, name: o.name, strength: Number(range.value), enabled: cb.checked });
      // Keep the manifest's order.
      next.sort((a, b) => opts.findIndex((x) => x.id === a.id) - opts.findIndex((x) => x.id === b.id));
      list.splice(0, list.length, ...next);
      set(f.id, [...list]);
    };
    cb.addEventListener("change", update);
    range.addEventListener("input", update);
    return h("div", { class: "lora" }, cb, h("span", { class: "name", text: o.name, title: o.notes || o.name }), num, range,
      o.triggers?.length ? h("div", { class: "trig", text: "Trigger: " + o.triggers.join(", ") }) : "");
  });
  return wrap(f, label(f), ...rows);
}

// updateHint says why the form can't run yet, like the app does.
function updateHint() {
  let hint = "";
  const d = S.detail;
  if (d) {
    if (d.problem) hint = d.problem;
    else {
      const img = d.fields.find((f) => f.type === "image" && visible(f));
      const iv = img && S.values[img.id];
      const ownPrompts = iv && iv.mode === "batch" && Object.keys(iv.per_image || {}).length > 0;
      for (const f of d.fields) {
        if (!f.required || !visible(f)) continue;
        if (f.type === "image" && !(S.values[f.id]?.uploads || []).length) { hint = `Add ${f.label.toLowerCase()}`; break; }
        if (f.type === "text" && !String(S.values[f.id] || "").trim() && !(f.bind === "prompt" && ownPrompts)) { hint = `Fill in ${f.label}`; break; }
      }
    }
  }
  $("#form-hint").textContent = hint;
  $("#run-btn").disabled = $("#queue-btn").disabled = !!hint;
}

async function submit(now) {
  try {
    const r = await api("/api/run", { method: "POST", body: { model: S.modelId, values: S.values, now } });
    const n = r.jobs.length;
    toast(now ? (n > 1 ? `Running ${n} jobs` : "Generating…") : `Queued ${n} job${n > 1 ? "s" : ""}`, "ok");
    if (r.skipped) toast(`Skipped ${r.skipped} image${r.skipped > 1 ? "s" : ""} without a prompt`, "warn");
  } catch (e) { fail(e); }
}
$("#run-btn").addEventListener("click", () => submit(true));
$("#queue-btn").addEventListener("click", () => submit(false));
document.addEventListener("keydown", (e) => {
  if (e.key === "Enter" && (e.metaKey || e.ctrlKey) && !$("#run-btn").disabled) submit(true);
});

// ---------- gallery ----------

for (const b of document.querySelectorAll(".seg [data-scope]")) {
  b.classList.toggle("on", b.dataset.scope === S.scope);
  b.addEventListener("click", () => {
    S.scope = b.dataset.scope;
    store.set("scope", S.scope);
    for (const x of document.querySelectorAll(".seg [data-scope]")) x.classList.toggle("on", x === b);
    loadGallery(true);
  });
}

let galleryReq = 0;
async function loadGallery(reset) {
  const req = ++galleryReq;
  const offset = reset ? 0 : S.gallery.length;
  const model = S.scope === "model" ? S.modelId || "" : "";
  try {
    const page = await api(`/api/history?model=${encodeURIComponent(model)}&offset=${offset}&limit=48`);
    if (req !== galleryReq) return;
    S.gallery = reset ? page.items : S.gallery.concat(page.items);
    S.galleryTotal = page.total;
    renderGallery();
    if (S.state && !S.state.current) renderStage(S.state);
  } catch (e) { fail(e); }
}

function renderGallery() {
  $("#gallery").replaceChildren(...S.gallery.map((it, i) => h("button", { type: "button", title: it.prompt || "", onclick: () => openLightbox(i) },
    h("img", { src: it.image + "?w=384", alt: "", loading: "lazy" }))));
  $("#gallery-empty").hidden = S.gallery.length > 0;
  $("#more-btn").hidden = S.gallery.length >= S.galleryTotal;
}
$("#more-btn").addEventListener("click", () => loadGallery(false));

// ---------- lightbox ----------

$("#lb-prev").append(icon("chevron-left"));
$("#lb-next").append(icon("chevron-right"));
$("#lb-close").append(icon("x"));

function openLightbox(i) {
  S.lightbox = i;
  const it = S.gallery[i];
  if (!it) return;
  $("#lightbox").hidden = false;
  $("#lb-img").src = it.image;
  $("#lb-download").href = it.image + "?download=1";
  const when = new Date(it.created);
  const rows = [
    ["Prompt", it.prompt || "—", "prompt"],
    ["Model", it.model],
    ["Seed", String(it.seed)],
    it.width ? ["Size", `${it.width} × ${it.height}`] : null,
    ["Made", when.toLocaleString() + (it.duration ? ` · ${fmtTime(it.duration)}` : "")],
  ].filter(Boolean);
  $("#lb-info").replaceChildren(...rows.map(([k, v, cls]) => h("div", {}, h("div", { class: "k", text: k }), h("div", { class: cls || "", text: v }))));
  $("#lb-prev").disabled = i === 0;
  $("#lb-next").disabled = i >= S.gallery.length - 1;
  const img = S.detail?.fields.find((f) => f.type === "image");
  $("#lb-input").hidden = !img;
}
function closeLightbox() { $("#lightbox").hidden = true; S.lightbox = -1; }
$("#lb-close").addEventListener("click", closeLightbox);
$("#lb-prev").addEventListener("click", () => openLightbox(S.lightbox - 1));
$("#lb-next").addEventListener("click", async () => {
  if (S.lightbox >= S.gallery.length - 2 && S.gallery.length < S.galleryTotal) await loadGallery(false);
  openLightbox(S.lightbox + 1);
});
$("#lightbox").addEventListener("click", (e) => { if (e.target.classList.contains("lb-image")) closeLightbox(); });
document.addEventListener("keydown", (e) => {
  if ($("#lightbox").hidden) return;
  if (e.key === "Escape") closeLightbox();
  if (e.key === "ArrowLeft" && S.lightbox > 0) openLightbox(S.lightbox - 1);
  if (e.key === "ArrowRight") $("#lb-next").click();
});
$("#stage-img").addEventListener("click", () => {
  const url = $("#stage-img").dataset.url;
  const i = S.gallery.findIndex((g) => g.image === url);
  if (i >= 0) openLightbox(i); else window.open(url, "_blank", "noopener");
});

$("#lb-settings").addEventListener("click", async () => {
  const it = S.gallery[S.lightbox];
  try {
    const r = await api(`/api/outputs/${it.id}/settings`);
    // Keep the images already in the form.
    const keep = {};
    for (const f of S.detail?.fields || []) if (f.type === "image" || f.type === "mask") keep[f.id] = S.values[f.id];
    const uploads = S.uploads;
    if (r.model !== S.modelId) await selectModel(r.model, r.values);
    else { Object.assign(S.values, r.values, keep); S.uploads = uploads; renderForm(); }
    closeLightbox();
    toast("Settings loaded into the form", "ok");
  } catch (e) { fail(e); }
});

$("#lb-input").addEventListener("click", async () => {
  const it = S.gallery[S.lightbox];
  const f = S.detail?.fields.find((x) => x.type === "image");
  if (!f) return;
  try {
    const r = await api(`/api/outputs/${it.id}/input`, { method: "POST" });
    S.uploads[r.id] = r;
    const v = { ...S.values[f.id] };
    v.uploads = v.mode === "single" ? [r.id] : [...(v.uploads || []), r.id];
    set(f.id, v, true);
    closeLightbox();
    toast("Added as the input image", "ok");
  } catch (e) { fail(e); }
});

start();
