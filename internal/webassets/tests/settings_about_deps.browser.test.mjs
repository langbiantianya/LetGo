// Web 设置页「关于 → 开源依赖」的端到端测试。
// 用无依赖的 Node + Chrome headless（CDP 协议）加载真实 index.html、settings.js、
// ui.js 与共享 locales/*.json，仅把 api.js 换成内存数据桩，验证：
//   - 关于页签展示分组、依赖名称、开源协议与可跳转的官网/仓库地址；
//   - 链接均带 target=_blank 与 rel=noopener noreferrer，href 与展示地址一致；
//   - 文案全部来自共享语言包，不残留 i18n key；
//   - Web 端清单与桌面端 internal/ui/about_deps.go 的名称/地址/协议一致。
//
// 运行方式：node --test internal/webassets/tests/settings_about_deps.browser.test.mjs
// 需要环境里有 google-chrome（或 CHROME_BIN 指定的 Chrome 可执行文件）。

import test from 'node:test';
import assert from 'node:assert/strict';
import http from 'node:http';
import net from 'node:net';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { spawn } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const HERE = path.dirname(fileURLToPath(import.meta.url));
const ROOT = path.resolve(HERE, '..', '..', '..');
const DIST = path.join(ROOT, 'internal', 'webassets', 'dist');
const LOCALES = path.join(ROOT, 'locales');
const CHROME_BIN = process.env.CHROME_BIN || 'google-chrome';

const EXPECTED_GROUPS = [
  'settingsAboutDepsGroupUI',
  'settingsAboutDepsGroupNet',
  'settingsAboutDepsGroupCore',
  'settingsAboutDepsGroupAssets',
];

const API_STUB = `
const API = {
  onUnauthorized: () => {},
  loadToken: () => 'test-token',
  storeToken: () => {},
  me: async () => ({ username: 'tester' }),
  authMethods: async () => [],
  oauthProbe: async () => false,
  call: async (method) => {
    if (method === 'list') return { tasks: [] };
    if (method === 'get_settings') return { language: 'zh-Hans' };
    if (method === 'save_settings') return {};
    if (method === 'is_preparing') return { preparing: false };
    return {};
  },
  versionInfo: async () => ({ version: 'test', commit: 'abc', date: '2026-12-30' }),
  logTail: async () => ({ unset: true }),
  openStream: (onMessage, signal, onOpen) => new Promise(() => {
    if (onOpen) onOpen();
  }),
};
`;

let server;
let chrome;
let cdp;
let profileDir;

function freePort() {
  return new Promise((resolve, reject) => {
    const s = net.createServer();
    s.on('error', reject);
    s.listen(0, '127.0.0.1', () => {
      const p = s.address().port;
      s.close(() => resolve(p));
    });
  });
}

class CDPClient {
  constructor(wsUrl) {
    this.seq = 0;
    this.pending = new Map();
    this.ws = new WebSocket(wsUrl);
    this.ready = new Promise((resolve, reject) => {
      this.ws.addEventListener('open', resolve, { once: true });
      this.ws.addEventListener('error', reject, { once: true });
    });
    this.ws.addEventListener('message', (ev) => {
      const msg = JSON.parse(typeof ev.data === 'string' ? ev.data : Buffer.from(ev.data).toString());
      if (msg.id && this.pending.has(msg.id)) {
        const { resolve, reject } = this.pending.get(msg.id);
        this.pending.delete(msg.id);
        if (msg.error) reject(new Error(JSON.stringify(msg.error)));
        else resolve(msg.result);
      }
    });
  }

  send(method, params = {}) {
    const id = ++this.seq;
    return new Promise((resolve, reject) => {
      this.pending.set(id, { resolve, reject });
      this.ws.send(JSON.stringify({ id, method, params }));
    });
  }

