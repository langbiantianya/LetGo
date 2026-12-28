// Web 任务详情页不展示引擎内部分块信息的端到端测试。
// 用无依赖的 Node + Chrome headless（CDP 协议）加载真实 index.html 与 dialogs.js，
// 验证带 chunk_progress/chunk_ranges 的 HTTP 任务详情只展示通用与续传/校验字段，
// 不出现分块数、最小分块和分块热力图。
//
// 运行方式：node --test internal/webassets/tests/task_details.browser.test.mjs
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
    if (method === 'is_preparing') return { preparing: false };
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
  profileDir = fs.mkdtempSync(path.join(os.tmpdir(), 'lgdm-details-test-'));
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
  await cdp.send('Page.navigate', { url: `http://127.0.0.1:${server.address().port}/index.html` });
  for (let i = 0; i < 80; i++) {
    const ready = await cdp.eval(`typeof DetailDialog !== 'undefined' && typeof App !== 'undefined'`);
    if (ready) break;
    await new Promise((r) => setTimeout(r, 100));
  }
  await cdp.eval(`localStorage.clear(); localStorage.setItem('lgdm.lang', 'zh-Hans'); App.setLanguage('zh-Hans')`);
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

test('HTTP 任务详情不显示分块数、最小分块与分块热力图', async () => {
  await cdp.eval(`DetailDialog.open({
    id: 'http-detail-1',
    url: 'https://example.com/pkg.bin',
    name: 'pkg.bin',
    save_path: '/tmp/pkg.bin',
    protocol: 'https',
    status: 'Downloading',
    total_size: 1024,
    downloaded: 512,
    chunk_count: 4,
    min_chunk_size: 262144,
    chunk_progress: [256, 128, 0, 0],
    chunk_ranges: [0, 255, 256, 511, 512, 767, 768, 1023],
    support_range: true,
    digest_algorithm: 'md5',
    digest: 'abc123',
    etag: 'W/"etag"',
    created_at: '2026-12-28T00:00:00Z',
  }, 1024)`);
  await new Promise((r) => setTimeout(r, 100));

  const info = await cdp.eval(`(() => {
    const dlg = document.getElementById('dlg-detail');
    const labels = Array.from(dlg.querySelectorAll('.kv dt')).map((el) => el.textContent);
    const titles = Array.from(dlg.querySelectorAll('.section-title')).map((el) => el.textContent);
    return {
      open: dlg.open,
      labels,
      titles,
      chunkCells: dlg.querySelectorAll('.chunks, .chunk').length,
      text: dlg.textContent,
    };
  })()`);

  assert.equal(info.open, true);
  const labelFor = async (key) => cdp.eval(`I18n.t('${key}')`);
  assert.ok(info.labels.includes(await labelFor('webLabelUrl')), '应显示 URL');
  assert.ok(info.labels.includes(await labelFor('webLabelResume')), '应保留断点续传字段');
  assert.ok(info.labels.includes(await labelFor('webLabelDigest')), '应保留摘要字段');

  for (const key of ['webLabelChunks', 'webLabelMinChunk', 'webChunkMap']) {
    const s = await labelFor(key);
    assert.ok(!info.labels.includes(s) && !info.titles.includes(s) && !info.text.includes(s),
      `详情中不应出现 ${key}（${s}）`);
  }
  assert.equal(info.chunkCells, 0, '详情中不应渲染分块热力图格子');
  assert.ok(!info.text.includes('分块'), '详情文本中不应包含「分块」');

  await cdp.eval(`document.getElementById('dlg-detail').close()`);
});
