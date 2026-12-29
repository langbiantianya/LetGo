// Web 新建任务表单按协议显隐字段与高级选项折叠的端到端测试。
// 验证刚打开时只显示基础字段（URL、大小、保存路径、优先级、立即开始），定时、分组、
// 限速、镜像与协议专属字段收在默认闭合的高级选项里；展开后按协议显示专属选项。
//
// 运行方式：node --test internal/webassets/tests/add_task_protocol_fields.browser.test.mjs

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
    if (method === 'probe') return { total_size: 0 };
    return {};
  },
  uploadTorrent: async () => ({ path: '/tmp/demo.torrent' }),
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

async function visibleState(urlValue) {
  return cdp.eval(`(() => {
    if (${JSON.stringify(urlValue)} !== null) {
      const url = document.querySelector('#task-fields [data-key="url"]');
      url.value = ${JSON.stringify(urlValue)};
      url.dispatchEvent(new Event('input', { bubbles: true }));
    }
    const vis = (key) => {
      const field = document.querySelector('#task-fields [data-key="' + key + '"]');
      if (!field) return false;
      const row = field.closest('.row');
      return !row.hidden && row.offsetParent !== null;
    };
    const authSet = Array.from(document.querySelectorAll('#task-fields fieldset')).find((fs) => {
      const lg = fs.querySelector('legend');
      return lg && lg.textContent === I18n.t('webSectionAuth');
    });
    const sizeRow = Array.from(document.querySelectorAll('#task-fields .row')).find((r) => {
      const lb = r.querySelector('label');
      return lb && lb.textContent === I18n.t('addTaskSizeLabel');
    });
    const labels = Array.from(document.querySelectorAll('#task-fields label, #task-fields legend'))
      .filter((el) => el.offsetParent !== null).map((el) => el.textContent);
    const advDetails = document.querySelector('#task-fields details.advanced-options');
    return {
      hasAdvancedDetails: !!advDetails,
      advancedOpen: !!(advDetails && advDetails.open),
      advancedSummary: advDetails ? advDetails.querySelector('summary').textContent : '',
      url: vis('url'),
      priority: vis('priority'),
      startNow: vis('start_now'),
      schedStart: vis('scheduled_start_at'),
      schedStop: vis('scheduled_stop_at'),
      group: vis('group'),
      dlim: vis('download_limit_kib'),
      ulim: vis('upload_limit_kib'),
      mirrors: vis('mirrors'),
      savePath: vis('save_path'),
      sizeShown: !!(sizeRow && sizeRow.offsetParent !== null),
      sizeBeforePriority: !!(sizeRow && sizeRow.compareDocumentPosition(document.querySelector('[data-key="priority"]').closest('.row')) & Node.DOCUMENT_POSITION_FOLLOWING),
      pickTorrent: Array.from(document.querySelectorAll('#task-fields button')).some((b) => b.textContent === I18n.t('addTaskPickTorrent')),
      username: vis('auth.username'),
      password: vis('auth.password'),
      ua: vis('auth.user_agent'),
      cookies: vis('auth.cookies'),
      referer: vis('auth.referer'),
      headers: vis('auth.headers'),
      insecure: vis('auth.insecure_skip_verify'),
      btSeq: vis('bt_sequential'),
      btBox: (() => { const b = document.getElementById('bt-preview'); return !!(b && !b.hidden && b.offsetParent !== null); })(),
      authBoxHidden: authSet ? authSet.hidden : null,
      labels,
    };
  })()`);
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
  profileDir = fs.mkdtempSync(path.join(os.tmpdir(), 'letgo-add-proto-test-'));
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
    const ready = await cdp.eval(`typeof TaskDialog !== 'undefined' && typeof App !== 'undefined'`);
    if (ready) break;
    await new Promise((r) => setTimeout(r, 100));
  }
  await cdp.eval(`localStorage.clear(); localStorage.setItem('letgo.lang', 'zh-Hans'); App.setLanguage('zh-Hans')`);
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

