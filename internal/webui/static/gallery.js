"use strict";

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
    const viewed = S.gallery[S.lightbox];
    S.gallery = reset ? page.items : S.gallery.concat(page.items);
    S.galleryTotal = page.total;
    renderGallery(offset);
    if (viewed) {
      const index = S.gallery.findIndex((it) => it.id === viewed.id);
      if (index < 0) closeLightbox();
      else openLightbox(index);
    }
    if (S.state && !S.state.current) renderStage(S.state);
  } catch (e) { fail(e); }
}

function renderGallery(offset) {
  const grid = $("#gallery");
  if (!offset) grid.replaceChildren();
  // Appending another page should not re-fetch the previous thumbnails.
  // Videos load only when opened, not for every tile in the grid.
  grid.append(...S.gallery.slice(offset).map((it, i) => h("button", {
    type: "button", title: it.prompt || it.model, onclick: () => openLightbox(offset + i),
  }, isVideo(it.image)
    ? h("span", { class: "video-tile" }, icon("play"), it.model, "MP4")
    : h("img", { src: it.image + "?w=384", alt: it.prompt || it.model, loading: "lazy" }))));
  $("#gallery-empty").hidden = S.gallery.length > 0;
  $("#more-btn").hidden = S.gallery.length >= S.galleryTotal;
}
$("#more-btn").addEventListener("click", () => loadGallery(false));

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
  $("#lb-prev").disabled = i === 0;
  $("#lb-next").disabled = i >= S.galleryTotal - 1;
  const img = S.detail?.fields.find((f) => f.type === "image");
  $("#lb-input").hidden = !img || video;
}
function closeLightbox() {
  $("#lightbox").hidden = true;
  setVideo($("#lb-video"), null);
  S.lightbox = -1;
}
$("#lb-close").addEventListener("click", closeLightbox);
$("#lb-prev").addEventListener("click", () => openLightbox(S.lightbox - 1));
$("#lb-next").addEventListener("click", async () => {
  if (S.lightbox >= S.gallery.length - 2 && S.gallery.length < S.galleryTotal) await loadGallery(false);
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
    for (const f of S.detail?.fields || []) if (f.type === "image" || f.type === "mask") keep[f.id] = S.values[f.id];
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

$("#lb-input").addEventListener("click", async () => {
  const it = S.gallery[S.lightbox];
  const f = S.detail?.fields.find((x) => x.type === "image");
  if (!f || !it || isVideo(it.image)) return;
  if (await addFiles(f, [it], true)) {
    closeLightbox();
    toast("Added as the input image", "ok");
  }
});
