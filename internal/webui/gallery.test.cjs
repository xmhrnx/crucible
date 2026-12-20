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
