// build-all.mjs —— `npm run build` 的统一入口：
//   1. 尽力刷新 GitHub releases 数据（离线失败时沿用仓库内的快照）
//   2. 生成两个在线试用产物（桌面 wasm + 远程 mock）
//   3. astro build 产出可部署的 dist/
import { spawnSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const site = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');

function run(script, args = []) {
  const r = spawnSync(process.execPath, [path.join(site, 'scripts', script), ...args], {
    cwd: site,
    stdio: 'inherit',
  });
  return r.status === 0;
}

if (!run('fetch-releases.mjs')) {
  console.warn('[build] 警告：release 数据刷新失败（网络？），沿用 src/data/releases.json 快照');
}
if (!run('build-demos.mjs')) {
  console.error('[build] demo 产物生成失败');
  process.exit(1);
}
const astro = spawnSync('npx', ['astro', 'build'], { cwd: site, stdio: 'inherit', shell: process.platform === 'win32' });
process.exit(astro.status ?? 1);
