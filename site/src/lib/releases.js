// 版本历史与下载资产的共享工具（构建期数据 + 浏览器实时数据共用）。

// classify 按包名推断平台族与显示名，兼容 lgdm-/letgo- 两代命名。
export function classify(assetName) {
  const n = assetName.toLowerCase();
  if (n.includes('extension-chrome')) return { group: 'browser', label: 'Chrome 扩展' };
  if (n.includes('extension-firefox')) return { group: 'browser', label: 'Firefox 扩展' };
  if (n.endsWith('.msi')) return { group: 'windows', label: 'MSI 安装包' };
  if (n.endsWith('.exe')) return { group: 'windows', label: 'EXE 安装包' };
  if (n.endsWith('.dmg')) return { group: 'macos', label: 'DMG 磁盘镜像' };
  if (n.endsWith('.pkg')) return { group: 'macos', label: 'PKG 安装包' };
  if (n.endsWith('.zip') && (n.includes('mac') || n.includes('darwin'))) return { group: 'macos', label: 'ZIP 归档' };
  if (n.endsWith('.deb')) return { group: 'linux', label: 'Debian .deb' };
  if (n.endsWith('.rpm')) return { group: 'linux', label: 'RPM .rpm' };
  if (n.endsWith('.pkg.tar.zst')) return { group: 'linux', label: 'Arch 包' };
  if (n.endsWith('.appimage')) return { group: 'linux', label: 'AppImage' };
  if (n.endsWith('.flatpak')) return { group: 'linux', label: 'Flatpak' };
  if (n.endsWith('.zip')) return { group: 'other', label: 'ZIP 归档' };
  if (n.endsWith('.tar.gz') || n.endsWith('.tgz')) return { group: 'other', label: 'tar.gz 归档' };
  return { group: 'other', label: '文件' };
}

export const GROUP_ORDER = ['windows', 'macos', 'linux', 'browser', 'other'];
export const GROUP_TITLE = {
  windows: 'Windows',
  macos: 'macOS',
  linux: 'Linux',
  browser: '浏览器扩展',
  other: '其他',
};
export const GROUP_ARCH = {
  windows: ['x86_64', 'amd64', 'arm64'],
  macos: ['arm64', 'amd64', 'x86_64', 'intel', 'apple'],
  linux: ['x86_64', 'amd64', 'aarch64', 'arm64', 'armv7', 'armhf', 'loong64'],
};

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

// fmtDate 把 ISO 时间渲染为 zh-CN 日期。
export function fmtDate(iso) {
  if (!iso) return '';
  const d = new Date(iso);
  return `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
}
