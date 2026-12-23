"use strict";

// ---------- gallery ----------

for (const b of document.querySelectorAll(".seg [data-scope]")) {
  b.classList.toggle("on", b.dataset.scope === S.scope);
  b.addEventListener("click", () => {
    if (S.scope === b.dataset.scope) return;
    S.scope = b.dataset.scope;
    store.set("scope", S.scope);
    for (const x of document.querySelectorAll(".seg [data-scope]")) x.classList.toggle("on", x === b);
    loadGallery("reset");
  });
}

const galleryPageSize = 48;
let galleryView;

// Serialize pagination and live updates within one filter. Changing filters
// starts a new queue immediately, even if the previous request is slow.
function loadGallery(mode) {
  if (mode === "reset") {
    galleryView?.controller.abort();
    galleryView = { model: S.scope === "model" ? S.modelId || "" : "",
      selected: new Map(), controller: new AbortController(), tail: Promise.resolve(), initial: true };
    updateSelection();
  }
  const view = galleryView;
  if (view[mode]) return view[mode];
  const task = view.tail.then(async () => {
    // Coalesce events arriving during a fetch into one follow-up refresh.
    if (mode === "refresh") delete view.refresh;
    if (view !== galleryView) return;
    try {
      await updateGallery(view, mode === "more");
    } catch (e) {
      if (view === galleryView) fail(e);
    } finally {
      if (mode !== "refresh") delete view[mode];
    }
  });
  view[mode] = view.tail = task;
  return task;
}

async function readGallery(view, offset, limit = galleryPageSize) {
  const page = await api(`/api/history?model=${encodeURIComponent(view.model)}&offset=${offset}&limit=${limit}`,
    { signal: view.controller.signal });
  view.controller.signal.throwIfAborted();
  return page;
}

async function updateGallery(view, more) {
  // If a new result shifted the requested offset, catch up at the front
  // before retrying Load more. Never append an overlapping page.
  if (more && !view.initial) {
    const page = await readGallery(view, S.gallery.length);
    if (page.total === S.galleryTotal) {
      S.gallery.push(...page.items);
      $("#gallery").append(...page.items.map(galleryTile));
      updateGalleryControls();
      return;
    }
  }
  const { items, total } = await readGallery(view, 0);
  const added = total - S.galleryTotal;
  const matches = () => !view.initial && S.gallery.length && added >= 0 && items[added]?.id === S.gallery[0].id;
  // On reconnect even a whole page might be new. Read only up to the
  // previous first ID. If it moved or disappeared, recover the loaded depth.
  const depth = view.initial ? 0 : Math.min(total, S.gallery.length + Math.max(0, added));
  while (!matches() && items.length < depth) {
    const end = items.length <= added ? added + 1 : depth;
    const page = await readGallery(view, items.length, Math.min(200, end - items.length));
    if (page.total !== total) return updateGallery(view, more);
    if (!page.items.length) throw new Error("Incomplete gallery page");
    items.push(...page.items);
  }
  if (matches()) {
    if (added) prependGallery(view, items.slice(0, added));
  } else {
    const viewed = S.gallery[S.lightbox];
    S.gallery = items;
    if (view.selected.size) {
      const loaded = new Set(items.map(it => it.id));
      for (const id of view.selected.keys()) if (!loaded.has(id)) view.selected.delete(id);
    }
    $("#gallery").replaceChildren(...items.map(galleryTile));
    view.anchor = null;
    if (viewed) {
      S.lightbox = items.findIndex(it => it.id === viewed.id);
      if (S.lightbox < 0) closeLightbox();
    }
  }
  view.initial = false;
  S.galleryTotal = total;
  updateGalleryControls();
  if (more && S.gallery.length < total) await updateGallery(view, true);
}

function updateGalleryControls() {
  updateSelection();
  $("#gallery-empty").hidden = !S.gallery.length;
  $("#more-btn").hidden = S.gallery.length >= S.galleryTotal;
  if (S.lightbox >= 0) updateLightboxNav();
  if (S.state && !S.state.current) renderStage(S.state);
}

