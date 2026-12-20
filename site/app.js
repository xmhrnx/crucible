"use strict";

const VERDICTS = {
  fits: { label: "Fits in GPU memory", color: "var(--fits)" },
  swaps: { label: "Fits one model at a time", color: "var(--swaps)" },
  tight: { label: "Runs, with compromises", color: "var(--tight)" },
  partial: { label: "Partly fits: slower steps", color: "var(--partial)" },
  no: { label: "Not recommended", color: "var(--no)" },
};
const VENDORS = {
  nvidia: { label: "NVIDIA", color: "var(--nvidia)", api: "CUDA" },
  amd: { label: "AMD", color: "var(--amd)", api: "Vulkan" },
  intel: { label: "Intel Arc", color: "var(--intel)", api: "Vulkan" },
  apple: { label: "Apple M-series", color: "var(--apple)", api: "Metal" },
};
const ROLES = {
  audio_vae: "Audio VAE", model: "checkpoint", diffusion_model: "diffusion", llm: "text encoder", llm_vision: "vision", t5xxl: "T5 encoder", clip_l: "CLIP-L", clip_vision: "CLIP Vision", vae: "VAE" };

const $ = (s, el = document) => el.querySelector(s);
const el = (tag, attrs = {}, ...kids) => {
  const e = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs)) {
    if (k === "style") e.style.cssText = v;
    else if (k.startsWith("on")) e.addEventListener(k.slice(2), v);
    else e.setAttribute(k, v);
  }
  for (const k of kids.flat()) if (k != null) e.append(k);
  return e;
};
const gb = (n) => (n >= 1e9 ? (n / 1e9).toFixed(1) + " GB" : Math.round(n / 1e6) + " MB");

/* ---------- embers ---------- */
(function embers() {
  const c = $("#embers");
  if (!c || matchMedia("(prefers-reduced-motion: reduce)").matches) return;
  const ctx = c.getContext("2d");
  let w, h, dpr, parts = [];
  const resize = () => {
    dpr = Math.min(devicePixelRatio || 1, 2);
    w = c.width = innerWidth * dpr; h = c.height = innerHeight * dpr;
  };
  const spawn = (y) => ({
    x: Math.random() * w, y: y ?? h + Math.random() * h * 0.2,
    r: (Math.random() * 1.6 + 0.4) * dpr, vy: -(Math.random() * 0.5 + 0.2) * dpr,
    vx: (Math.random() - 0.5) * 0.25 * dpr, life: Math.random() * 0.6 + 0.4, t: Math.random() * 6.28,
  });
  resize(); addEventListener("resize", resize);
  const n = Math.min(70, Math.floor(innerWidth / 18));
  for (let i = 0; i < n; i++) parts.push(spawn(Math.random() * h));
  (function frame() {
    ctx.clearRect(0, 0, w, h);
    for (const p of parts) {
      p.t += 0.03; p.x += p.vx + Math.sin(p.t) * 0.15 * dpr; p.y += p.vy;
      const fade = Math.max(0, Math.min(1, p.y / h)) * p.life;
      const flick = 0.6 + 0.4 * Math.sin(p.t * 3);
      const g = ctx.createRadialGradient(p.x, p.y, 0, p.x, p.y, p.r * 6);
      g.addColorStop(0, `rgba(255,214,140,${0.9 * fade * flick})`);
      g.addColorStop(0.35, `rgba(255,122,47,${0.35 * fade * flick})`);
      g.addColorStop(1, "rgba(255,122,47,0)");
      ctx.fillStyle = g; ctx.beginPath(); ctx.arc(p.x, p.y, p.r * 6, 0, 6.283); ctx.fill();
      if (p.y < -20) Object.assign(p, spawn());
    }
    requestAnimationFrame(frame);
  })();
})();

/* ---------- hero typing ---------- */
(function typing() {
  const t = $("#typed");
  if (!t) return;
  const lines = [
    "A lighthouse on a basalt cliff at dusk, molten sky, long exposure",
    "Edit <Picture 1>: turn the café sign into neon that reads CRUCIBLE",
    "Isometric forge workshop, glowing crucible, tiny brass robots, 35mm",
  ];
  if (matchMedia("(prefers-reduced-motion: reduce)").matches) {
    t.textContent = lines[0];
    return;
  }
  let i = 0, j = 0, del = false;
  (function step() {
    const s = lines[i];
    t.textContent = s.slice(0, j);
    if (!del && j < s.length) { j++; return setTimeout(step, 34 + Math.random() * 40); }
    if (!del) { del = true; return setTimeout(step, 2400); }
    if (j > 0) { j -= 3; if (j < 0) j = 0; return setTimeout(step, 14); }
    del = false; i = (i + 1) % lines.length; setTimeout(step, 400);
  })();
})();

