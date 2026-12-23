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

async function api(path, { method = "GET", body, form, signal } = {}) {
  const opts = { method, signal, headers: { "X-Crucible": "1" }, credentials: "same-origin" };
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
  // The initial model selection already requests its gallery.
  const key = (st.history_revision || 0) + "/" + st.recent.map((j) => j.id + ":" + (j.outputs || []).length).slice(0, 3).join(",");
  if (key !== S.lastRecent) {
    const first = S.lastRecent === null;
    S.lastRecent = key;
    if (!first) loadGallery("refresh");
    else if (S.scope === "all" || !S.modelId) loadGallery("reset");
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
  sel.disabled = !st.models.length;
  if (!st.models.length) {
    if (S.modelId) selectModel(null);
    sel.replaceChildren(h("option", { value: "", text: "No models" }));
    return;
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

const isVideo = (url) => url?.endsWith(".mp4");

function setVideo(video, url) {
  if (url && video.getAttribute("src") === url) return;
  if (!url && video.hidden) return;
  video.hidden = !url;
  if (url) video.src = url;
  else {
    video.pause();
    video.removeAttribute("src");
    video.load();
  }
}

function setStageImage(url) {
  const img = $("#stage-img");
  const video = isVideo(url);
  setVideo($("#stage-video"), video ? url : null);
  $("#stage-empty").hidden = !!url;
  if (!url || video) {
    img.hidden = true;
    img.removeAttribute("src");
    delete img.dataset.url;
    return;
  }
  if (img.dataset.url === url) return;
  img.dataset.url = url;
  // Swap once loaded, so previews don't flash.
  const next = new Image();
  next.onload = () => { if (img.dataset.url === url) { img.src = url; img.hidden = false; } };
  next.onerror = () => { if (img.dataset.url === url) setStageImage(null); };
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
    if (j.group_size > 1) parts.unshift(`${(j.group_index || 0) + 1} of ${j.group_size}`);
    $("#stage-title").textContent = j.prompt || j.model;
    $("#stage-sub").textContent = j.activity && !j.total ? `${parts.join(" · ")} — ${j.activity}` : parts.join(" · ");
    $("#progress-fill").style.width = `${Math.round(j.fraction * 100)}%`;
    $("#cancel-btn").disabled = !!j.cancelling;
    $("#cancel-btn").textContent = j.cancelling ? "Cancelling…" : "Cancel";
    $("#cancel-btn").onclick = () => api(`/api/jobs/${j.id}/cancel`, { method: "POST" }).catch(fail);
    setStageImage(j.preview || j.outputs?.at(-1));
    return;
  }
  const done = st.recent.find((r) => r.outputs?.length && (S.scope === "all" || r.model_id === S.modelId));
  setStageImage(done ? done.outputs[done.outputs.length - 1] : S.gallery[0]?.image);
}

function renderQueue(st) {
  $("#queue-card").hidden = st.queue.length === 0;
  $("#queue-count").textContent = st.queue.length ? `${st.queue.length} waiting${st.paused ? " · paused" : ""}` : "";
  // Sampling progress changes several times per second, but queued jobs
  // are immutable. Keep their buttons and keyboard focus until the list changes.
  const list = $("#queue");
  const ids = st.queue.map((job) => job.id).join(",");
  if (list.dataset.ids === ids) return;
  list.dataset.ids = ids;
  list.replaceChildren(...st.queue.map((j) => h("li", {},
    h("div", { class: "q-main" },
      h("div", { class: "q-title", text: j.model + (j.group_size > 1 ? ` · ${(j.group_index || 0) + 1} of ${j.group_size}` : "") }),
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

document.addEventListener("DOMContentLoaded", start);
