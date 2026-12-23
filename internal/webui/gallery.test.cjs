// Browser regression tests. Run with Node and Playwright's Chromium installed:
// node --test internal/webui/gallery.test.cjs
const { test } = require("node:test");
const assert = require("node:assert/strict");
const { existsSync } = require("node:fs");
const path = require("node:path");
const { chromium } = require("playwright");

async function webApp(t) {
  const executablePath = process.env.CHROMIUM_PATH ||
    (!existsSync(chromium.executablePath()) && existsSync("/usr/bin/chromium") ? "/usr/bin/chromium" : undefined);
  const browser = await chromium.launch({ executablePath });
  t.after(() => browser.close());
  const page = await browser.newPage({ viewport: { width: 1280, height: 800 } });
  page.setDefaultTimeout(5000);
  const errors = [];
  page.on("pageerror", e => errors.push(e.message));
  t.after(() => assert.deepEqual(errors, []));
  await page.addInitScript(() => {
    window.EventSource = class { constructor() { window.stream = this; } };
  });
  const history = [];
  let beforePage;
  await page.route("http://localhost/**", async route => {
    const { pathname, searchParams } = new URL(route.request().url());
    if (pathname === "/api/auth") return route.fulfill({ json: {} });
    if (pathname === "/api/history") {
      const offset = Number(searchParams.get("offset"));
      const model = searchParams.get("model");
      if (beforePage) await beforePage(offset);
      const rows = history.filter(it => !model || it.model_id === model);
      return route.fulfill({ json: { total: rows.length, items: rows.slice(offset, offset + Number(searchParams.get("limit"))) } });
    }
    if (pathname.startsWith("/api/models/")) return route.fulfill({ json: { fields: [], values: {} } });
    const file = pathname.startsWith("/files/") ? "icon.svg" : pathname === "/" ? "index.html" : pathname.slice(1);
    return route.fulfill({ path: path.join(__dirname, "static", file) });
  });
  await page.goto("http://localhost/");
  await page.waitForFunction(() => !!window.stream);
  async function finish(count, model = "a") {
    for (let i = 0; i < count; i++) {
      const id = String(history.length);
      history.unshift({ id, image: "/files/" + id, prompt: id, model_id: model, model });
    }
    await page.evaluate(row => window.stream.onmessage({ data: JSON.stringify({
      models: [{ id: "a", name: "A" }], queue: [], engine: { state: "ready" },
      recent: [{ id: row.id, model_id: row.model_id, outputs: [row.image] }],
    }) }), history[0]);
  }
  const loaded = n => page.waitForFunction(n => document.querySelector("#gallery").childElementCount === n, n);
  return { page, finish, history, loaded, onPage(fn) { beforePage = fn; } };
}

test("completed jobs preserve loaded pages, thumbnails, scroll position and the open result", async t => {
  const { page, finish, history, loaded, onPage } = await webApp(t);
  await finish(280);
  await loaded(48);
  for (const n of [96, 144, 192, 240]) {
    await page.click("#more-btn");
    await loaded(n);
  }
  const tile = page.locator('#gallery button[title="120"]');
  await tile.evaluate(el => el.scrollIntoView({ block: "center" }));
  const original = await tile.elementHandle();
  const y = (await tile.boundingBox()).y;
  await tile.click();
  const image = () => page.getAttribute("#lb-img", "src");
  assert.equal(await image(), "/files/120");
  await finish(1);
  await loaded(241);
  await finish(57);
  await loaded(298);
  assert.equal(await image(), "/files/120");
  assert.equal(await original.evaluate(el => el.isConnected), true);
  assert.ok(Math.abs((await tile.boundingBox()).y - y) < 2, "visible image moved");
  await page.click("#lb-next");
  assert.equal(await image(), "/files/119");
  await page.click("#lb-close");
  await tile.click();
  assert.equal(await image(), "/files/120");
  await page.click("#lb-close");

  // The server has a new output by the time it reads the requested offset.
  onPage(async offset => {
    if (offset) {
      onPage(null);
      await finish(1);
    }
  });
  await page.click("#more-btn");
  await loaded(339);
  assert.deepEqual(await page.locator("#gallery button").evaluateAll(els => els.map(el => el.title)), history.map(it => it.id));
  assert.ok(await page.isHidden("#more-btn"));
  await page.click('[data-scope="all"]');
  await loaded(48);
  await finish(1, "b");
  await loaded(49);
  await page.click('[data-scope="model"]');
  await loaded(48);
  assert.equal(await page.locator("#gallery button").first().getAttribute("title"), history[1].id);
});