/* ---------- card glow follows the pointer ---------- */
document.addEventListener("pointermove", (e) => {
  const card = e.target.closest?.(".card");
  if (!card) return;
  const r = card.getBoundingClientRect();
  card.style.setProperty("--mx", e.clientX - r.left + "px");
  card.style.setProperty("--my", e.clientY - r.top + "px");
});

/* ---------- reveal on scroll ---------- */
const io = new IntersectionObserver((es) => es.forEach((x) => x.isIntersecting && (x.target.classList.add("in"), io.unobserve(x.target))), { threshold: 0.12 });
document.querySelectorAll(".card, .steps li, .section-head, .result, .matrix-wrap, .split > *, .stats div").forEach((n) => { n.classList.add("reveal"); io.observe(n); });

/* ---------- JSON highlighting ---------- */
function highlight(json) {
  const esc = json.replace(/&/g, "&amp;").replace(/</g, "&lt;");
  return esc.replace(/("(?:\\.|[^"\\])*")(\s*:)?|\b(true|false|null)\b|(-?\d+(?:\.\d+)?(?:e[+-]?\d+)?)/gi, (m, str, colon, bool, num) => {
    if (str) return colon ? `<span class="k">${str}</span>${colon}` : `<span class="s">${str}</span>`;
    if (bool) return `<span class="b">${bool}</span>`;
    return `<span class="n">${num}</span>`;
  });
}
const sample = $("#schema-sample code");
if (sample) sample.innerHTML = highlight(sample.textContent);

/* ---------- presets ---------- */
const state = { type: "image", model: "qwen-image-2.1", tier: "nvidia-16gb", video: null };
const typeSwitch = $("#preset-type");
const modelTabs = $("#model-tabs");
let INDEX = null;
const cache = new Map();

function presetText(file) {
  if (!cache.has(file)) {
    cache.set(file, fetch("presets/" + file).then((r) => {
      if (!r.ok) throw new Error(r.statusText);
      return r.text();
    }).catch((err) => { cache.delete(file); throw err; }));
  }
  return cache.get(file);
}

function tiersOf(vendor) { return INDEX.tiers.filter((t) => t.vendor === vendor); }
function modelById(id) { return INDEX.models.find((m) => m.id === id); }
function videoById(id) { return INDEX.videos.find((m) => m.id === id); }

function updatePreset() {
  const key = state.type === "video" ? `video/${state.video}` : state.model;
  history.replaceState(null, "", `#presets/${key}/${state.tier}`);
  render();
}

// Remember each model choice and share the hardware selection across modes.
function select(model, tier, scroll) {
  if (videoById(model)) {
    state.type = "video";
    state.video = model;
  } else {
    state.type = "image";
    state.model = model;
  }
  state.tier = tier;
  updatePreset();
  if (scroll) $("#presets").scrollIntoView();
}

function restorePreset() {
  const [section, model, choice, videoTier] = location.hash.slice(1).split("/");
  if (section === "video" || (section === "presets" && model === "video")) {
    state.type = "video";
    if (videoById(choice)) state.video = choice;
  } else if (section === "presets" && modelById(model)) {
    state.type = "image";
    state.model = model;
  } else {
    return false;
  }
  const tier = state.type === "video" ? videoTier : choice;
  if (INDEX.tiers.some(t => t.id === tier)) state.tier = tier;
  render();
  $("#presets").scrollIntoView({ behavior: "instant" });
  return true;
}

typeSwitch.addEventListener("click", (event) => {
  const button = event.target.closest("button[data-type]");
  if (!button || button.dataset.type === state.type) return;
  state.type = button.dataset.type;
  updatePreset();
});

