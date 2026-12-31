// 实验室种子搜索插件管理（Web 设置页）的端到端测试。
// 用无依赖的 Node + Chrome headless（CDP 协议）加载真实 index.html、app.js、
// settings.js、torrent_search.js 与共享 locales/*.json，仅把 api.js 换成
// 内存数据桩，验证：
//   - 实验室页展示插件列表、启停、重新加载、删除与本地 ZIP 导入；
//   - 文件输入读取 ZIP 转 base64 调用 search_plugin_import_zip 并刷新列表；
//   - 关闭种子搜索总开关后插件管理区隐藏。
//
// 运行方式：node --test internal/webassets/tests/settings_search_plugins.browser.test.mjs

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
  plugins: [
    {
      file: 'demo.lua', id: 'demo', name: 'Demo', version: '1.0',
      description: 'demo description', categories: [0, 200], enabled: true,
    },
  ],
  pluginCalls: [],
  callLog: [],
  importedData: '',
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
    window.__mock.callLog.push(method);
    if (method === 'list') return { tasks: [] };
    if (method === 'get_settings') return { ...window.__mock.settings };
    if (method === 'save_settings') {
      window.__mock.settings = { ...window.__mock.settings, ...body };
      return {};
    }
    if (method === 'is_preparing') return { preparing: false };
    if (method === 'remote_builtin_get') return { disabled: true };
    if (method === 'oauth_binding_list') return { bindings: [] };
    if (method === 'search_plugins_list') {
      window.__mock.pluginCalls.push({ method });
      return { plugins: window.__mock.plugins.map((p) => ({ ...p })) };
    }
    if (method === 'search_plugins_reload') {
      window.__mock.pluginCalls.push({ method });
      return { plugins: window.__mock.plugins.map((p) => ({ ...p })) };
    }
    if (method === 'search_plugin_set_enabled') {
      window.__mock.pluginCalls.push({ method, file: body.file, enabled: body.enabled });
      window.__mock.plugins = window.__mock.plugins.map((p) =>
        p.file === body.file ? { ...p, enabled: !!body.enabled } : p);
      return { plugins: window.__mock.plugins.map((p) => ({ ...p })) };
    }
    if (method === 'search_plugin_delete') {
      window.__mock.pluginCalls.push({ method, file: body.file });
      window.__mock.plugins = window.__mock.plugins.filter((p) => p.file !== body.file);
      return { plugins: window.__mock.plugins.map((p) => ({ ...p })) };
    }
    if (method === 'search_plugin_import_zip') {
      window.__mock.pluginCalls.push({ method });
      window.__mock.importedData = body.data;
      window.__mock.plugins = window.__mock.plugins.concat([{
        file: 'imported.lua', id: 'imported', name: 'Imported', version: '2.0',
        description: 'imported plugin', categories: [0], enabled: true,
      }]);
      return { imported: ['imported.lua'], plugins: window.__mock.plugins.map((p) => ({ ...p })) };
    }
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
  await waitFor(`typeof App !== 'undefined' && typeof SettingsPage !== 'undefined'`, '脚本加载');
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

