"use strict";

// ---------- the form ----------

let modelRequest = 0;
async function selectModel(id, values) {
  const request = ++modelRequest;
  resetFiles();
  S.modelId = id;
  S.detail = null;
  S.values = {};
  $("#model").value = id || "";
  $("#form").replaceChildren();
  $("#presets").hidden = true;
  $("#model-info").replaceChildren();
  updateHint();
  if (S.scope === "model") loadGallery("reset");
  if (!id) return false;
  try {
    const detail = await api("/api/models/" + id);
    if (request !== modelRequest) return false;
    S.detail = detail;
    S.values = { ...detail.values, ...values };
    store.set("model", id);
    renderModelInfo();
    renderPresets();
    renderForm();
    return true;
  } catch (e) {
    if (request !== modelRequest) return false;
    fail(e);
    $("#model-info").replaceChildren(h("button", {
      type: "button", class: "btn secondary", text: "Retry loading model",
      onclick: () => selectModel(id, values),
    }));
    return false;
  }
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
        const request = modelRequest;
        const r = await api(`/api/models/${S.modelId}/preset`, { method: "POST", body: { name } });
        if (request !== modelRequest) return;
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
  // Keep the one reset action with the first file field in display order.
  // A conditional field can disappear while it still has uploads.
  const fileField = $('input[type="file"]', form)?.closest(".field");
  if (fileField) $(".field-label", fileField).append(clearFiles);
  else form.prepend(clearFiles);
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
    case "audio": case "video": case "image": return imageField(f, v);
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
  const d = S.detail;
  clearFiles.hidden = !hasFiles();
  let hint = "";
  if (!d && S.state && !S.modelId) hint = "Add a model in the desktop app first.";
  if (pendingInputs.size) hint = "Uploading…";
  else if (d) {
    if (d.problem) hint = d.problem;
    else {
      const img = d.fields.find((f) => f.type === "image" && visible(f));
      const iv = img && S.values[img.id];
      const ownPrompts = iv && iv.mode === "batch" && Object.keys(iv.per_image || {}).length > 0;
      for (const f of d.fields) {
        if (!f.required || !visible(f)) continue;
        if (isMediaField(f) && !(S.values[f.id]?.uploads || []).length) { hint = `Add ${f.label.toLowerCase()}`; break; }
        if (f.type === "mask" && !S.values[f.id]) { hint = "Add " + f.label.toLowerCase(); break; }
        if (f.type === "text" && !String(S.values[f.id] || "").trim() && !(f.bind === "prompt" && ownPrompts)) { hint = `Fill in ${f.label}`; break; }
      }
    }
  }
  $("#form-hint").textContent = hint;
  $("#run-btn").disabled = $("#queue-btn").disabled = !d || !!hint || submitting;
}

let submitting = false;
async function submit(now) {
  if ($("#run-btn").disabled || !$("#login").hidden || !$("#lightbox").hidden) return;
  submitting = true;
  updateHint();
  try {
    const r = await api("/api/run", { method: "POST", body: { model: S.modelId, values: S.values, now } });
    const n = r.jobs.length;
    toast(now ? (n > 1 ? `Running ${n} jobs` : "Generating…") : `Queued ${n} job${n > 1 ? "s" : ""}`, "ok");
    if (r.skipped) toast(`Skipped ${r.skipped} image${r.skipped > 1 ? "s" : ""} without a prompt`, "warn");
  } catch (e) { fail(e); }
  finally { submitting = false; updateHint(); }
}
$("#form").addEventListener("submit", (e) => e.preventDefault());
$("#run-btn").addEventListener("click", () => submit(true));
$("#queue-btn").addEventListener("click", () => submit(false));
document.addEventListener("keydown", (e) => {
  if (e.key === "Enter" && (e.metaKey || e.ctrlKey) && !e.repeat) {
    e.preventDefault();
    submit(true);
  }
});
