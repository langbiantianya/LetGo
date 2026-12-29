// 抓取 GitHub Releases，生成站点构建期用的版本历史数据。
// 用法：npm run release-data（需能访问 api.github.com）
import { mkdir, writeFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import path from 'node:path';

const REPO = 'langbiantianya/LetGo';
const out = path.resolve(
  path.dirname(fileURLToPath(import.meta.url)),
  '../src/data/releases.json',
);

async function fetchReleases() {
  const all = [];
  for (let page = 1; page <= 10; page++) {
    const res = await fetch(
      `https://api.github.com/repos/${REPO}/releases?per_page=100&page=${page}`,
      { headers: { 'user-agent': 'letgo-landing', accept: 'application/vnd.github+json' } },
    );
    if (!res.ok) throw new Error(`GitHub API ${res.status}`);
    const batch = await res.json();
    if (!batch.length) break;
    all.push(...batch);
    if (batch.length < 100) break;
  }
  return all;
}

const releases = (await fetchReleases())
  .filter((r) => !r.draft)
  .map((r) => ({
    tag: r.tag_name,
    name: r.name || r.tag_name,
    htmlUrl: r.html_url,
    publishedAt: r.published_at,
    prerelease: r.prerelease,
    body: r.body || '',
    assets: r.assets.map((a) => ({
      name: a.name,
      url: a.browser_download_url,
      size: a.size,
    })),
  }));

await mkdir(path.dirname(out), { recursive: true });
await writeFile(out, JSON.stringify(releases, null, 2));
console.log(`已写入 ${releases.length} 个版本 → ${out}`);