// Keep the same tile in view across successive completions, even when
// adding one item at a time eventually pushes it onto a different row.
function galleryAnchor(grid, previous) {
  if (grid.getBoundingClientRect().top >= 0) return null;
  const tiles = grid.children;
  for (const tile of [tiles[S.lightbox], previous]) {
    const rect = tile?.getBoundingClientRect();
    if (rect && rect.bottom > 0 && rect.top < innerHeight) return tile;
  }
  // Find the first visible row without scanning a long history.
  let lo = 0, hi = tiles.length;
  while (lo < hi) {
    const mid = Math.floor((lo + hi) / 2);
    if (tiles[mid].getBoundingClientRect().bottom <= 0) lo = mid + 1;
    else hi = mid;
  }
  return tiles[lo];
}

function prependGallery(view, items) {
  const grid = $("#gallery");
  view.anchor = galleryAnchor(grid, view.anchor);
  const top = view.anchor?.getBoundingClientRect().top;
  S.gallery = items.concat(S.gallery);
  if (S.lightbox >= 0) S.lightbox += items.length;
  grid.prepend(...items.map(galleryTile));
  if (view.anchor) window.scrollBy(0, view.anchor.getBoundingClientRect().top - top);
}

function galleryTile(it) {
  const view = galleryView;
  const title = it.prompt || it.model;
  const check = h("input", { type: "checkbox", "aria-label": "Select " + title, checked: view.selected.has(it.id),
    onchange: e => {
      if (view !== galleryView || view.busy) {
        e.target.checked = view.selected.has(it.id);
        return;
      }
      if (e.target.checked) view.selected.set(it.id, it);
      else view.selected.delete(it.id);
      updateSelection();
    },
  });
  const preview = h("button", {
    type: "button", title,
    onclick: () => openLightbox(S.gallery.indexOf(it)),
  }, isVideo(it.image)
    ? h("span", { class: "video-tile" }, icon("play"), it.model, "MP4")
    : h("img", { src: it.image + "?w=384", alt: it.prompt || it.model, loading: "lazy" }));
  return h("div", { class: "gallery-tile", title }, preview, h("label", { class: "gallery-check", title: "Select output" }, check));
}
$("#more-btn").addEventListener("click", () => loadGallery("more"));

// ---------- lightbox ----------

$("#lb-prev").append(icon("chevron-left"));
$("#lb-next").append(icon("chevron-right"));
$("#lb-close").append(icon("x"));

function openLightbox(i) {
  const it = S.gallery[i];
  if (!it) return;
  S.lightbox = i;
  $("#stage-video").pause();
  $("#lightbox").hidden = false;
  const video = isVideo(it.image);
  $("#lb-img").hidden = video;
  if (video) $("#lb-img").removeAttribute("src");
  else $("#lb-img").src = it.image;
  setVideo($("#lb-video"), video ? it.image : null);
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
  updateLightboxNav();
  $("#lb-input").hidden = !galleryInput(it);
}
function updateLightboxNav() {
  $("#lb-prev").disabled = S.lightbox === 0;
  $("#lb-next").disabled = S.lightbox >= S.galleryTotal - 1;
}
function closeLightbox() {
  $("#lightbox").hidden = true;
  setVideo($("#lb-video"), null);
  S.lightbox = -1;
}
$("#lb-close").addEventListener("click", closeLightbox);
$("#lb-prev").addEventListener("click", () => openLightbox(S.lightbox - 1));
$("#lb-next").addEventListener("click", async () => {
  if (S.lightbox >= S.gallery.length - 2 && S.gallery.length < S.galleryTotal) await loadGallery("more");
  if (S.lightbox !== -1) openLightbox(S.lightbox + 1);
});
$("#lightbox").addEventListener("click", (e) => { if (e.target.classList.contains("lb-image")) closeLightbox(); });
document.addEventListener("keydown", (e) => {
  if ($("#lightbox").hidden) return;
  if (e.key === "Escape") closeLightbox();
  if (e.target.tagName === "VIDEO") return;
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
    for (const f of S.detail?.fields || []) if (isMediaField(f) || f.type === "mask") keep[f.id] = S.values[f.id];
    if (S.gallery[S.lightbox]?.id !== it.id) return;
    if (r.model !== S.modelId || !S.detail) {
      if (!await selectModel(r.model, r.values)) return;
    } else {
      Object.assign(S.values, r.values, keep);
      renderForm();
    }
    closeLightbox();
    toast("Settings loaded into the form", "ok");
  } catch (e) { fail(e); }
});

