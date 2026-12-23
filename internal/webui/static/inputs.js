"use strict";

// One upload per field at a time. A slow response must not repopulate a
// cleared form or attach a previous model's files to a new model.
const pendingInputs = new Map();

function resetFiles() {
  for (const controller of pendingInputs.values()) controller.abort();
  pendingInputs.clear();
  S.uploads = {};
}

function isMediaField(f) {
  return ["image", "audio", "video"].includes(f.type);
}

function hasFiles() {
  return pendingInputs.size || S.detail?.fields.some((f) =>
    isMediaField(f) ? S.values[f.id]?.uploads?.length : f.type === "mask" && S.values[f.id]);
}

const clearFiles = h("button", {
  id: "clear-files", class: "btn ghost small", type: "button", hidden: true, text: "Remove all input files",
});
clearFiles.addEventListener("click", () => {
  resetFiles();
  for (const f of S.detail.fields) {
    if (isMediaField(f)) S.values[f.id] = { mode: S.values[f.id]?.mode || f.modes[0], uploads: [] };
    if (f.type === "mask") S.values[f.id] = "";
  }
  renderForm();
});

function fileLimit(f, mode) {
  if (mode === "batch") return Infinity;
  return mode === "multi_ref" ? f.max_refs || 1 : 1;
}

function selectImages(f, mode, ids) {
  const uploads = ids.slice(0, fileLimit(f, mode));
  const per_image = {};
  const prev = S.values[f.id] || {};
  for (const id of uploads) {
    if (prev.per_image?.[id]) per_image[id] = prev.per_image[id];
  }
  const retained = new Set(uploads);
  for (const id of prev.uploads || []) if (!retained.has(id)) delete S.uploads[id];
  set(f.id, { mode, uploads, per_image }, true);
}