function render() {
  const video = state.type === "video";
  for (const button of typeSwitch.children) {
    button.setAttribute("aria-pressed", String(button.dataset.type === state.type));
  }
  $("#preset-hint").textContent = video
    ? "Choose a video model, GPU and memory size. Fit estimates use the default clip length and resolution."
    : "Choose an image model, GPU and memory size to see the recommended files and estimated fit.";

  const models = video ? INDEX.videos : INDEX.models;
  const selected = video ? state.video : state.model;
  const focused = modelTabs.contains(document.activeElement);
  modelTabs.replaceChildren(...models.map(m => el("button", {
    class: "model", "aria-pressed": String(m.id === selected),
    onclick: () => select(m.id, state.tier),
  }, el("b", {}, m.label || m.name), el("small", {}, m.blurb))));
  if (focused) $('[aria-pressed="true"]', modelTabs).focus({ preventScroll: true });

  const tier = INDEX.tiers.find(t => t.id === state.tier);
  $("#vendor-tabs").replaceChildren(...Object.entries(VENDORS).map(([k, v]) => el("button", {
    class: "vendor", role: "tab", "aria-selected": String(k === tier.vendor), style: `--c:${v.color}`,
    onclick: () => {
      const list = tiersOf(k);
      const near = list.reduce((a, b) => (Math.abs(b.vram - tier.vram) < Math.abs(a.vram - tier.vram) ? b : a), list[0]);
      select(selected, near.id);
    },
  }, el("i"), v.label)));

  const m = models.find(m => m.id === selected);
  $("#tier-chips").replaceChildren(...tiersOf(tier.vendor).map((t) => el("button", {
    class: "tier", role: "tab", "aria-selected": String(t.id === state.tier), title: t.hint,
    style: `--v:${VERDICTS[m.presets[t.id].verdict].color}`,
    onclick: () => select(selected, t.id),
  }, t.vram + " GB")));

  renderPreset(m, tier);
}

function renderPreset(m, t) {
  const p = m.presets[t.id];
  const v = VERDICTS[p.verdict];
  const ven = VENDORS[t.vendor];
  const machine = t.vendor === "apple" ? `${t.vram} GB unified memory · ${t.hint}` : `${t.hint} · ${t.vram} GB VRAM · ${t.ram} GB RAM`;
  const findings = p.notes || [];
  const warnings = findings.filter(n => n.Level > 0);
  const notes = (warnings.length ? warnings : findings).map(n => el("li", {
    style: `--v:${["var(--fits)", "var(--swaps)", "var(--tight)", "var(--no)"][n.Level]}`,
  }, el("b", {}, n.Title), el("span", {}, n.Detail)));
  if (!notes.length && t.vendor === "apple") {
    notes.push(el("li", { style: `--v:${v.color}` },
      el("b", {}, "Unified memory"), el("span", {}, "The GPU shares memory with macOS and other apps. Close memory-intensive apps before generating.")));
  }

  if (state.type === "video") {
    if (m.id.startsWith("minimax-h3-")) {
      const inputs = m.id.endsWith("fl2va")
        ? "Start with text, add a first frame, or supply both first and last frames."
        : "Combine images, videos and audio. Keep each video’s sound or add a replacement track.";
      notes.push(el("li", { style: "--v:var(--steel)" },
        el("b", {}, "Video with stereo audio"), el("span", {}, inputs + " Requires a desktop build with H3 video support, FFmpeg (libx264 and AAC) and FFprobe.")));
    } else notes.push(el("li", { style: "--v:var(--steel)" },
      el("b", {}, "MP4 export"), el("span", {}, "Install FFmpeg with libx264 on your PATH. Longer clips and higher resolutions need more memory.")));
  }
  const title = `${m.name} · ${ven.label} ${t.vram} GB`;
  const description = `${machine} · ${ven.api}`;
  const filename = `${m.id}-${t.id}.json`;
  const files = (p.files || m.files).map((f) => el("div", { class: "file" },
    el("span", { class: "role" }, ROLES[f.role] || f.role),
    el("span", { class: "name" }, el("a", { href: f.source, target: "_blank", rel: "noopener", title: f.source }, f.name), f.quant ? el("span", { class: "q" }, f.quant) : null),
    el("span", { class: "sz" }, gb(f.size))));
  const pre = el("pre", { class: "json" });
  const res = $("#result");
  res.classList.remove("open");
  const viewBtn = el("button", { class: "btn btn-ghost", onclick: async () => {
    try {
      if (!pre.innerHTML) pre.innerHTML = highlight(await presetText(p.file));
    } catch {
      viewBtn.textContent = "Retry preview";
      return;
    }
    if (!pre.isConnected) return;
    res.classList.toggle("open");
    viewBtn.textContent = res.classList.contains("open") ? "Hide JSON" : "View JSON";
  } }, "View JSON");
  const copyBtn = el("button", { class: "btn btn-ghost", onclick: async () => {
    try { await navigator.clipboard.writeText(await presetText(p.file)); copyBtn.textContent = "Copied ✓"; }
    catch { copyBtn.textContent = "Copy failed"; }
    setTimeout(() => (copyBtn.textContent = "Copy JSON"), 1600);
  } }, "Copy JSON");

  res.replaceChildren(
    el("div", { class: "main" },
      el("span", { class: "verdict", style: `--v:${v.color}` }, v.label),
      el("div", {}, el("h3", {}, title), el("p", { class: "desc" }, description)),
      el("div", { class: "files" }, files),
      el("div", { class: "total" }, el("span", { class: "dim" }, "Total download"), el("b", {}, gb(p.download))),
      el("div", { class: "chips" }, [`default ${p.size.replace("x", "×")}`, ...p.options].map((o) => el("span", { class: "chip" }, o)))),
    el("div", { class: "side" },
      el("h3", { style: "font-size:17px" }, "Estimated fit"),
      el("ul", { class: "notes" }, notes),
      el("div", { class: "actions" },
        el("a", { class: "btn btn-primary", href: "presets/" + p.file, download: filename }, "Download manifest"),
        copyBtn, viewBtn)),
    pre);
}

