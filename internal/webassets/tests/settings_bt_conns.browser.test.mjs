// Web 设置页「BT 下载/上传最大连接数」的端到端测试。
// 用无依赖的 Node + Chrome headless（CDP 协议）加载真实 index.html、settings.js、
// ui.js 与共享 locales/*.json，仅把 api.js 换成内存数据桩，验证 BitTorrent 页签下：
//   - 显示 bt_max_download_conns / bt_max_upload_conns 两个输入框，不再显示旧 bt_max_peers；
//   - 标签、placeholder 与性能调优说明均从共享语言包渲染，不残留 i18n key；
//   - 修改后立即通过 save_settings 提交完整设置，越界输入回弹且不发送请求。
//
// 运行方式：node --test internal/webassets/tests/settings_bt_conns.browser.test.mjs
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
  bt_port: 51413,
  bt_max_peers: 50,
  bt_max_download_conns: 50,
  bt_max_upload_conns: 50,
  bt_max_unverified_mib: 256,
  bt_max_peer_req_kib: 4096,
  bt_peers_high_water: 500,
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
  profileDir = fs.mkdtempSync(path.join(os.tmpdir(), 'letgo-bt-conns-test-'));
  chrome = spawn(CHROME_BIN, [
    '--headless=new', '--no-sandbox', '--disable-gpu', '--disable-dev-shm-usage',
    '--no-first-run', '--no-default-browser-check', '--window-size=1280,1000',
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
  await cdp.send('Emulation.setDeviceMetricsOverride', { width: 1280, height: 1000, deviceScaleFactor: 1, mobile: false });
  await cdp.send('Page.navigate', { url: `http://127.0.0.1:${server.address().port}/index.html` });
  for (let i = 0; i < 80; i++) {
    const ready = await cdp.eval(`typeof App !== 'undefined' && typeof SettingsPage !== 'undefined'`);
    if (ready) break;
    await new Promise((r) => setTimeout(r, 100));
  }
  await cdp.eval(`localStorage.clear(); localStorage.setItem('letgo.lang', 'zh-Hans'); App.setLanguage('zh-Hans')`);
  await cdp.eval(`SettingsPage.open()`);
  for (let i = 0; i < 50; i++) {
    const ready = await cdp.eval(`document.querySelectorAll('#settings-tabs .tab-btn').length > 0 && !!document.querySelector('[data-key="bt_port"]')`);
    if (ready) break;
    await new Promise((r) => setTimeout(r, 50));
  }
  // 切到 BitTorrent 页签。
  await cdp.eval(`(() => {
    const label = I18n.t('settingsTabBittorrent');
    const btn = Array.from(document.querySelectorAll('#settings-tabs .tab-btn')).find((b) => b.textContent === label);
    if (!btn) throw new Error('missing bittorrent tab button');
    btn.click();
  })()`);
  for (let i = 0; i < 50; i++) {
    const active = await cdp.eval(`!!document.querySelector('#view-settings .pane.active [data-key="bt_max_download_conns"]')`);
    if (active) break;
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

async function changeNumber(key, value) {
  await cdp.eval(`(() => {
    const input = document.querySelector('#view-settings .pane.active [data-key="${key}"]');
    if (!input) throw new Error('missing input ${key}');
    input.value = ${JSON.stringify(String(value))};
    input.dispatchEvent(new Event('change', { bubbles: true }));
  })()`);
  await new Promise((r) => setTimeout(r, 80));
}

test('BitTorrent 页签展示下载/上传最大连接数并可立即保存', async () => {
  const info = await cdp.eval(`(() => {
    const pane = document.querySelector('#view-settings .pane.active');
    const dl = pane.querySelector('[data-key="bt_max_download_conns"]');
    const ul = pane.querySelector('[data-key="bt_max_upload_conns"]');
    if (!dl || !ul) return { missing: true };
    const rowOf = (el) => el.closest('.row');
    const labelOf = (el) => rowOf(el).querySelector('label').textContent;
    const descOf = (el) => rowOf(el).querySelector('.desc')?.textContent || '';
    return {
      dlVisible: dl.offsetParent !== null,
      ulVisible: ul.offsetParent !== null,
      dlType: dl.type, ulType: ul.type,
      dlMin: dl.min, dlMax: dl.max, ulMin: ul.min, ulMax: ul.max,
      dlValue: dl.value, ulValue: ul.value,
      dlPlaceholder: dl.placeholder, ulPlaceholder: ul.placeholder,
      dlLabel: labelOf(dl), ulLabel: labelOf(ul),
      dlDesc: descOf(dl), ulDesc: descOf(ul),
      hasLegacy: !!pane.querySelector('[data-key="bt_max_peers"]'),
      paneText: pane.textContent,
    };
  })()`);

  assert.equal(info.missing, undefined, '下载/上传最大连接数输入框应存在于 BitTorrent 页签');
  assert.ok(info.dlVisible && info.ulVisible, '两个输入框均应可见');
  assert.equal(info.dlType, 'number');
  assert.equal(info.ulType, 'number');
  assert.deepEqual([info.dlMin, info.dlMax, info.ulMin, info.ulMax], ['1', '1000', '1', '1000']);
  assert.deepEqual([info.dlValue, info.ulValue], ['50', '50']);
  assert.equal(info.hasLegacy, false, '旧的统一 bt_max_peers 输入框不应再出现在页面中');

  const expected = await cdp.eval(`({
    dlLabel: I18n.t('settingsLabelBtMaxDownloadConns'),
    ulLabel: I18n.t('settingsLabelBtMaxUploadConns'),
    dlPh: I18n.t('settingsBtMaxDownloadConnsPlaceholder'),
    ulPh: I18n.t('settingsBtMaxUploadConnsPlaceholder'),
    hint: I18n.t('settingsBtConnsPerfHint'),
  })`);
  assert.equal(info.dlLabel, expected.dlLabel);
  assert.equal(info.ulLabel, expected.ulLabel);
  assert.equal(info.dlPlaceholder, expected.dlPh);
  assert.equal(info.ulPlaceholder, expected.ulPh);
  assert.equal(info.dlDesc, expected.hint);
  assert.equal(info.ulDesc, expected.hint);
  assert.ok(!info.paneText.includes('settingsLabelBt'), '页面不应残留未翻译的设置标签 key');

  // 修改下载连接数为 25。
  await changeNumber('bt_max_download_conns', 25);
  // 修改上传连接数为 150。
  await changeNumber('bt_max_upload_conns', 150);

  const saves = await cdp.eval(`globalThis.__savedPayloads`);
  assert.equal(saves.length, 2, '两次合法修改应各触发一次 save_settings');
  assert.equal(saves[0].bt_max_download_conns, 25);
  assert.equal(saves[0].bt_max_upload_conns, 50);
  assert.equal(saves[1].bt_max_download_conns, 25);
  assert.equal(saves[1].bt_max_upload_conns, 150);
  assert.equal(saves[1].bt_port, 51413, '保存完整设置时不得丢失同页其它字段');
  assert.equal(saves[1].bt_max_peers, 50, '兼容保留的旧字段不应被清零');

  // 越界值应回弹且不发送保存请求。
  await changeNumber('bt_max_download_conns', 5000);
  const afterInvalid = await cdp.eval(`({
    count: globalThis.__savedPayloads.length,
    value: document.querySelector('#view-settings .pane.active [data-key="bt_max_download_conns"]').value,
  })`);
  assert.equal(afterInvalid.count, 2, '越界输入不应触发 save_settings');
  assert.equal(afterInvalid.value, '25', '越界输入后控件应回弹到最后有效值');

  // 滚动到连接数设置附近并截图，便于检查视觉排版。
  await cdp.eval(`document.querySelector('#view-settings .pane.active [data-key="bt_max_download_conns"]').scrollIntoView({ block: 'center' })`);
  const shot = await cdp.send('Page.captureScreenshot', { format: 'png' });
  const shotPath = process.env.BT_CONNS_SCREENSHOT || path.join(os.tmpdir(), 'letgo-web-bt-conns.png');
  fs.writeFileSync(shotPath, Buffer.from(shot.data, 'base64'));
});