test("successive results keep the visible row in place on a narrow screen", async t => {
  const { page, finish, loaded } = await webApp(t);
  await page.setViewportSize({ width: 390, height: 800 });
  await finish(120);
  await loaded(48);
  await page.click("#more-btn");
  await loaded(96);
  const anchor = await page.locator("#gallery").evaluate(grid => {
    grid.children[61].scrollIntoView({ block: "center" });
    const tile = Array.from(grid.children).find(el => el.getBoundingClientRect().bottom > 0);
    return { title: tile.title, top: tile.getBoundingClientRect().top };
  });
  const tile = page.locator('#gallery button[title="' + anchor.title + '"]');
  for (let i = 1; i <= 5; i++) {
    await finish(1);
    await loaded(96 + i);
    assert.ok(Math.abs((await tile.boundingBox()).y - anchor.top) < 2);
  }
});

test("the remove icon is centered on input and mask thumbnails", async t => {
  const { page } = await webApp(t);
  await page.evaluate(() => {
    S.uploads = { photo: { url: "/files/1" }, mask: { url: "/files/2" } };
    const f = { id: "img", label: "Photo", modes: ["single", "batch"] };
    document.querySelector("#form").append(
      ...f.modes.map(mode => imageField(f, { mode, uploads: ["photo"] })),
      maskField({ id: "mask", label: "Mask" }, "mask"));
  });
  for (const width of [390, 1280]) {
    await page.setViewportSize({ width, height: 800 });
    const offsets = await page.locator(".thumb .x").evaluateAll(buttons => buttons.map(b => {
      const box = b.getBoundingClientRect(), icon = b.firstChild.getBoundingClientRect();
      return [icon.left + icon.width / 2 - box.left - box.width / 2, icon.top + icon.height / 2 - box.top - box.height / 2];
    }));
    assert.deepEqual(offsets, [[0, 0], [0, 0], [0, 0]]);
  }
});

test("media references keep their order and reset together", async t => {
  const { page } = await webApp(t);
  await page.evaluate(() => {
    const fields = ["video", "audio"].map(type => ({
      id: type, type, label: type, modes: ["multi_ref"], max_refs: 16,
    }));
    S.detail = { fields };
    S.values = { video: { mode: "multi_ref", uploads: ["v"] }, audio: { mode: "multi_ref", uploads: ["a", "b"] } };
    for (const id of ["v", "a", "b"]) S.uploads[id] = { name: id, url: "/files/" + id };
    renderForm();
  });
  assert.equal(await page.locator("#form video").count(), 1);
  assert.equal(await page.locator("#form audio").count(), 2);
  const tracks = page.locator(".thumb.media small");
  await tracks.nth(2).dragTo(tracks.nth(1));
  assert.deepEqual(await page.evaluate(() => S.values.audio.uploads), ["b", "a"]);
  await page.click("#clear-files");
  assert.equal(await page.locator(".thumb.media").count(), 0);
  assert.ok(await page.isHidden("#clear-files"));
});

test("checked outputs become a batch in check order without importing settings", async t => {
  const { page, finish, loaded } = await webApp(t);
  await finish(65);
  await loaded(48);
  await page.route("**/api/history/inputs", route => {
    const ids = route.request().postDataJSON().ids;
    return route.fulfill({ json: ids.map(id => ({ id: "input" + id, url: "/files/" + id, name: id })) });
  });
  await page.evaluate(() => {
    S.detail = { fields: [{ type: "image", label: "Image", id: "img", modes: ["single", "batch"] },
      { type: "mask", label: "Mask", id: "mask", for: "img" }] };
    S.values = { img: { mode: "single", uploads: ["old"] }, mask: "m", prompt: "keep this", seed: 42 };
    S.uploads = { old: { url: "/files/old" }, m: { url: "/files/m" } };
    renderForm();
  });
  const check = id => page.locator('.gallery-tile[title="' + id + '"] input');
  await check(42).check();
  assert.ok(await page.isHidden("#lightbox"));
  await page.click("#more-btn");
  await loaded(65);
  await check(7).check();
  await finish(1);
  await loaded(66);
  assert.ok(await check(42).isChecked() && await check(7).isChecked());
  await check(58).check();
  await page.click("#gallery-use");
  await page.waitForFunction(() => S.values.img.mode === "batch");
  assert.deepEqual(await page.evaluate(() => S.values), {
    img: { mode: "batch", uploads: ["input42", "input7", "input58"], per_image: {} },
    mask: "", prompt: "keep this", seed: 42,
  });
  assert.ok(await page.isHidden("#gallery-actions"));
  assert.equal(await page.locator("#gallery input:checked").count(), 0);
});

