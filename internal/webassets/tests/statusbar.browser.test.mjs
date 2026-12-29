// Web 主界面状态栏排布的端到端测试。
// 用无依赖的 Node + Chrome headless（CDP 协议）加载真实 index.html 与 app.js，
// 仅把 api.js 换成内存数据桩，验证状态栏不再显示磁盘占用，且左侧累计流量、
// 中间上下行速度、右侧任务统计（共 x · 下载中 y · 已完成 z）位置正确。
//
// 运行方式：node --test internal/webassets/tests/statusbar.browser.test.mjs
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

const TASKS = [
  { id: 'dl-1', url: 'https://example.com/a.zip', save_path: '/tmp/a.zip', status: 'Downloading', size: 100, downloaded: 50, priority: 0 },
  { id: 'done-1', url: 'https://example.com/b.zip', save_path: '/tmp/b.zip', status: 'Completed', size: 100, downloaded: 100, priority: 0 },
  { id: 'paused-1', url: 'https://example.com/c.zip', save_path: '/tmp/c.zip', status: 'Paused', size: 100, downloaded: 10, priority: 0 },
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
    if (method === 'list') return { tasks: ${JSON.stringify(TASKS)} };
    if (method === 'get_settings') return {};
    if (method === 'is_preparing') return { preparing: false };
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
  profileDir = fs.mkdtempSync(path.join(os.tmpdir(), 'letgo-statusbar-test-'));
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
    const ready = await cdp.eval(`typeof App !== 'undefined' && document.querySelectorAll('#task-body tr').length === ${TASKS.length}`);
    if (ready) break;
    await new Promise((r) => setTimeout(r, 100));
  }
  await cdp.eval(`localStorage.clear(); localStorage.setItem('letgo.lang', 'zh-Hans'); App.setLanguage('zh-Hans')`);
  await new Promise((r) => setTimeout(r, 100));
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

test('主界面状态栏不显示磁盘占用，速度居中、任务统计靠右', async () => {
  const info = await cdp.eval(`(() => {
    const bar = document.querySelector('.statusbar');
    const rect = (sel) => {
      const el = document.querySelector(sel);
      if (!el) return null;
      const r = el.getBoundingClientRect();
      return { left: r.left, right: r.right, top: r.top, bottom: r.bottom, width: r.width, height: r.height };
    };
    return {
      diskLabel: document.getElementById('disk-label') !== null,
      diskBar: document.getElementById('disk-bar') !== null,
      barText: bar.textContent,
      bar: rect('.statusbar'),
      left: rect('.sb-left'),
      middle: rect('.sb-middle'),
      right: rect('.sb-right'),
      totalDown: rect('#stat-total-down'),
      totalUp: rect('#stat-total-up'),
      down: rect('#stat-down'),
      up: rect('#stat-up'),
      stats: rect('#task-stats'),
      statsText: document.getElementById('task-stats').textContent,
      expectedStats: I18n.t('mainStatusTaskStats', { total: '3', downloading: '1', completed: '1' }),
      downText: document.getElementById('stat-down').textContent,
      upText: document.getElementById('stat-up').textContent,
      expectedDown: I18n.t('mainStatusSpeedDownFormat', { speed: UI.fmtSpeed(0) }),
      expectedUp: I18n.t('mainStatusSpeedUpFormat', { speed: UI.fmtSpeed(0) }),
      totalDownText: document.getElementById('stat-total-down').textContent,
      totalUpText: document.getElementById('stat-total-up').textContent,
    };
  })()`);

  // 磁盘占用整块移除（DOM 与文案都不再出现）。
  assert.equal(info.diskLabel, false, '状态栏不应再有磁盘文案');
  assert.equal(info.diskBar, false, '状态栏不应再有磁盘占用条');
  assert.ok(!info.barText.includes('磁盘'), `状态栏文本不应包含磁盘字样：${info.barText}`);

  // 文案：左侧累计流量、中间速度、右侧任务统计。
  assert.ok(info.totalDownText.startsWith('下载总量'), `下载总量文案异常：${info.totalDownText}`);
  assert.ok(info.totalUpText.startsWith('上传总量'), `上传总量文案异常：${info.totalUpText}`);
  assert.equal(info.downText, info.expectedDown);
  assert.equal(info.upText, info.expectedUp);
  assert.equal(info.statsText, info.expectedStats);

  // 三段顺序：左 < 中 < 右，互不重叠。
  assert.ok(info.left.right <= info.middle.left + 1, '左侧流量组应在中间速度组左边');
  assert.ok(info.middle.right <= info.right.left + 1, '中间速度组应在右侧统计组左边');

  // 速度组在状态栏水平居中。
  const barCenter = (info.bar.left + info.bar.right) / 2;
  const middleCenter = (info.middle.left + info.middle.right) / 2;
  const speedCenter = (info.down.left + info.up.right) / 2;
  assert.ok(Math.abs(middleCenter - barCenter) < 2, `速度组容器中心 ${middleCenter} 应接近状态栏中心 ${barCenter}`);
  assert.ok(Math.abs(speedCenter - barCenter) < 2, `速度读数中心 ${speedCenter} 应接近状态栏中心 ${barCenter}`);

  // 任务统计贴右端，累计流量贴左端（状态栏左右内边距 12px）。
  assert.ok(Math.abs(info.right.right - (info.bar.right - 12)) < 2, '任务统计组应贴状态栏右端');
  assert.ok(Math.abs(info.stats.right - info.right.right) < 2, '任务统计文本应贴右组右端');
  assert.ok(Math.abs(info.left.left - (info.bar.left + 12)) < 2, '累计流量组应贴状态栏左端');
  assert.ok(info.stats.left > info.up.right, '任务统计应位于速度读数右侧');
  assert.ok(info.down.left > info.totalUp.right, '速度读数应位于累计流量右侧');
});