  async eval(expression) {
    const res = await this.send('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true });
    if (res.exceptionDetails) {
      throw new Error('页面脚本异常: ' + JSON.stringify(res.exceptionDetails).slice(0, 600));
    }
    return res.result ? res.result.value : undefined;
  }

  close() { this.ws.close(); }
}

test.before(async () => {
  server = http.createServer((req, res) => {
    const u = decodeURIComponent(req.url.split('?')[0]);
    if (u === '/' || u === '/index.html') {
      res.writeHead(200, { 'content-type': 'text/html; charset=utf-8' });
      fs.createReadStream(path.join(DIST, 'index.html')).pipe(res);
      return;
    }
    if (u === '/js/api.js') {
      res.writeHead(200, { 'content-type': 'text/javascript; charset=utf-8' });
      res.end(API_STUB);
      return;
    }
    const file = u.startsWith('/locales/')
      ? path.join(LOCALES, u.slice('/locales/'.length))
      : path.join(DIST, u);
    if (!file.startsWith(DIST) && !file.startsWith(LOCALES)) {
      res.writeHead(403); res.end(); return;
    }
    if (!fs.existsSync(file) || !fs.statSync(file).isFile()) {
      res.writeHead(404); res.end(); return;
    }
    const ext = path.extname(file);
    const type = ext === '.html' ? 'text/html; charset=utf-8'
      : ext === '.css' ? 'text/css; charset=utf-8'
        : ext === '.json' ? 'application/json; charset=utf-8'
          : ext === '.svg' ? 'image/svg+xml' : 'text/javascript; charset=utf-8';
    res.writeHead(200, { 'content-type': type });
    fs.createReadStream(file).pipe(res);
  });
  await new Promise((r) => server.listen(0, '127.0.0.1', r));

  const debugPort = await freePort();
  profileDir = fs.mkdtempSync(path.join(os.tmpdir(), 'letgo-about-test-'));
  chrome = spawn(CHROME_BIN, [
    '--headless=new', '--no-sandbox', '--disable-gpu', '--disable-dev-shm-usage',
    '--no-first-run', '--no-default-browser-check', '--window-size=1280,900',
    `--remote-debugging-port=${debugPort}`, `--user-data-dir=${profileDir}`,
    'about:blank',
  ], { stdio: 'ignore', detached: true });

  let wsUrl = null;
  for (let i = 0; i < 80; i++) {
    try {
      const list = await (await fetch(`http://127.0.0.1:${debugPort}/json/list`)).json();
      const page = list.find((t) => t.type === 'page');
      if (page) { wsUrl = page.webSocketDebuggerUrl; break; }
    } catch { /* Chrome 尚未就绪 */ }
    await new Promise((r) => setTimeout(r, 100));
  }
  assert.ok(wsUrl, '未能在限定时间内连上 Chrome DevTools');
  cdp = new CDPClient(wsUrl);
  await cdp.ready;
  await cdp.send('Page.enable');
  await cdp.send('Runtime.enable');
  await cdp.send('Emulation.setDeviceMetricsOverride', { width: 1280, height: 900, deviceScaleFactor: 1, mobile: false });
  await cdp.send('Page.navigate', { url: `http://127.0.0.1:${server.address().port}/index.html` });
  for (let i = 0; i < 80; i++) {
    const ready = await cdp.eval(`typeof App !== 'undefined' && typeof SettingsPage !== 'undefined'`);
    if (ready) break;
    await new Promise((r) => setTimeout(r, 100));
  }
  await cdp.eval(`localStorage.clear(); localStorage.setItem('letgo.lang', 'zh-Hans'); App.setLanguage('zh-Hans')`);
  await cdp.eval(`SettingsPage.open()`);
  for (let i = 0; i < 50; i++) {
    const ready = await cdp.eval(`document.querySelectorAll('#settings-tabs .tab-btn').length > 0`);
    if (ready) break;
    await new Promise((r) => setTimeout(r, 50));
  }
  await cdp.eval(`(() => {
    const label = I18n.t('settingsTabAbout');
    const btn = Array.from(document.querySelectorAll('#settings-tabs .tab-btn')).find((b) => b.textContent === label);
    if (!btn) throw new Error('missing about tab');
    btn.click();
  })()`);
  for (let i = 0; i < 50; i++) {
    const ready = await cdp.eval(`!!document.querySelector('#view-settings .pane.active .about-deps')`);
    if (ready) break;
    await new Promise((r) => setTimeout(r, 50));
  }
});

test.after(async () => {
  if (cdp) cdp.close();
  if (chrome && chrome.pid) {
    try { process.kill(-chrome.pid, 'SIGKILL'); } catch { try { chrome.kill('SIGKILL'); } catch { /* 已退出 */ } }
  }
  if (server) server.close();
  if (profileDir) {
    try { fs.rmSync(profileDir, { recursive: true, force: true }); } catch { /* 忽略清理失败 */ }
  }
});

test('关于页展示开源依赖、协议与可用链接，并与桌面端清单一致', async () => {
  const data = await cdp.eval(`(() => {
    const box = document.querySelector('#view-settings .pane.active .about-deps');
    if (!box) return null;
    const link = box.querySelector('.about-deps-gomod');
    return {
      heading: box.querySelector('h4')?.textContent || '',
      desc: box.querySelector('.about-deps-desc')?.textContent || '',
      gomod: {
        text: link?.textContent || '',
        href: link?.getAttribute('href') || '',
        target: link?.getAttribute('target') || '',
        rel: link?.getAttribute('rel') || '',
      },
      groups: Array.from(box.querySelectorAll('.about-deps-group')).map((g) => ({
        title: g.querySelector('.about-deps-group-title')?.textContent || '',
        items: Array.from(g.querySelectorAll('.about-dep')).map((d) => {
          const a = d.querySelector('.about-dep-url');
          return {
            name: d.querySelector('.about-dep-name')?.textContent || '',
            license: d.querySelector('.about-dep-license')?.textContent || '',
            url: a?.textContent || '',
            href: a?.getAttribute('href') || '',
            target: a?.getAttribute('target') || '',
            rel: a?.getAttribute('rel') || '',
          };
        }),
      })),
    };
  })()`);
  assert.ok(data, '关于页缺少 .about-deps 区块');

  const expectedText = await cdp.eval(`({
    heading: I18n.t('settingsAboutDepsLabel'),
    desc: I18n.t('settingsAboutDepsDesc'),
    gomod: I18n.t('settingsAboutDepsGoModLink'),
    groups: ${JSON.stringify(EXPECTED_GROUPS)}.map((k) => I18n.t(k)),
  })`);
  assert.equal(data.heading, expectedText.heading);
  assert.equal(data.desc, expectedText.desc);
  assert.equal(data.gomod.text, expectedText.gomod);
  assert.ok(data.gomod.href.startsWith('https://'), 'go.mod link should be absolute https');
  assert.equal(data.gomod.target, '_blank');
  assert.ok(data.gomod.rel.includes('noopener'), 'go.mod link should use rel=noopener');
  assert.deepEqual(data.groups.map((g) => g.title), expectedText.groups);

  const items = data.groups.flatMap((g) => g.items);
  assert.equal(items.length, 18, '应列出全部直接依赖与内嵌资源');
  const seenNames = new Set();
  for (const item of items) {
    assert.ok(item.name.trim(), '依赖名称不能为空');
    assert.ok(item.license.trim(), `依赖 ${item.name} 缺少开源协议`);
    assert.ok(item.url.startsWith('https://'), `依赖 ${item.name} 的地址应为 https`);
    assert.equal(item.href, item.url, `依赖 ${item.name} 的 href 应与展示地址一致`);
    assert.equal(item.target, '_blank');
    assert.ok(item.rel.includes('noopener') && item.rel.includes('noreferrer'), `依赖 ${item.name} 链接缺少 rel 保护`);
    assert.ok(!seenNames.has(item.name), `依赖名称重复: ${item.name}`);
    seenNames.add(item.name);
  }
  const byName = new Map(items.map((i) => [i.name, i]));
  assert.equal(byName.get('MyGo')?.license, 'MIT');
  assert.equal(byName.get('gRPC')?.license, 'Apache-2.0');
  assert.equal(byName.get('anacrolix/torrent')?.license, 'MPL-2.0');
  assert.equal(byName.get('LXGW Marker Gothic · 霞鹜漫黑')?.license, 'OFL-1.1');
  assert.equal(byName.get('Lucide Icons')?.license, 'ISC');

  const paneText = await cdp.eval(`document.querySelector('#view-settings .pane.active').innerText`);
  assert.ok(!/settingsAboutDeps[A-Z]/.test(paneText), '不应残留未翻译的 settingsAboutDeps* key');

  // 与桌面端清单保持一致：名称、地址、协议都必须能在 about_deps.go 中找到。
  const goDeps = fs.readFileSync(path.join(ROOT, 'internal', 'ui', 'about_deps.go'), 'utf8');
  for (const item of items) {
    assert.ok(goDeps.includes(`Name: "${item.name}"`), `桌面端 about_deps.go 缺少依赖 ${item.name}`);
    assert.ok(goDeps.includes(`URL: "${item.url}"`), `桌面端 about_deps.go 缺少地址 ${item.url}`);
    assert.ok(goDeps.includes(`License: "${item.license}"`), `桌面端 about_deps.go 缺少协议 ${item.license}`);
  }
});