test("gallery deletion requires confirmation and only deletes checked files", async t => {
  const { page, history, finish, loaded } = await webApp(t);
  await page.setViewportSize({ width: 320, height: 740 });
  await finish(6);
  await loaded(6);
  const requests = [];
  await page.route("**/api/history/delete", route => {
    const ids = route.request().postDataJSON().ids;
    requests.push(ids);
    for (const id of ids) history.splice(history.findIndex(it => it.id === id), 1);
    return route.fulfill({ json: { deleted: ids.length } });
  });
  const boxes = page.locator("#gallery input");
  await boxes.nth(1).check();
  await page.click("#gallery-all");
  assert.equal(await page.locator("#gallery input:checked").count(), 6);
  await page.click("#gallery-clear");
  await boxes.nth(1).check();
  await boxes.nth(4).check();
  assert.equal(await page.evaluate(() => document.documentElement.scrollWidth), 320);
  page.once("dialog", dialog => dialog.dismiss());
  await page.click("#gallery-delete");
  assert.equal(requests.length, 0);
  assert.equal(await page.textContent("#gallery-count"), "2 selected");
  page.once("dialog", dialog => dialog.accept());
  await page.click("#gallery-delete");
  await loaded(4);
  assert.deepEqual(requests, [["4", "1"]]);
  assert.ok(await page.isHidden("#gallery-actions"));
  await boxes.first().check();
  await page.click('[data-scope="all"]');
  await page.waitForFunction(() => !document.querySelector("#gallery input:checked"));
  assert.ok(await page.isHidden("#gallery-actions"));
});

test("replace an image at the reference limit without shifting later slots", async t => {
  const { page } = await webApp(t);
  await page.evaluate(() => {
    const field = { id: "refs", label: "References", type: "image", modes: ["multi_ref"], max_refs: 3 };
    S.detail = { fields: [field] };
    S.values = { refs: { mode: "multi_ref", uploads: ["a", "b", "c"] } };
    for (const id of S.values.refs.uploads) S.uploads[id] = { id, name: id, url: "/files/" + id };
    renderForm();
  });
  const ids = () => page.evaluate(() => S.values.refs.uploads);
  async function replace(slot) {
    const chooser = page.waitForEvent("filechooser");
    await page.getByRole("button", { name: "Replace reference " + slot }).click();
    const picker = await chooser;
    assert.equal(picker.isMultiple(), false);
    await picker.setFiles({ name: "replacement.png", mimeType: "image/png", buffer: Buffer.from("mock") });
    await page.waitForFunction(() => pendingInputs.size === 0);
  }
  await page.route("**/api/uploads", route => route.fulfill({ json: { id: "new", url: "/files/new" } }));
  await replace(1);
  assert.deepEqual(await ids(), ["new", "b", "c"]);
  assert.deepEqual(await page.locator(".ref-number").allTextContents(), ["1", "2", "3"]);
  assert.equal(await page.evaluate(() => "a" in S.uploads), false);
  await page.setViewportSize({ width: 390, height: 800 });
  await page.route("**/api/uploads", route => route.fulfill({ status: 400, json: { error: "Bad image" } }));
  await replace(2);
  assert.deepEqual(await ids(), ["new", "b", "c"]);
  assert.ok(await page.getByText("Bad image").isVisible());
  await page.route("**/api/uploads", route => route.fulfill({ json: { id: "second", url: "/files/second" } }));
  await replace(2);
  assert.deepEqual(await ids(), ["new", "second", "c"]);
});
