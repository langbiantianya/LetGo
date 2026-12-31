// BT 种子搜索（实验室开关 + 工具栏图标 + 应用内搜索页）的端到端测试。
// 用无依赖的 Node + Chrome headless（CDP 协议）加载真实 index.html、app.js、
// settings.js、torrent_search.js 与共享 locales/*.json，仅把 api.js 换成
// 内存数据桩，验证：
//   - Web 设置页有「实验室」页签及 torrent_search 开关，保存后工具栏出现/隐藏搜索图标；
//   - 点击工具栏搜索图标整窗切到种子搜索页，Esc/返回按钮可退出；
//   - 搜索调用 search_torrents 并渲染标题/做种信息，标题含 HTML 也只按纯文本展示；
//   - 「下载」预填磁力链接打开新建任务对话框，上游失败时给出提示。
//
// 运行方式：node --test internal/webassets/tests/torrent_search.browser.test.mjs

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

const API_STUB = `
window.__mock = {
  settings: {
    language: 'zh-Hans',
    torrent_search: false,
    task_sort: 'created_desc',
    default_save_dir: '/tmp/downloads',
  },
  savedPayloads: [],
  searchCalls: [],
  searchResults: [],
  searchError: '',
};
const API = {
  onUnauthorized: () => {},
  loadToken: () => 'test-token',
  storeToken: () => {},
  getToken: () => 'test-token',
  me: async () => ({ username: 'tester' }),
  authMethods: async () => [],
  oauthProbe: async () => false,
  call: async (method, body) => {
    if (method === 'list') return { tasks: [] };
    if (method === 'get_settings') return { ...window.__mock.settings };
    if (method === 'save_settings') {
      window.__mock.savedPayloads.push(body);
      window.__mock.settings = { ...window.__mock.settings, ...body };
      return {};
    }
    if (method === 'is_preparing') return { preparing: false };
    if (method === 'search_torrents') {
      window.__mock.searchCalls.push(body);
      if (window.__mock.searchError) throw new Error(window.__mock.searchError);
      return { results: window.__mock.searchResults };
    }
    if (method === 'remote_builtin_get') return { disabled: true };
    if (method === 'oauth_binding_list') return { bindings: [] };
    return {};
  },
  uploadTorrent: async () => ({ path: '' }),
  versionInfo: async () => ({ version: 'test', commit: 'abc', date: '2026-12-31' }),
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
      throw new Error('页面脚本异常: ' + JSON.stringify(res.exceptionDetails).slice(0, 800));
    }
    return res.result ? res.result.value : undefined;
  }

  close() { this.ws.close(); }
}

async function waitFor(fnExpr, label) {
  for (let i = 0; i < 80; i++) {
    if (await cdp.eval(fnExpr)) return;
    await new Promise((r) => setTimeout(r, 50));
  }
  throw new Error('等待超时: ' + label);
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
  profileDir = fs.mkdtempSync(path.join(os.tmpdir(), 'letgo-ts-test-'));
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
  await waitFor(`typeof App !== 'undefined' && typeof TorrentSearchPage !== 'undefined'`, '脚本加载');
  await cdp.eval(`localStorage.clear(); localStorage.setItem('letgo.lang', 'zh-Hans')`);
  await cdp.eval(`App.boot()`);
  await waitFor(`!document.getElementById('view-app').hidden`, '进入主界面');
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

test('实验室开关控制工具栏搜索图标，搜索页可搜索、防注入并预填下载', async (t) => {
  const tsLabel = await cdp.eval(`I18n.t('mainToolbarTorrentSearch')`);

  // 1. 初始关闭：工具栏无搜索图标。
  let hasIcon = await cdp.eval(`Array.from(document.querySelectorAll('#tb-actions button')).some((b) => b.getAttribute('aria-label') === I18n.t('mainToolbarTorrentSearch'))`);
  assert.equal(hasIcon, false, '开关关闭时工具栏不应显示种子搜索图标');

  // 2. 打开设置 → 实验室页签 → 勾选开关。
  await cdp.eval(`document.getElementById('btn-settings').click()`);
  await waitFor(`document.querySelectorAll('#settings-tabs .tab-btn').length > 0`, '设置页签渲染');

  const labTabInfo = await cdp.eval(`(() => {
    const btns = Array.from(document.querySelectorAll('#settings-tabs .tab-btn'));
    const idx = btns.findIndex((b) => b.textContent === I18n.t('settingsTabLab'));
    if (idx >= 0) btns[idx].click();
    return { idx, total: btns.length, beforeAbout: btns[idx + 1]?.textContent === I18n.t('settingsTabAbout') };
  })()`);
  assert.ok(labTabInfo.idx >= 0, '设置页缺少实验室页签');
  assert.ok(labTabInfo.beforeAbout, '实验室页签应紧邻关于页签之前（与桌面端一致）');

  // 2.1 折叠子选项分组随总开关显隐：未开启前整组隐藏。
  const offInfo = await cdp.eval(`(() => {
    const d = document.querySelector('#settings-panes details[data-collapsible="torrent_search_filters"]');
    return { exists: !!d, hidden: !!d?.hidden };
  })()`);
  assert.ok(offInfo.exists, '实验室缺少内嵌 DHT 爬虫引擎扩展的折叠过滤子选项');
  assert.equal(offInfo.hidden, true, '总开关关闭时过滤子选项应整组隐藏');

  await cdp.eval(`(() => {
    const input = document.querySelector('#settings-panes input[data-key="torrent_search"]');
    if (!input) throw new Error('lab pane missing torrent_search checkbox');
    input.checked = true;
    input.dispatchEvent(new Event('change', { bubbles: true }));
  })()`);
  await waitFor(`window.__mock.savedPayloads.some((p) => p.torrent_search === true)`, '保存 torrent_search 开关');
  await waitFor(`Array.from(document.querySelectorAll('#tb-actions button')).some((b) => b.getAttribute('aria-label') === ${JSON.stringify(tsLabel)})`, '工具栏出现搜索图标');

  // 开启后过滤子选项可见且默认折叠；展开勾选成人过滤立即持久化。
  const onInfo = await cdp.eval(`(() => {
    const d = document.querySelector('#settings-panes details[data-collapsible="torrent_search_filters"]');
    return {
      hidden: !!d?.hidden, open: !!d?.open,
      adult: !!d?.querySelector('input[data-key="torrent_search_adult_filter"]'),
      spam: !!d?.querySelector('input[data-key="torrent_search_spam_filter"]'),
    };
  })()`);
  assert.equal(onInfo.hidden, false, '总开关开启后过滤子选项应显示');
  assert.equal(onInfo.open, false, '过滤子选项应默认折叠');
  assert.ok(onInfo.adult && onInfo.spam, '折叠分组内应有成人与垃圾两个过滤开关');

  await cdp.eval(`document.querySelector('#settings-panes details[data-collapsible="torrent_search_filters"] summary').click()`);
  await cdp.eval(`(() => {
    const input = document.querySelector('#settings-panes input[data-key="torrent_search_adult_filter"]');
    input.checked = true;
    input.dispatchEvent(new Event('change', { bubbles: true }));
  })()`);
  await waitFor(`window.__mock.savedPayloads.some((p) => p.torrent_search_adult_filter === true)`, '保存成人过滤开关');

  // 关闭总开关后子选项整组隐藏，但已存值不被清零；随后重新开启。
  await cdp.eval(`(() => {
    const input = document.querySelector('#settings-panes input[data-key="torrent_search"]');
    input.checked = false;
    input.dispatchEvent(new Event('change', { bubbles: true }));
  })()`);
  await waitFor(`window.__mock.savedPayloads.at(-1)?.torrent_search === false`, '总开关关闭已保存');
  assert.equal(await cdp.eval(`document.querySelector('#settings-panes details[data-collapsible="torrent_search_filters"]').hidden`), true,
    '总开关关闭后过滤子选项应重新隐藏');
  assert.equal(await cdp.eval(`window.__mock.savedPayloads.at(-1).torrent_search_adult_filter`), true,
    '隐藏子选项不应把已保存的过滤开关清零');
  await cdp.eval(`(() => {
    const input = document.querySelector('#settings-panes input[data-key="torrent_search"]');
    input.checked = true;
    input.dispatchEvent(new Event('change', { bubbles: true }));
  })()`);
  await waitFor(`window.__mock.savedPayloads.at(-1)?.torrent_search === true`, '总开关重新开启已保存');

  // 返回主界面并点击搜索图标。
  await cdp.eval(`document.getElementById('btn-settings-back').click()`);
  await cdp.eval(`Array.from(document.querySelectorAll('#tb-actions button')).find((b) => b.getAttribute('aria-label') === ${JSON.stringify(tsLabel)}).click()`);
  await waitFor(`!document.getElementById('view-torrent-search').hidden`, '进入种子搜索页');

  // 3. 预置结果并提交搜索（标题带 HTML 标签验证只按文本渲染）。
  await cdp.eval(`(() => {
    window.__mock.searchResults = [
      {
        info_hash: 'ABCDEF0123456789ABCDEF0123456789ABCDEF01',
        name: 'ubuntu <img src=x onerror="window.__xss=1">.iso',
        magnet: 'magnet:?xt=urn:btih:ABCDEF0123456789ABCDEF0123456789ABCDEF01',
        size: 3221225472, seeders: 88, leechers: 9, added: 1700000000, status: 'vip',
      },
    ];
    const input = document.getElementById('ts-query');
    input.value = 'ubuntu';
    document.getElementById('ts-form').requestSubmit();
  })()`);
  await waitFor(`document.querySelectorAll('#ts-results .ts-item').length === 1`, '搜索结果渲染');

  const searchView = await cdp.eval(`({
    calls: window.__mock.searchCalls,
    text: document.querySelector('#ts-results').textContent,
    statusText: document.getElementById('ts-status').textContent,
    xss: !!window.__xss,
    imgs: document.querySelectorAll('#ts-results img').length,
    badge: document.querySelector('#ts-results .ts-badge')?.textContent || '',
  })`);
  assert.deepEqual(searchView.calls, [{ query: 'ubuntu', category: 0 }]);
  assert.ok(searchView.text.includes('ubuntu <img src=x'), '标题应完整作为文本显示');
  assert.equal(searchView.xss, false, '搜索结果中的 HTML 不得被执行');
  assert.equal(searchView.imgs, 0, '搜索结果里不应产生 img 节点');
  assert.equal(searchView.badge, 'VIP');
  assert.ok(!searchView.statusText.includes('torrentSearch'), '状态栏文案不应残留 key');

  // 4. 点击「下载」预填磁力链接到新建任务对话框。
  await cdp.eval(`document.querySelector('#ts-results .ts-item-actions .btn.primary').click()`);
  await waitFor(`document.getElementById('dlg-task').open`, '新建任务对话框打开');
  const prefilled = await cdp.eval(`document.getElementById('dlg-task').querySelector('[data-key="url"]')?.value || ''`);
  assert.equal(prefilled, 'magnet:?xt=urn:btih:ABCDEF0123456789ABCDEF0123456789ABCDEF01');
  await cdp.eval(`document.getElementById('dlg-task').close()`);

  // 5. 上游失败时展示错误原因且不抛异常。
  await cdp.eval(`(() => {
    window.__mock.searchError = 'dial tcp timeout';
    document.getElementById('ts-form').requestSubmit();
  })()`);
  await waitFor(`document.getElementById('ts-status').textContent.includes('dial tcp timeout')`, '搜索失败提示');
  assert.equal(await cdp.eval(`document.querySelectorAll('#ts-results .ts-item').length`), 0);

  // 6. 开关关闭时自动退出搜索页并移除工具栏图标。
  await cdp.eval(`App.onSettingsChanged(Object.assign({}, App.getSettings(), { torrent_search: false }))`);
  assert.equal(await cdp.eval(`document.getElementById('view-torrent-search').hidden`), true);
  assert.equal(await cdp.eval(`!document.getElementById('view-app').hidden`), true);
  assert.equal(await cdp.eval(`Array.from(document.querySelectorAll('#tb-actions button')).some((b) => b.getAttribute('aria-label') === ${JSON.stringify(tsLabel)})`), false);
});
