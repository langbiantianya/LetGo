// 版本历史与下载资产的共享工具（构建期数据 + 浏览器实时数据共用）。

// groupOf 按包名推断平台族，兼容 lgdm-/letgo- 两代命名。
export function groupOf(assetName) {
  const n = assetName.toLowerCase();
  if (n.includes('extension-chrome') || n.includes('extension-firefox')) return 'browser';
  if (n.endsWith('.msi') || n.endsWith('.exe')) return 'windows';
  if (n.endsWith('.dmg') || n.endsWith('.pkg')) return 'macos';
  if (n.endsWith('.zip') && (n.includes('mac') || n.includes('darwin'))) return 'macos';
  if (n.endsWith('.deb') || n.endsWith('.rpm') || n.endsWith('.pkg.tar.zst') || n.endsWith('.appimage') || n.endsWith('.flatpak')) return 'linux';
  return 'other';
}

export const GROUP_ORDER = ['windows', 'macos', 'linux', 'browser', 'other'];

// osHint 按浏览器环境推断当前访客最可能需要的平台族。
export function osHint() {
  const ua = navigator.userAgent;
  if (/Windows/i.test(ua)) return 'windows';
  if (/Macintosh|Mac OS X/i.test(ua)) return 'macos';
  if (/Android/i.test(ua)) return 'android';
  if (/Linux/i.test(ua)) return 'linux';
  return null;
}

// fmtBytes 人类可读体积。
export function fmtBytes(n) {
  if (!Number.isFinite(n) || n <= 0) return '';
  const units = ['B', 'KB', 'MB', 'GB'];
  let i = 0;
  let v = n;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  return `${v >= 100 ? Math.round(v) : v.toFixed(1)} ${units[i]}`;
}

// cleanBody 去掉 GitHub 自动生成的重复 "Full Changelog" 尾巴，只留一份。
export function cleanBody(body) {
  const lines = (body || '').split('\n');
  const seen = new Set();
  const out = lines.filter((line) => {
    const m = line.match(/\*\*Full Changelog\*\*/);
    if (m) {
      if (seen.has(line.trim())) return false;
      seen.add(line.trim());
    }
    return true;
  });
  return out.join('\n').replace(/\n{3,}/g, '\n\n').trim();
}

// notesText 去掉 GitHub 自动生成的 "Full Changelog" 行，只留真正的更新说明。
export function notesText(body) {
  return (body || '')
    .split('\n')
    .filter((line) => !/\*\*Full Changelog\*\*/.test(line))
    .join('\n')
    .replace(/\r/g, '')
    .trim();
}

// hasNotes 判断一个版本是否带了可展示的更新说明（多数版本只有构建产物）。
export function hasNotes(body) {
  return notesText(body).length >= 20;
}

function plain(line) {
  return line
    .replace(/\[([^\]]+)\]\([^)]*\)/g, '$1')
    .replace(/[*_`#>]/g, '')
    .replace(/\s+/g, ' ')
    .trim();
}

// summary 取一条有信息量的列表项作为版本摘要，供首页「最近更新」列表使用。
export function summary(body, max = 140) {
  const lines = notesText(body).split('\n').filter((line) => line.trim());
  const bullets = lines.filter((line) => /^\s*[-*]\s+/.test(line)).map((line) => line.replace(/^\s*[-*]\s+/, ''));
  const pick = bullets.find((line) => plain(line).length >= 16) || bullets[0] || lines[0] || '';
  const text = plain(pick);
  return text.length > max ? `${text.slice(0, max).trimEnd()}…` : text;
}

// fmtDate 把 ISO 时间渲染为 zh-CN 日期。
export function fmtDate(iso) {
  if (!iso) return '';
  const d = new Date(iso);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}