async function addFiles(f, files, fromGallery = false, replaceId = null) {
  if (!files.length) return;
  if (pendingInputs.has(f.id)) return toast("An upload is already in progress.", "warn");
  const mask = f.type === "mask";
  const mode = mask ? "single" : S.values[f.id]?.mode || f.modes[0];
  if (replaceId !== null && (mode !== "multi_ref" || f.type !== "image" || !S.values[f.id]?.uploads?.includes(replaceId))) return;
  const available = replaceId !== null ? 1 : fileLimit(f, mode) - (mode === "single" ? 0 : S.values[f.id]?.uploads?.length || 0);
  if (files.length > available) {
    toast("This input accepts up to " + fileLimit(f, mode) + " file(s).", "warn");
    files = files.slice(0, Math.max(0, available));
  }
  if (!files.length) return;
  const controller = new AbortController();
  const { signal } = controller;
  pendingInputs.set(f.id, controller);
  updateHint();
  const added = [];
  try {
    for (const file of files) {
      try {
        const form = new FormData();
        if (!fromGallery) {
          form.append("file", file);
          form.append("kind", f.type);
        }
        const path = fromGallery ? "/api/outputs/" + file.id + "/input?kind=" + encodeURIComponent(f.type) : "/api/uploads";
        const item = await api(path, { method: "POST", form: fromGallery ? undefined : form, signal });
        if (signal.aborted) return;
        added.push(item);
      } catch (e) {
        if (signal.aborted || e instanceof AuthError) return;
        fail(e);
      }
    }
    if (!added.length) return;
    if (replaceId !== null) {
      // Follow the original upload if it moved, and never restore a removed slot.
      const current = S.values[f.id];
      const index = current?.uploads?.indexOf(replaceId) ?? -1;
      if (index < 0 || current.mode !== mode) return;
      const ids = [...current.uploads];
      ids[index] = added[0].id;
      S.uploads[added[0].id] = added[0];
      selectImages(f, mode, ids);
      return true;
    }
    for (const item of added) S.uploads[item.id] = item;
    if (mask) {
      delete S.uploads[S.values[f.id]];
      set(f.id, added[0].id, true);
    } else {
      const keep = mode === "single" ? [] : S.values[f.id]?.uploads || [];
      selectImages(f, mode, [...keep, ...added.map((item) => item.id)]);
    }
    return true;
  } finally {
    if (pendingInputs.get(f.id) === controller) {
      pendingInputs.delete(f.id);
      updateHint();
    }
  }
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
        if (pendingInputs.has(f.id)) return toast("Wait for the upload to finish.", "warn");
        selectImages(f, m, v.uploads);
      },
    }))));
  }
  const media = f.type === "video" || f.type === "audio";
  const accept = media ? f.type + "/*" : "image/png,image/jpeg,image/webp";
  const input = h("input", { type: "file", accept, multiple: multi });
  const drop = h("label", { class: "drop" }, icon("upload"),
    h("span", { text: media ? "Add " + f.type + " — tap or drop here" : multi ? "Add images — tap or drop here" : v.uploads.length ? "Replace image" : "Add an image — tap or drop here" }), input);
  const add = (files) => addFiles(f, [...files]);
  input.addEventListener("change", () => { add(input.files); input.value = ""; });
  drop.addEventListener("dragover", (e) => { e.preventDefault(); drop.classList.add("over"); });
  drop.addEventListener("dragleave", () => drop.classList.remove("over"));
  drop.addEventListener("drop", (e) => { e.preventDefault(); drop.classList.remove("over"); add(e.dataTransfer.files); });
  const batch = v.mode === "batch";
  const references = f.type === "image" && v.mode === "multi_ref";
  const thumbs = h("div", { class: "thumbs" + (batch ? " batch" : "") }, ...v.uploads.map((id, index) => {
    const u = S.uploads[id] || { url: "" };
    const kids = [media ? h(f.type, { controls: true, preload: "metadata", src: u.url }) : h("img", { src: u.url ? u.url + "?w=256" : "", loading: "lazy", draggable: "false", alt: u.name || "" }),
      h("button", { class: "x", type: "button", title: "Remove", onclick: () => {
        selectImages(f, v.mode, v.uploads.filter((x) => x !== id));
      } }, icon("x"))];
    if (references) {
      kids.push(h("span", { class: "ref-number", text: index + 1 }),
        h("button", { type: "button", class: "replace-ref", text: "Replace",
          "aria-label": "Replace reference " + (index + 1),
          onclick: () => {
            const picker = h("input", { type: "file", accept });
            picker.onchange = () => addFiles(f, [...picker.files], false, id);
            picker.click();
          },
        }));
    }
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
    if (media) kids.push(h("small", { text: (index + 1) + ". " + u.name }));
    const item = h("div", { class: "thumb" + (media ? " media" : ""), draggable: String(multi) }, ...kids);
    if (multi) {
      const key = "application/x-crucible-reference";
      item.addEventListener("dragstart", e => e.dataTransfer.setData(key, id));
      item.addEventListener("dragover", e => e.preventDefault());
      item.addEventListener("drop", e => {
        e.preventDefault();
        if (references && e.dataTransfer.files.length) {
          if (e.dataTransfer.files.length > 1) return toast("Drop one image to replace this reference.", "warn");
          return addFiles(f, [...e.dataTransfer.files], false, id);
        }
        const ids = [...v.uploads];
        const from = ids.indexOf(e.dataTransfer.getData(key));
        if (from < 0 || from === index) return;
        ids.splice(index, 0, ...ids.splice(from, 1));
        selectImages(f, v.mode, ids);
      });
    }
    return item;
  }));
  return wrap(f, label(f), ...children, v.uploads.length ? thumbs : "", drop);
}

function maskField(f, v) {
  const input = h("input", { type: "file", accept: "image/png,image/jpeg,image/webp" });
  input.addEventListener("change", () => { addFiles(f, [...input.files]); input.value = ""; });
  const u = v && S.uploads[v];
  return wrap(f, label(f),
    u ? h("div", { class: "thumbs" }, h("div", { class: "thumb" }, h("img", { src: u.url + "?w=256", alt: "" }),
      h("button", { class: "x", type: "button", title: "Remove", onclick: () => { delete S.uploads[v]; set(f.id, "", true); } }, icon("x")))) : "",
    h("label", { class: "drop" }, icon("upload"), h("span", { text: u ? "Replace mask" : "Add a mask image (white is changed)" }), input));
}
