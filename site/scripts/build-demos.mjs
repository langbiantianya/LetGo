// build-demos.mjs —— 生成落地页的两个在线试用产物到 site/public/：
//
//   demo-desktop/  mygoui → wasm：调用 mygo CLI 把 cmd/letgo-ui-demo 编译成
//                  静态站点（wasm + wasm_exec.js），再套上中文加载页模板。
//   demo-remote/   远程 Web 管理 mock：复制 internal/webassets/dist 与仓库
//                  根 locales/，重写绝对路径并注入 demos/remote-src/mock.js。
//
// 用法：node scripts/build-demos.mjs [--only=desktop|remote] [--skip-wasm]
//   --skip-wasm  没有 mygo/go 工具链时保留现有 demo-desktop 产物并警告。
import { execFileSync } from 'node:child_process';
import { cpSync, mkdirSync, rmSync, readFileSync, writeFileSync, readdirSync, existsSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const site = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const repo = path.resolve(site, '..');
const args = process.argv.slice(2);
const only = args.find((a) => a.startsWith('--only='))?.split('=')[1];
const skipWasm = args.includes('--skip-wasm');

const log = (msg) => console.log(`[demos] ${msg}`);

// ---------- 远程 mock ----------

function buildRemote() {
  const out = path.join(site, 'public/demo-remote');
  const dist = path.join(repo, 'internal/webassets/dist');
  rmSync(out, { recursive: true, force: true });
  mkdirSync(out, { recursive: true });
  cpSync(dist, out, { recursive: true });

  const localesOut = path.join(out, 'locales');
  mkdirSync(localesOut, { recursive: true });
  for (const f of readdirSync(path.join(repo, 'locales'))) {
    if (f.endsWith('.json')) cpSync(path.join(repo, 'locales', f), path.join(localesOut, f));
  }

  cpSync(path.join(site, 'demos/remote-src/mock.js'), path.join(out, 'mock.js'));

  // 根绝对路径改相对路径，演示页才能挂在任意子路径下；再在业务脚本前
  // 注入 mock.js——它必须先于 api.js 覆盖 window.fetch。
  const idx = path.join(out, 'index.html');
  let html = readFileSync(idx, 'utf8');
  html = html
    .replaceAll('href="/favicon.png"', 'href="favicon.png"')
    .replaceAll('href="/app.css"', 'href="app.css"')
    .replaceAll('src="/js/', 'src="js/');
  html = html.replace(
    '<script src="js/i18n.js"></script>',
    '<!-- mock.js 必须最先加载：它在任何业务脚本之前覆盖 window.fetch，\n     用内存假数据冒充 remotehttp 服务，页面即可无后端直接试用。 -->\n<script src="mock.js"></script>\n<script src="js/i18n.js"></script>',
  );
  if (!html.includes('mock.js')) throw new Error('注入 mock.js 失败：找不到 js/i18n.js 引用');
  writeFileSync(idx, html);
  log(`demo-remote 已生成 → ${out}`);
}

// ---------- 桌面 wasm ----------

function findMygo() {
  if (process.env.MYGO_BIN && existsSync(process.env.MYGO_BIN)) return process.env.MYGO_BIN;
  for (const dir of (process.env.PATH || '').split(path.delimiter)) {
    const p = path.join(dir, 'mygo');
    if (dir && existsSync(p)) return p;
  }
  try {
    const gopath = execFileSync('go', ['env', 'GOPATH'], { encoding: 'utf8' }).trim();
    const p = path.join(gopath || path.join(process.env.HOME, 'go'), 'bin', 'mygo');
    if (existsSync(p)) return p;
  } catch { /* go 不在 PATH 也正常，下面兜底 */ }
  return null;
}

function mygoVersion() {
  // 与主模块 go.mod 里固定的 mygo 版本保持一致。
  const gomod = readFileSync(path.join(repo, 'go.mod'), 'utf8');
  const m = gomod.match(/github\.com\/egoist\/mygo\s+(v\S+)/);
  return m ? m[1] : 'latest';
}

function buildDesktop() {
  const out = path.join(site, 'public/demo-desktop');
  const build = path.join(site, '.build/desktop');
  rmSync(build, { recursive: true, force: true });

  let bin = findMygo();
  if (!bin && !skipWasm) {
    log('未找到 mygo CLI，尝试 go install 临时安装…');
    try {
      execFileSync('go', ['install', `github.com/egoist/mygo/cmd/mygo@${mygoVersion()}`], { stdio: 'inherit' });
      bin = findMygo();
    } catch { /* 交给下面的分支统一报错 */ }
  }
  if (!bin) {
    if (skipWasm && existsSync(path.join(out, 'index.html'))) {
      log('警告：跳过 wasm 构建，沿用现有 demo-desktop 产物');
      return;
    }
    throw new Error(
      '找不到 mygo CLI，无法构建桌面演示。请安装 Go 后执行：\n' +
      `  go install github.com/egoist/mygo/cmd/mygo@${mygoVersion()}\n` +
      '或设置 MYGO_BIN 指向已有的 mygo 二进制。',
    );
  }

  log(`使用 ${bin} 构建 cmd/letgo-ui-demo (js/wasm)…`);
  execFileSync(bin, ['build', '-platform', 'web', '-o', build, path.join(repo, 'cmd/letgo-ui-demo')], {
    cwd: repo,
    stdio: 'inherit',
  });

  const web = path.join(build, 'web');
  const wasm = readdirSync(web).find((f) => f.endsWith('.wasm'));
  if (!wasm) throw new Error(`mygo web 构建产物缺少 wasm：${web}`);

  rmSync(out, { recursive: true, force: true });
  mkdirSync(out, { recursive: true });
  cpSync(path.join(web, wasm), path.join(out, wasm));
  cpSync(path.join(web, 'wasm_exec.js'), path.join(out, 'wasm_exec.js'));
  const tpl = readFileSync(path.join(site, 'demos/desktop-src/index.template.html'), 'utf8');
  writeFileSync(path.join(out, 'index.html'), tpl.replaceAll('{{WASM}}', wasm));
  rmSync(build, { recursive: true, force: true });
  log(`demo-desktop 已生成 → ${out}（${wasm}）`);
}

if (only !== 'desktop') buildRemote();
if (only !== 'remote') buildDesktop();