function renderMatrix() {
  $("#legend").replaceChildren(...Object.values(VERDICTS).map((v) => el("span", { style: `--v:${v.color}` }, el("i"), v.label)));
  const groups = Object.keys(VENDORS).map((k) => [k, tiersOf(k)]);
  const vend = el("tr", { class: "vend" }, el("th"));
  const mem = el("tr", { class: "mem" }, el("th"));
  groups.forEach(([k, ts], gi) => {
    if (gi) { vend.append(el("th", { class: "gap" })); mem.append(el("th", { class: "gap" })); }
    vend.append(el("th", { colspan: ts.length, style: `--c:${VENDORS[k].color}` }, VENDORS[k].label));
    ts.forEach((t) => mem.append(el("th", {}, t.vram)));
  });
  const rows = [...INDEX.models, ...INDEX.videos].map((m) => {
    const label = m.label ? [m.label, el("small", {}, m.blurb)] : m.name;
    const tr = el("tr", {}, el("th", { scope: "row" }, label));
    groups.forEach(([k, ts], gi) => {
      if (gi) tr.append(el("td", { class: "gap" }));
      ts.forEach((t) => {
        const p = m.presets[t.id];
        tr.append(el("td", {}, el("button", {
          class: "cell", style: `--v:${VERDICTS[p.verdict].color}`,
          title: `${m.name} · ${VENDORS[k].label} ${t.vram} GB — ${VERDICTS[p.verdict].label} · ${gb(p.download)}`,
          "aria-label": `${m.name} on ${VENDORS[k].label} ${t.vram} GB: ${VERDICTS[p.verdict].label}`,
          onclick: () => select(m.id, t.id, true),
        })));
      });
    });
    return tr;
  });
  $("#matrix-table").replaceChildren(el("thead", {}, vend, mem), el("tbody", {}, rows));
}

function countUp() {
  const vals = { videos: INDEX.videos.length * INDEX.tiers.length, models: INDEX.models.length, tiers: INDEX.tiers.length, presets: INDEX.models.length * INDEX.tiers.length };
  document.querySelectorAll("[data-count]").forEach((n) => {
    const to = vals[n.dataset.count];
    if (matchMedia("(prefers-reduced-motion: reduce)").matches) { n.textContent = to; return; }
    const t0 = performance.now();
    (function tick(now) {
      const k = Math.min(1, (now - t0) / 1200);
      n.textContent = Math.round(to * (1 - Math.pow(1 - k, 3)));
      if (k < 1) requestAnimationFrame(tick);
    })(t0);
  });
}

fetch("presets/index.json?v=3").then((r) => r.json()).then((idx) => {
  // Use the direct download labels for the interactive video cards as well.
  for (const video of idx.videos) {
    const link = $(`a[href="presets/${CSS.escape(video.file)}"]`, modelTabs);
    video.label = link?.querySelector("b")?.textContent || video.name;
    video.blurb = link?.querySelector("small")?.textContent || "Video";
  }
  INDEX = idx;
  state.video = idx.videos[0].id;
  $(".picker").hidden = false;
  typeSwitch.hidden = false;
  $("#result").hidden = false;
  if (!restorePreset()) render();
  renderMatrix();
  countUp();
  window.addEventListener("hashchange", restorePreset);
}).catch((e) => {
  $("#preset-hint").textContent = "Couldn’t load the interactive presets. Direct video downloads are available below.";
  console.error(e);
});
