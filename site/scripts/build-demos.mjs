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
import { gzipSync } from 'node:zlib';
import { cpSync, mkdirSync, rmSync, readFileSync, writeFileSync, readdirSync, existsSync } from 'node:fs';
import path from 'node:path';
import { tmpdir } from 'node:os';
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

// 布局约定：
//   demos/desktop-src/index.template.html  加载页模板（{{WASM}} 占位）
//   demos/desktop-src/prebuilt/            预构建回退：mygo 产物 + 一份
//                                          <hash>.wasm.gz 与 wasm-name.txt
//                                          （CI 无 Go 工具链时保证可部署）

function findMygo() {
  if (process.env.MYGO_BIN && existsSync(process.env.MYGO_BIN)) return process.env.MYGO_BIN;
  for (const dir of (process.env.PATH || '').split(path.delimiter)) {
    const p = path.join(dir, 'mygo');
    if (dir && existsSync(p)) return p;
  }
  try {
    const roots = [
      execFileSync('go', ['env', 'GOBIN'], { encoding: 'utf8' }).trim(),
      execFileSync('go', ['env', 'GOPATH'], { encoding: 'utf8' }).trim() || path.join(process.env.HOME || '', 'go'),
    ];
    for (const root of roots) {
      if (!root) continue;
      const p = path.join(root, 'mygo');
      if (existsSync(p)) return p;
    }
  } catch { /* go 不在 PATH 也正常，下面兜底 */ }
  return null;
}

function mygoVersion() {
  // 与主模块 go.mod 里固定的 mygo 版本保持一致。
  const gomod = readFileSync(path.join(repo, 'go.mod'), 'utf8');
  const m = gomod.match(/github\.com\/egoist\/mygo\s+(v\S+)/);
  return m ? m[1] : 'latest';
}

function tryBuildMygo(build) {
  let bin = findMygo();
  if (!bin) {
    log('未找到 mygo CLI，尝试 go install 临时安装…');
    try {
      // 在仓库模块之外运行 go install：site/ 位于主模块内，直接跑会被
      // go.mod 的 toolchain 指令牵动；同时保留 stderr 便于在 CI 日志定位。
      execFileSync('go', ['install', `github.com/egoist/mygo/cmd/mygo@${mygoVersion()}`], {
        cwd: tmpdir(),
        stdio: 'inherit',
      });
      bin = findMygo();
    } catch (e) {
      log(`go install 失败：${e.message}`);
    }
  }
  if (!bin) return null;
  log(`使用 ${bin} 构建 cmd/letgo-ui-demo (js/wasm)…`);
  execFileSync(bin, ['build', '-platform', 'web', '-o', build, path.join(repo, 'cmd/letgo-ui-demo')], {
    cwd: repo,
    stdio: 'inherit',
  });
  const web = path.join(build, 'web');
  const wasm = readdirSync(web).find((f) => f.endsWith('.wasm'));
  if (!wasm) throw new Error(`mygo web 构建产物缺少 wasm：${web}`);
  return { dir: web, wasm };
}

// emitDesktop 把 wasm 目录（wasm + wasm_exec.js）gzip 后落到 public：
// Cloudflare Pages 单文件上限 25 MiB，原始 wasm（约 29 MB）超限，
// gzip 后约 7 MB，加载页用 DecompressionStream('gzip') 还原。
function emitDesktop(srcDir, wasmFile) {
  const out = path.join(site, 'public/demo-desktop');
  rmSync(out, { recursive: true, force: true });
  mkdirSync(out, { recursive: true });
  const gzName = `${wasmFile}.gz`;
  writeFileSync(path.join(out, gzName), gzipSync(readFileSync(path.join(srcDir, wasmFile)), { level: 9 }));
  cpSync(path.join(srcDir, 'wasm_exec.js'), path.join(out, 'wasm_exec.js'));
  const tpl = readFileSync(path.join(site, 'demos/desktop-src/index.template.html'), 'utf8');
  writeFileSync(path.join(out, 'index.html'), tpl.replaceAll('{{WASM}}', gzName));
  return gzName;
}

function buildDesktop() {
  const out = path.join(site, 'public/demo-desktop');
  const build = path.join(site, '.build/desktop');
  const prebuilt = path.join(site, 'demos/desktop-src/prebuilt');
  mkdirSync(path.join(site, '.build'), { recursive: true });
  rmSync(build, { recursive: true, force: true });

  if (skipWasm && existsSync(path.join(out, 'index.html'))) {
    log('跳过 wasm 构建，沿用现有 demo-desktop 产物');
    return;
  }

  let built = null;
  try {
    built = tryBuildMygo(build);
  } catch (e) {
    log(`mygo wasm 构建失败：${e.message}`);
  }
  if (built) {
    const gz = emitDesktop(built.dir, built.wasm);
    rmSync(build, { recursive: true, force: true });
    log(`demo-desktop 已生成 → ${out}（${gz}）`);
    return;
  }

  // 回退：使用提交进仓库的预构建产物，保证 CI 在无 Go 工具链时也能部署。
  const nameFile = path.join(prebuilt, 'wasm-name.txt');
  if (existsSync(nameFile)) {
    const gz = readFileSync(nameFile, 'utf8').trim();
    rmSync(out, { recursive: true, force: true });
    cpSync(prebuilt, out, { recursive: true });
    rmSync(path.join(out, 'wasm-name.txt'), { force: true });
    const tpl = readFileSync(path.join(site, 'demos/desktop-src/index.template.html'), 'utf8');
    writeFileSync(path.join(out, 'index.html'), tpl.replaceAll('{{WASM}}', gz));
    log(`警告：使用预构建回退产物（${gz}）——源码可能比它新，本地跑一次完整构建刷新 prebuilt/`);
    return;
  }
  throw new Error(
    '无法构建桌面演示：mygo CLI 不可用，且没有预构建回退产物。请安装 Go 后执行：\n' +
    `  go install github.com/egoist/mygo/cmd/mygo@${mygoVersion()}\n` +
    '或设置 MYGO_BIN；也可把一份 mygo web 产物 gzip 后放入 demos/desktop-src/prebuilt/。',
  );
}

if (only !== 'desktop') buildRemote();
if (only !== 'remote') buildDesktop();