test('实验室搜索插件管理：列出、启停、重载、删除与本地 ZIP 导入', async () => {
  await cdp.eval(`document.getElementById('btn-settings').click()`);
  await waitFor(`document.querySelectorAll('#settings-tabs .tab-btn').length > 0`, '设置页签渲染');
  await cdp.eval(`(() => {
    const btns = Array.from(document.querySelectorAll('#settings-tabs .tab-btn'));
    const idx = btns.findIndex((b) => b.textContent === I18n.t('settingsTabLab'));
    if (idx >= 0) btns[idx].click();
  })()`);
  let view = await cdp.eval(`(() => {
    const box = document.getElementById('search-plugins-box');
    return { hidden: !!box.hidden, calls: window.__mock.pluginCalls.length };
  })()`);
  assert.equal(view.hidden, true, '种子搜索关闭时插件管理区应隐藏');
  assert.equal(view.calls, 0, '关闭时不应加载插件列表');

  // 开启种子搜索总开关：先保存设置再加载插件列表。
  await cdp.eval(`(() => {
    const input = document.querySelector('#settings-panes input[data-key="torrent_search"]');
    input.checked = true;
    input.dispatchEvent(new Event('change', { bubbles: true }));
  })()`);
  await waitFor(`document.querySelector('#search-plugins-box') && document.querySelector('#search-plugins-box .search-plugin-item')`, '插件管理列表加载');

  view = await cdp.eval(`(() => {
    const box = document.getElementById('search-plugins-box');
    const log = window.__mock.callLog;
    return {
      hidden: !!box.hidden,
      text: box.textContent,
      desc: I18n.t('settingsSearchPluginsDesc'),
      enabled: I18n.t('settingsSearchPluginsStatusEnabled'),
      calls: window.__mock.pluginCalls.map((c) => c.method),
      saveIdx: log.indexOf('save_settings'),
      listIdx: log.indexOf('search_plugins_list'),
    };
  })()`);
  assert.equal(view.hidden, false, '开启种子搜索后插件管理区应显示');
  assert.ok(view.saveIdx >= 0 && view.listIdx > view.saveIdx, '应先保存总开关再加载插件列表');
  assert.ok(view.text.includes('Demo v1.0'), '应显示插件名称与版本');
  assert.ok(view.text.includes('demo description'), '应显示插件说明');
  assert.ok(view.text.includes(view.enabled), '应显示启用状态');
  assert.ok(view.text.includes(view.desc), '应显示插件管理说明');
  assert.ok(view.calls.includes('search_plugins_list'), '打开实验室应加载插件列表');

  // 停用插件。
  await cdp.eval(`(() => {
    const btn = Array.from(document.querySelectorAll('#search-plugins-box button'))
      .find((b) => b.textContent === I18n.t('settingsSearchPluginsDisableBtn'));
    if (!btn) throw new Error('missing disable button');
    btn.click();
  })()`);
  await waitFor(`window.__mock.plugins[0].enabled === false`, '停用调用完成');
  await waitFor(`document.querySelector('#search-plugins-box').textContent.includes(I18n.t('settingsSearchPluginsStatusDisabled'))`, '停用状态刷新');
  view = await cdp.eval(`({
    calls: window.__mock.pluginCalls,
    enableBtn: I18n.t('settingsSearchPluginsEnableBtn'),
    text: document.getElementById('search-plugins-box').textContent,
  })`);
  assert.ok(view.calls.some((c) => c.method === 'search_plugin_set_enabled' && c.file === 'demo.lua' && c.enabled === false));
  assert.ok(view.text.includes(view.enableBtn), '停用后按钮应变为启用');

  // 重新加载。
  await cdp.eval(`(() => {
    const btn = document.querySelector('#search-plugins-box [data-role="plugins-reload"]');
    if (!btn) throw new Error('missing reload button');
    btn.click();
  })()`);
  await waitFor(`window.__mock.pluginCalls.some((c) => c.method === 'search_plugins_reload')`, '重新加载调用');

  // 删除插件：确认框确认后列表变空。
  await cdp.eval(`(() => {
    const btn = Array.from(document.querySelectorAll('#search-plugins-box button'))
      .find((b) => b.textContent === I18n.t('settingsSearchPluginsDeleteBtn'));
    if (!btn) throw new Error('missing delete button');
    btn.click();
  })()`);
  await waitFor(`document.getElementById('dlg-confirm').open`, '删除确认框打开');
  const confirmText = await cdp.eval(`document.getElementById('confirm-body').textContent`);
  assert.ok(confirmText.includes('demo.lua'), '删除确认框应包含文件名');
  await cdp.eval(`(() => {
    const btn = document.querySelector('#confirm-foot button.danger') || document.querySelector('#confirm-foot button.primary');
    if (!btn) throw new Error('missing confirm ok button');
    btn.click();
  })()`);
  await waitFor(`window.__mock.plugins.length === 0`, '删除调用完成');
  await waitFor(`document.querySelector('#search-plugins-box').textContent.includes(I18n.t('settingsSearchPluginsEmpty'))`, '删除后显示空状态');

  // 导入本地 ZIP：用 DataTransfer 给隐藏 file input 塞文件，触发 change。
  await cdp.eval(`(() => {
    const picker = document.querySelector('#search-plugins-box input[data-role="plugins-zip-input"]');
    if (!picker) throw new Error('missing plugin zip input');
    const file = new File([new TextEncoder().encode('zip-bytes')], 'plugins.zip', { type: 'application/zip' });
    const dt = new DataTransfer();
    dt.items.add(file);
    picker.files = dt.files;
    picker.dispatchEvent(new Event('change', { bubbles: true }));
  })()`);
  await waitFor(`window.__mock.importedData === btoa('zip-bytes')`, 'ZIP 以 base64 提交');
  await waitFor(`document.querySelector('#search-plugins-box').textContent.includes('Imported v2.0')`, '导入后刷新插件列表');
  const toastText = await cdp.eval(`document.getElementById('toasts').textContent`);
  assert.ok(toastText.includes('imported.lua'), '导入完成提示应包含文件名');

  // 关闭种子搜索总开关后插件管理区隐藏。
  await cdp.eval(`(() => {
    const input = document.querySelector('#settings-panes input[data-key="torrent_search"]');
    input.checked = false;
    input.dispatchEvent(new Event('change', { bubbles: true }));
  })()`);
  await waitFor(`document.getElementById('search-plugins-box').hidden === true`, '关闭搜索后隐藏插件管理');
});
