// Web 设置页「自适应并入下载 + 隐藏失效下载选项」的端到端测试。
// 用无依赖的 Node + Chrome headless（CDP 协议）加载真实 index.html、settings.js
// 与 ui.js，仅把 api.js 换成内存数据桩，断言页签集合与真实事件驱动的显隐/保存行为。
//
// 运行方式：node --test internal/webassets/tests/settings_adaptive.browser.test.mjs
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

const INITIAL_SETTINGS = {
  language: 'zh-Hans',
  default_save_dir: '/tmp/downloads',
  default_threads: 8,
  max_concurrent: 4,
  min_chunk_size: 4194304,
  max_retries: 5,
  stall_timeout_sec: 60,
  ftp_passive: true,
  prealloc: false,
  adaptive_enabled: false,
  adaptive_concurrency: true,
  adaptive_min_concurrency: 2,
  adaptive_max_concurrency: 16,
  adaptive_retry: true,
  multi_source: true,
  bandwidth_broker: false,
};

// /js/api.js 的替身：维护一份内存 settings，记录每次 save_settings 的完整负载。
const API_STUB = `
let __settings = ${JSON.stringify(INITIAL_SETTINGS)};
globalThis.__savedPayloads = [];
const API = {
  onUnauthorized: () => {},
  loadToken: () => 'test-token',
  storeToken: () => {},
  me: async () => ({ username: 'tester' }),
  authMethods: async () => [],
  oauthProbe: async () => false,
  call: async (method, payload) => {
    if (method === 'list') return { tasks: [] };
    if (method === 'get_settings') return JSON.parse(JSON.stringify(__settings));
    if (method === 'save_settings') {
      __settings = JSON.parse(JSON.stringify(payload));
      globalThis.__savedPayloads.push(JSON.parse(JSON.stringify(payload)));
      return __settings;
    }
    if (method === 'is_preparing') return { preparing: false };
    if (method === 'remote_builtin_get') return { username: '', disabled: false };
    if (method === 'oauth_binding_list') return { bindings: [] };
    return {};
  },
  diskInfo: async () => ({ unset: true }),
  versionInfo: async () => ({ version: 'test' }),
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
  profileDir = fs.mkdtempSync(path.join(os.tmpdir(), 'lgdm-settings-test-'));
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
  await cdp.eval(`localStorage.clear(); localStorage.setItem('lgdm.lang', 'zh-Hans'); App.setLanguage('zh-Hans')`);
  await cdp.eval(`SettingsPage.open()`);
  for (let i = 0; i < 50; i++) {
    const ready = await cdp.eval(`document.querySelectorAll('#settings-tabs .tab-btn').length > 0 && !!document.querySelector('[data-key="adaptive_enabled"]')`);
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

async function setChecked(key, checked) {
  await cdp.eval(`(() => {
    const input = document.querySelector('#view-settings .pane.active [data-key="${key}"]');
    if (!input) throw new Error('missing input ${key}');
    input.checked = ${checked};
    input.dispatchEvent(new Event('change', { bubbles: true }));
  })()`);
  await new Promise((r) => setTimeout(r, 50));
}

async function visibleKeys() {
  return cdp.eval(`(() => {
    const pane = document.querySelector('#view-settings .pane.active');
    return Array.from(pane.querySelectorAll('[data-key]'))
      .filter((el) => el.closest('.row') && !el.closest('.row').hidden && el.offsetParent !== null)
      .map((el) => el.dataset.key);
  })()`);
}

test('自适应并入下载页签，开启后隐藏失效项且不清空其值', async () => {
  const tabs = await cdp.eval(`Array.from(document.querySelectorAll('#settings-tabs .tab-btn')).map((b) => b.textContent)`);
  const expectedTabs = await cdp.eval(`['settingsTabGeneral', 'settingsTabDownload', 'settingsTabLimit', 'settingsTabNetwork', 'settingsTabBittorrent', 'settingsTabRemote', 'settingsTabAbout'].map((k) => I18n.t(k))`);
  assert.deepEqual(tabs, expectedTabs);
  assert.ok(!tabs.includes('自适应'), '不应再出现独立的「自适应」页签');

  // 切到「下载」页签。
  await cdp.eval(`(() => {
    const label = I18n.t('settingsTabDownload');
    const btn = Array.from(document.querySelectorAll('#settings-tabs .tab-btn')).find((b) => b.textContent === label);
    btn.click();
  })()`);

  const before = await visibleKeys();
  for (const key of ['default_save_dir', 'default_threads', 'max_concurrent', 'min_chunk_size', 'max_retries', 'stall_timeout_sec', 'adaptive_enabled']) {
    assert.ok(before.includes(key), `自适应关闭时下载页应显示 ${key}`);
  }
  for (const key of ['adaptive_concurrency', 'adaptive_min_concurrency', 'adaptive_max_concurrency', 'adaptive_retry', 'multi_source']) {
    assert.ok(!before.includes(key), `自适应关闭时不应显示 ${key}`);
  }
  assert.equal(await cdp.eval(`document.getElementById('adaptive-extras-box').hidden`), true);

  // 打开自适应总开关。
  await setChecked('adaptive_enabled', true);
  const on = await visibleKeys();
  for (const key of ['adaptive_concurrency', 'adaptive_retry', 'multi_source', 'default_save_dir', 'max_concurrent', 'min_chunk_size', 'stall_timeout_sec']) {
    assert.ok(on.includes(key), `自适应开启后仍应显示 ${key}`);
  }
  for (const key of ['default_threads', 'max_retries']) {
    assert.ok(!on.includes(key), `自适应开启后应隐藏失效项 ${key}`);
  }
  assert.equal(await cdp.eval(`document.getElementById('adaptive-extras-box').hidden`), false);

  // 隐藏字段的原值不应在整体保存时被清零。
  const saved = await cdp.eval(`globalThis.__savedPayloads.at(-1)`);
  assert.equal(saved.adaptive_enabled, true);
  assert.equal(saved.default_threads, 8);
  assert.equal(saved.max_retries, 5);

  // 关闭自适应并发：固定线程数恢复生效并重新显示；并发上下限隐藏。
  await setChecked('adaptive_concurrency', false);
  const concOff = await visibleKeys();
  assert.ok(concOff.includes('default_threads'), '关闭自适应并发后应恢复显示默认并发线程数');
  assert.ok(!concOff.includes('adaptive_min_concurrency'));
  assert.ok(!concOff.includes('adaptive_max_concurrency'));
  assert.ok(!concOff.includes('max_retries'), '智能重试仍开时最大重试次数仍隐藏');

  // 关闭智能重试：固定最大重试次数恢复显示。
  await setChecked('adaptive_retry', false);
  const retryOff = await visibleKeys();
  assert.ok(retryOff.includes('max_retries'), '关闭智能重试后应恢复显示最大重试次数');

  // 重新开启自适应并发 + 智能重试：两项再次隐藏。
  await setChecked('adaptive_concurrency', true);
  await setChecked('adaptive_retry', true);
  const bothOn = await visibleKeys();
  assert.ok(!bothOn.includes('default_threads'));
  assert.ok(!bothOn.includes('max_retries'));
});