test('新建任务表单默认折叠高级选项，展开后识别协议按需显示专属选项', async () => {
  await cdp.eval(`(() => { TaskDialog.open('add'); return true; })()`);
  await new Promise((r) => setTimeout(r, 80));

  const baseOnly = (s) => {
    assert.ok(s.url && s.priority && s.startNow && s.savePath, '基础字段缺失');
    assert.ok(s.sizeShown && s.pickTorrent, '大小预览/种子按钮缺失');
    assert.ok(s.sizeBeforePriority, '文件大小应在优先级上方');
    assert.ok(s.hasAdvancedDetails && !s.advancedOpen, '高级选项应默认闭合');
    assert.ok(!s.schedStart && !s.schedStop && !s.group && !s.dlim && !s.ulim && !s.mirrors, '高级通用字段初始不应显示');
    assert.ok(!s.username && !s.password && !s.ua && !s.cookies && !s.referer && !s.headers && !s.insecure, '协议认证字段不应显示');
    assert.ok(!s.btSeq && !s.btBox, 'BT 字段不应显示');
  };

  const initial = await visibleState(null);
  assert.equal(initial.advancedSummary, await cdp.eval(`I18n.t('addTaskAdvancedLabel')`));
  baseOnly(initial);
  assert.equal(initial.authBoxHidden, true, '初始认证分区应隐藏');

  // 识别出 HTTP 协议但高级选项仍折叠时，协议字段与镜像也不显示。
  const httpCollapsed = await visibleState('http://example.com/a.bin');
  assert.equal(httpCollapsed.advancedOpen, false);
  assert.ok(!httpCollapsed.username && !httpCollapsed.mirrors && !httpCollapsed.schedStart, '折叠时输入 URL 不应展开高级区');
  assert.equal(httpCollapsed.authBoxHidden, false, '内部认证字段按协议匹配但不等于外层折叠展开');

  // 点击 summary 展开高级选项：高级通用字段与 HTTP 专属字段出现。
  await cdp.eval(`document.querySelector('#task-fields details.advanced-options summary').click()`);
  await new Promise((r) => setTimeout(r, 50));
  const http = await visibleState(null);
  assert.equal(http.advancedOpen, true, '点击标题应展开高级选项');
  assert.ok(http.schedStart && http.schedStop && http.group && http.dlim && http.ulim && http.mirrors, '展开后高级通用字段应显示');
  assert.ok(http.username && http.password && http.ua && http.cookies && http.referer && http.headers);
  assert.ok(http.savePath && !http.btSeq);
  assert.equal(http.insecure, false, '纯 http 不显示忽略 HTTPS 证书错误');
  assert.equal(http.authBoxHidden, false);

  const https = await visibleState('https://example.com/a.bin');
  assert.ok(https.insecure && https.username && https.ua, 'HTTPS 应显示全部 HTTP/TLS 选项');
  assert.equal(https.btSeq, false);

  const ftp = await visibleState('ftp://example.com/pub/a.bin');
  assert.ok(ftp.username && ftp.password);
  assert.ok(!ftp.ua && !ftp.cookies && !ftp.referer && !ftp.headers && !ftp.insecure);
  assert.equal(ftp.mirrors, true, 'FTP 下展开高级选项后镜像地址可见');

  // 收起高级选项后，FTP 与 WebDAV 的用户名密码仍在基础区直接显示。
  await cdp.eval(`document.querySelector('#task-fields details.advanced-options summary').click()`);
  await new Promise((r) => setTimeout(r, 50));
  const ftpCollapsed = await visibleState(null);
  assert.equal(ftpCollapsed.advancedOpen, false);
  assert.ok(ftpCollapsed.username && ftpCollapsed.password, 'FTP 折叠高级选项时也必须显示用户名密码');
  assert.ok(!ftpCollapsed.mirrors && !ftpCollapsed.ua, 'FTP 折叠时其余高级项不显示');
  assert.equal(ftpCollapsed.authBoxHidden, true, 'FTP 下认证外框应为隐藏');

  const webdavCollapsed = await visibleState('webdav://nas.local/share/a.bin');
  assert.ok(webdavCollapsed.username && webdavCollapsed.password, 'WebDAV 折叠高级选项时也必须显示用户名密码');
  assert.ok(!webdavCollapsed.ua && !webdavCollapsed.cookies && !webdavCollapsed.insecure && !webdavCollapsed.mirrors, 'WebDAV 其余选项仍折叠在高级区内');

  // 重新展开后再验证 BT。
  await cdp.eval(`document.querySelector('#task-fields details.advanced-options summary').click()`);
  await new Promise((r) => setTimeout(r, 50));

  const bt = await visibleState('magnet:?xt=urn:btih:0123456789abcdef0123456789abcdef01234567');
  assert.ok(bt.btSeq, '展开时磁力链接应显示 BT 顺序下载');
  assert.ok(!bt.username && !bt.password && !bt.ua && !bt.insecure);
  assert.equal(bt.authBoxHidden, true, 'BT 下认证分区应整体隐藏');
  assert.equal(bt.mirrors, true);

  // 再次点击标题收起：即使 URL 是磁力链接，高级区与 BT 字段也重新隐藏。
  await cdp.eval(`document.querySelector('#task-fields details.advanced-options summary').click()`);
  await new Promise((r) => setTimeout(r, 50));
  baseOnly(await visibleState(null));

  await cdp.eval(`(() => { document.getElementById('dlg-task').close(); TaskDialog.open('add'); return true; })()`);
  await new Promise((r) => setTimeout(r, 60));
  baseOnly(await visibleState(''));

  // 编辑态不受新建态折叠与显隐影响：不渲染高级折叠框，仍显示镜像与认证信息。
  await cdp.eval(`(() => { document.getElementById('dlg-task').close(); TaskDialog.open('edit', { id: '1', url: 'http://a/b', save_path: '/tmp/b', status: 'Pending' }); return true; })()`);
  await new Promise((r) => setTimeout(r, 60));
  const editVis = await visibleState(null);
  assert.equal(editVis.hasAdvancedDetails, false, '编辑态不应出现新建态高级折叠框');
  assert.ok(editVis.mirrors && editVis.username && editVis.ua, '编辑态原有字段显隐保持不变');
  await cdp.eval(`document.getElementById('dlg-task').close()`);
});