function galleryInput(it) {
  const type = isVideo(it?.image) ? "video" : "image";
  return S.detail?.fields.find(f => f.type === type && f.bind !== "end_image" && visible(f));
}

$("#lb-input").addEventListener("click", async () => {
  const it = S.gallery[S.lightbox];
  const f = galleryInput(it);
  if (!it || !f) return;
  if (await addFiles(f, [it], true)) {
    closeLightbox();
    toast("Added as input", "ok");
  }
});

// Selection belongs to one gallery filter and follows check order across pages.
function updateSelection() {
  const n = galleryView.selected.size;
  const actions = $("#gallery-actions");
  actions.hidden = !n;
  $("#gallery-count").textContent = n + " selected";
  $("#gallery-all").hidden = n === S.gallery.length;
  for (const button of actions.querySelectorAll("button")) button.disabled = !!galleryView.busy;
}

function selectLoaded(all) {
  const { selected } = galleryView;
  if (!all) selected.clear();
  for (const [i, tile] of Array.from($("#gallery").children).entries()) {
    const it = S.gallery[i];
    if (all) selected.set(it.id, it);
    $("input", tile).checked = all;
  }
  updateSelection();
}

$("#gallery-all").onclick = () => selectLoaded(true);
$("#gallery-clear").onclick = () => selectLoaded(false);

$("#gallery-delete").onclick = async () => {
  const view = galleryView;
  const ids = [...view.selected.keys()];
  const files = ids.length === 1 ? "file" : "files";
  if (!ids.length || !confirm(`Permanently delete ${ids.length} selected ${files} from disk and history?`)) return;
  view.busy = true;
  updateSelection();
  try {
    await api("/api/history/delete", { method: "POST", body: { ids } });
    if (view === galleryView) selectLoaded(false);
  } catch (e) {
    fail(e);
  } finally {
    // A locked file can leave only part of a selection in history.
    if (view === galleryView) {
      await loadGallery("refresh");
      view.busy = false;
      updateSelection();
    }
  }
};

$("#gallery-use").onclick = async () => {
  const view = galleryView;
  const items = [...view.selected.values()];
  if (!items.length) return;
  const f = galleryInput(items[0]);
  if (!f) return toast("Choose a model with a matching image or video input.", "warn");
  if (items.some(it => galleryInput(it) !== f)) return toast("Select images or videos separately.", "warn");
  if (pendingInputs.size) return toast("Wait for the upload to finish.", "warn");
  const video = f.type === "video";
  let mode = f.modes[0];
  if (!video && items.length > 1) mode = f.modes.includes("batch") ? "batch" : "multi_ref";
  if (!f.modes.includes(mode)) return toast("Choose a model that supports batch images.", "warn");
  const keep = video ? S.values[f.id]?.uploads || [] : [];
  const limit = fileLimit(f, mode);
  if (items.length + keep.length > limit) return toast(`This input accepts up to ${limit} files.`, "warn");

  const controller = new AbortController();
  pendingInputs.set(f.id, controller);
  view.busy = true;
  updateSelection();
  updateHint();
  try {
    const added = await api("/api/history/inputs", { method: "POST", body: { ids: [...view.selected.keys()] }, signal: controller.signal });
    if (controller.signal.aborted || view !== galleryView) return;
    if (added.length !== items.length) throw new Error("Could not add the entire selection.");
    if (!video) {
      for (const mask of S.detail.fields.filter(m => m.type === "mask" && m.for === f.id)) {
        delete S.uploads[S.values[mask.id]];
        S.values[mask.id] = "";
      }
    }
    for (const item of added) S.uploads[item.id] = item;
    selectImages(f, mode, [...keep, ...added.map(item => item.id)]);
    selectLoaded(false);
    toast(`${added.length} selected · ${modeLabel[mode]}`, "ok");
    if (matchMedia("(max-width: 860px)").matches) $("#form-panel").scrollIntoView();
  } catch (e) {
    if (!controller.signal.aborted) fail(e);
  } finally {
    if (pendingInputs.get(f.id) === controller) pendingInputs.delete(f.id);
    view.busy = false;
    updateSelection();
    updateHint();
  }
};
