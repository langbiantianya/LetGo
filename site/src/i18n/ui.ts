// 站点文案与结构化内容的中英双份词典。
// 约定：zh 是源语言，en 必须与 zh 的键集完全一致（`Dict = typeof zh` 约束）。
// 页面文件只做「取词 + 渲染」，不写死任何语言相关字符串。

export const LANGS = ['zh', 'en'] as const;
export type Lang = (typeof LANGS)[number];

export const DEFAULT_LANG: Lang = 'zh';

/** 站内路由（不带语言前缀）。 */
export const ROUTES = {
  home: '/',
  download: '/download/',
  changelog: '/changelog/',
  demoDesktop: '/demo/desktop/',
  demoRemote: '/demo/remote/',
} as const;

/** 把站内路径拼成带语言前缀的绝对路径；`/#features` 这类带锚点的路径原样保留锚点。 */
export function localePath(lang: Lang, path: string): string {
  const [p, hash] = path.split('#');
  const base = `/${lang}${p === '/' ? '/' : p}`;
  return hash ? `${base}#${hash}` : base;
}

export function otherLang(lang: Lang): Lang {
  return lang === 'zh' ? 'en' : 'zh';
}

const zh = {
  htmlLang: 'zh-CN',
  langName: '中文',
  meta: {
    homeTitle: 'LetGo —— 用 Go 从零实现的跨平台下载管理器',
    homeDesc:
      '原生 mygo 界面、并发分片下载、BitTorrent、浏览器接力与自带的远程 Web 管理。整个项目是纯 Go，不依赖 Electron 与 Qt。',
    downloadTitle: '下载 LetGo',
    downloadDesc: '获取 LetGo 最新版本的 Windows、macOS、Linux 与龙芯安装包，以及 Chrome / Firefox 浏览器扩展。',
    changelogTitle: '更新历史 · LetGo',
    changelogDesc: 'LetGo 全部发布版本的更新说明与下载地址。',
    demoDesktopTitle: '在线试用桌面版 · LetGo',
    demoDesktopDesc: '在浏览器里直接运行 LetGo 桌面界面（mygoui 编译为 WebAssembly）。',
    demoRemoteTitle: '在线试用远程 Web 管理 · LetGo',
    demoRemoteDesc: '在浏览器里试用 LetGo 远程 Web 管理前端（内存 mock 服务，演示数据）。',
  },
  nav: {
    features: '功能',
    design: '设计',
    arch: '架构',
    demos: '在线试用',
    changelog: '更新历史',
    download: '下载',
    github: 'GitHub',
    menu: '打开导航菜单',
    langSwitch: '切换语言',
  },
  hero: {
    kicker: 'Go 原生 · CGO_ENABLED=0',
    titleLead: '轻如空气的',
    titleEm: '跨平台下载管理器',
    sub: '原生 mygo 界面、并发分片下载、BitTorrent、浏览器接力与自带远程 Web 管理。不依赖 Electron、不依赖 Qt——整个项目是纯 Go。',
    ctaDownload: '下载最新版',
    ctaDemo: '在线试用',
    ctaSource: '查看源码',
    versionLoading: '最新版本加载中…',
    versionFail: '版本号获取失败，前往下载页查看',
    versionLabel: '最新版本',
    downloadPrefix: '下载',
    metaLicense: 'MPL 2.0 开源',
    metaLangs: '6 种界面语言',
    metaArch: 'x86_64 · ARM64 · ARMv7 · LoongArch',
    shotMainAlt: 'LetGo 远程 Web 管理的任务列表界面（深色主题，演示数据）',
    shotSideAlt: 'LetGo 桌面端的任务详情窗口（Windows 实机截图）',
    chipLabel: 'UI 进程内存',
    chipNote: '同机 Edge 进程 101 MB',
  },
  metrics: {
    items: [
      { value: '0', unit: 'CGO', label: '纯 Go 构建，不需要 C/C++ 工具链' },
      { value: '4', unit: '进程', label: '托盘、界面、引擎、终端各自按需启动' },
      { value: '64.4', unit: 'MB', label: '截图中 UI 进程的内存占用' },
      { value: '6', unit: '语言', label: '简中、繁中、英、日、德、俄' },
    ],
  },
  features: {
    index: '01',
    eyebrow: '功能',
    title: '该有的能力，一个不少',
    sub: '从普通文件到种子做种，从桌面托盘到远程 Web，全部围绕低资源占用设计。',
    items: [
      {
        title: '并发分片下载',
        desc: 'HTTP / HTTPS / FTP / WebDAV 并发分片、断点续传、完整性校验；AIMD 自适应并发、多镜像故障转移、按 host 熔断与智能重试。',
      },
      {
        title: 'BitTorrent 内置',
        desc: '磁力链接与种子下载、做种、DHT / PEX、分享率与做种时长上限、选择性下载与顺序下载（边下边播）、导出 .torrent。',
      },
      {
        title: '远程 Web 管理',
        desc: '可选远程 HTTP 服务自带 Web 前端：手机或另一台电脑即可管理任务；支持 TLS 终止、内置用户 + OIDC OAuth 登录与登录限速。',
      },
      {
        title: '原生界面，极低内存',
        desc: 'UI 用 mygo 原生控件自绘，整个项目 CGO_ENABLED=0 纯 Go，无 Electron / Qt；托盘常驻内存比 Electron 类方案低一个数量级。',
      },
      {
        title: '浏览器接力与 letgo://',
        desc: 'Chrome / Firefox 扩展经本地端口一键接管下载，letgo:// URL 协议支持冷启动与单实例转发；剪贴板监视自动弹出新建任务。',
      },
      {
        title: '全平台安装包',
        desc: 'Windows MSI/EXE、macOS DMG/ZIP/PKG、Linux Flatpak 与 x86_64 / aarch64 / armv7 / LoongArch 的 deb、rpm、Arch 包。',
      },
    ],
  },
  design: {
    index: '02',
    eyebrow: '设计',
    title: '为什么这么做',
    sub: '三条原则贯穿整个项目：少占内存、职责分离、契约先行。',
    items: [
      {
        title: '用原生 UI 换低内存',
        desc: '托盘常驻时只保留托盘运行时与一条 UI 通道；没有界面会话、也没有活动任务时，下载引擎会主动退出。',
      },
      {
        title: '拆成进程，各自只知道自己该知道的',
        desc: '托盘不直接链接存储、调度器、协议与 BitTorrent；释放引擎之后，常驻内存里只剩托盘本身。',
      },
      {
        title: '契约先行',
        desc: '所有跨进程调用都走同一份方法契约，桌面端、远程 API 与 Web 前端自动同步，不需要在多处重复实现。',
      },
    ],
    shotAlt: 'Windows 任务管理器中 LetGo 界面进程的内存占用',
    shotCaption: 'Windows 10 实机任务管理器：界面进程 64.4 MB、托盘进程 14.7 MB，同机 Edge 进程 101 MB。',
  },
  arch: {
    index: '03',
    eyebrow: '架构',
    title: '四个进程，按需启动',
    sub: '三进程架构外加一个独立的终端界面：谁需要谁启动，用完就退出。',
    cols: ['进程', '职责', '何时存在'],
    procs: [
      ['letgo', '托盘、单实例锁、letgo:// 转发、浏览器接力，UI 与引擎的进程管理', '常驻'],
      ['letgo-ui', 'mygo 原生窗口：任务列表、设置、详情面板', '有界面时'],
      ['letgo-engine', 'SQLite、调度器、下载引擎、协议、BitTorrent', '有任务或远程服务时'],
      ['letgo-tui', '基于 Bubble Tea 的全屏终端界面，独立二进制', '手动运行时'],
    ],
    platformsLabel: '安装包覆盖',
    platforms: [
      { os: 'Windows', arch: 'x86_64 · ARM64', fmt: 'MSI / EXE' },
      { os: 'macOS', arch: 'Apple Silicon · Intel', fmt: 'DMG / ZIP / PKG' },
      { os: 'Linux', arch: 'x86_64 · ARM64 · ARMv7', fmt: 'Flatpak · deb · rpm · Arch' },
      { os: 'LoongArch', arch: '旧世界 ABI 1.0 · 新世界 ABI 2.0', fmt: 'deb · rpm · Arch' },
    ],
  },
  demos: {
    index: '04',
    eyebrow: '在线试用',
    title: '先试，再装',
    sub: '两个界面都在你的浏览器里真实运行：桌面端是 Go 编译的 WebAssembly，远程端是内嵌 Web 前端的演示实例。数据均为演示数据。',
    desktop: {
      title: '桌面版界面',
      tag: 'mygo 原生 UI → WASM',
      desc: 'mygoui 编译为 wasm 在浏览器中运行，任务进度、BT 详情、设置页全部可点。',
      cta: '打开桌面演示',
      alt: 'LetGo 桌面版界面预览',
    },
    remote: {
      title: '远程 Web 管理',
      tag: '内置前端 + 内存 mock',
      desc: '与发行版完全相同的 Web 前端，配一层内存 mock 服务：登录、任务管理、限速设置均可交互。',
      cta: '打开远程演示',
      alt: 'LetGo 远程 Web 管理预览',
    },
  },
  gallery: {
    index: '05',
    eyebrow: '界面',
    title: '界面长这样',
    sub: '桌面端与远程 Web 共用同一套契约，界面语言与主题都能切换。',
    tabs: [
      {
        id: 'main',
        label: '任务列表',
        src: '/screens/remote-main-dark.webp',
        caption: '远程 Web 管理的任务列表（深色主题）：分组、筛选、进度、速度与剩余时间一屏看清。',
      },
      {
        id: 'detail',
        label: '任务详情',
        src: '/screens/remote-detail-dark.webp',
        caption: 'BitTorrent 任务详情：分片进度、连接数、分享率与 Tracker 列表。',
      },
      {
        id: 'settings',
        label: '设置',
        src: '/screens/remote-settings-dark.webp',
        caption: '设置页与桌面端共用同一套配置项，改动实时生效。',
      },
      {
        id: 'light',
        label: '浅色主题',
        src: '/screens/remote-main-light.webp',
        caption: '远程 Web 界面支持浅色、深色与跟随系统三种主题。',
      },
      {
        id: 'mobile',
        label: '手机管理',
        src: '/screens/remote-mobile-dark.webp',
        caption: '手机上打开同一个远程地址，就能查看与管理全部任务。',
      },
      {
        id: 'desktop',
        label: '桌面端',
        src: '/screens/desktop-detail.webp',
        caption: 'Windows 实机：任务详情窗口与分片进度热力图。',
      },
      {
        id: 'full',
        label: '实机全景',
        src: '/screens/desktop-full.webp',
        caption: 'Windows 10 实机：主界面、任务详情窗口与任务管理器里的内存占用。',
      },
    ],
    note: '远程 Web 截图为演示数据；Windows 实机截图拍摄于更名前的 lgdm 版本，界面与当前 LetGo 一致。',
  },
  compare: {
    index: '06',
    eyebrow: '对比',
    title: '和其他方案比',
    sub: '同一件事的不同做法：自绘原生界面、按需进程，还是把浏览器内核一起打包。',
    cols: ['能力', 'LetGo', 'Electron 类方案', '纯命令行方案'],
    rows: [
      ['界面', 'mygo 原生控件自绘', '内置 Chromium', '无界面，需另配 GUI'],
      ['常驻内存', '托盘常驻，界面进程约 64 MB（实测）', '常见 100 MB 以上', '取决于所配 GUI'],
      ['BitTorrent', '内置：磁力、种子、做种、DHT / PEX', '视具体实现', '多数内置'],
      ['远程 Web 管理', '自带前端，含登录与限速', '多数需要第三方方案', '需自行搭建前端'],
      ['浏览器接力', 'Chrome / Firefox 扩展', '部分支持', '依赖第三方扩展'],
      ['终端界面', '内置 letgo tui', '通常没有', '命令行本身'],
      ['安装包覆盖', 'Windows / macOS / Linux / 龙芯', '视具体实现', '需自行部署'],
      ['许可证', 'MPL 2.0', '各不相同', '各不相同'],
    ],
    note: '对比为通用情况，具体取决于所选实现。',
  },
  faq: {
    index: '07',
    eyebrow: '常见问题',
    title: '你可能想知道的',
    items: [
      {
        q: 'LetGo 是免费开源的吗？',
        a: '是。项目采用 Mozilla Public License 2.0，源码与全部构建脚本都在 GitHub 上。',
      },
      {
        q: '支持哪些系统和 CPU 架构？',
        a: 'Windows（x86_64 / ARM64）、macOS（Apple Silicon / Intel）、Linux（x86_64 / ARM64 / ARMv7），以及龙芯 LoongArch（旧世界 ABI 1.0 与新世界 ABI 2.0）。',
      },
      {
        q: '能下载 BitTorrent 和磁力链接吗？',
        a: '可以。BitTorrent 是内置能力：磁力链接与种子文件下载、做种、DHT / PEX、选择性下载、顺序下载（边下边播）、导出 .torrent。',
      },
      {
        q: '内存占用真的很低吗？',
        a: '托盘常驻时只保留托盘运行时与一条界面通道；没有界面会话、也没有活动任务时引擎会主动退出。Windows 实机截图中界面进程为 64.4 MB，同机 Chromium 内核的 Edge 进程为 101 MB。',
      },
      {
        q: '怎么在手机或另一台电脑上管理任务？',
        a: '在「设置 → 远程服务」里开启 API 与内嵌 Web 前端，然后用手机或另一台电脑的浏览器访问同一个地址即可。支持内置用户与 OIDC OAuth 登录、TLS 终止和登录限速。',
      },
      {
        q: '浏览器扩展怎么配合使用？',
        a: 'Chrome / Firefox 扩展通过本地端口把下载交给 LetGo 接管；此外还支持 letgo:// URL 协议（冷启动与单实例转发）和剪贴板监视。',
      },
      {
        q: '没有图形界面也能用吗？',
        a: '可以。letgo -no-gui 让托盘与引擎在后台运行；letgo config 命令行覆盖设置页的全部配置项；letgo tui 提供全屏终端界面。',
      },
      {
        q: '界面有哪些语言？',
        a: '简体中文、繁体中文、English、日本語、Deutsch、Русский，共六种，桌面端与远程 Web 前端共用同一份语言包。',
      },
    ],
  },
  latest: {
    index: '08',
    eyebrow: '更新',
    title: '最近更新',
    sub: '共 {count} 个发布版本，全部可在 GitHub Releases 下载。',
    viewAll: '查看完整更新历史',
    published: '发布于',
    assets: '{count} 个文件',
    releasePage: 'Release 页',
    noNotes: '此版本未附更新说明，仅包含构建产物。',
    notesLangNote: '更新说明以中文发布。',
  },
  cta: {
    title: '现在就装上试试',
    sub: '一个安装包，四个按需启动的进程。不用了随时卸载，不留常驻的浏览器内核。',
    primary: '下载最新版',
    secondary: '在线试用',
  },
  footer: {
    tagline: '纯 Go 跨平台下载管理器',
    license: 'Mozilla Public License 2.0',
    source: '源码仓库',
    issues: '反馈问题',
    usage: '使用指南',
    architecture: '架构文档',
    langHeading: '语言',
  },
  download: {
    title: '下载 LetGo',
    sub: '最新版本清单由页面加载时实时从 GitHub API 获取，下载按钮永远指向最新发布版本的正式资产。',
    repoLabel: '仓库地址',
    loading: '最新版本加载中…',
    latestPrefix: '最新版本',
    liveNote: '实时获取自 GitHub API',
    snapshotNote: '数据快照（获取失败时降级）',
    publishedAt: '发布于',
    fetchFailed: '实时获取失败，请直接访问 Releases 页面',
    yourPlatform: '你的平台',
    recommended: '推荐',
    groups: {
      windows: 'Windows',
      macos: 'macOS',
      linux: 'Linux',
      browser: '浏览器扩展',
      other: '其他',
    },
    historyTitle: '历史版本',
    historySub: '全部版本均可从 GitHub Releases 获取，共 {count} 个。',
    cols: ['版本', '发布日期', '资产数', '链接'],
    releasePage: 'Release 页',
  },
  changelog: {
    title: '更新历史',
    sub: '共 {count} 个版本，数据来自 GitHub Releases（本页为构建期快照；下载按钮实时指向最新版本）。',
    releasePage: 'Release 页',
    downloadAssets: '下载 {count} 个文件',
    noNotes: '此版本未附更新说明，仅包含构建产物。',
    notesLangNote: '更新说明以中文发布。',
  },
  demo: {
    back: '返回首页',
    desktop: {
      bar: '桌面版演示 —— mygoui 编译为 WebAssembly，在你的浏览器里运行',
      tag: '演示数据 · 不连接任何后端',
      other: '远程版演示',
      iframeTitle: 'LetGo 桌面版在线演示',
      note: '首次加载需下载约 7 MB 的 gzip 压缩 wasm（解压后约 30 MB）；界面中的任务进度为模拟数据，添加、暂停、删除、设置等操作都真实走通了应用的 UI 代码路径。',
    },
    remote: {
      bar: '远程 Web 管理演示 —— 与发行版内置前端同一套页面，配内存 mock 服务',
      tag: '登录账号 demo / 任意密码',
      other: '桌面版演示',
      iframeTitle: 'LetGo 远程 Web 管理在线演示',
      note: '任务进度、BT 详情与设置均为演示数据；真实使用时在「设置 → 远程服务」中开启 API，即可在手机或另一台电脑上访问同一个界面。',
    },
  },
  gate: {
    title: '选择语言',
    sub: 'Choose your language',
    zh: '中文',
    en: 'English',
  },
  notFound: {
    title: '页面不存在',
    sub: '这个地址没有内容。',
    zh: '回到中文首页',
    en: 'Back to the English home page',
  },
};

export type Dict = typeof zh;

const en: Dict = {
  htmlLang: 'en',
  langName: 'English',
  meta: {
    homeTitle: 'LetGo — a cross-platform download manager written from scratch in Go',
    homeDesc:
      'Native mygo UI, segmented parallel downloads, BitTorrent, browser handoff and a built-in remote web console. Pure Go — no Electron, no Qt.',
    downloadTitle: 'Download LetGo',
    downloadDesc: 'Get the latest LetGo installers for Windows, macOS, Linux and LoongArch, plus the Chrome and Firefox extensions.',
    changelogTitle: 'Changelog · LetGo',
    changelogDesc: 'Release notes and downloads for every LetGo release.',
    demoDesktopTitle: 'Try the desktop UI online · LetGo',
    demoDesktopDesc: 'Run the LetGo desktop UI in your browser (mygoui compiled to WebAssembly).',
    demoRemoteTitle: 'Try the remote web console online · LetGo',
    demoRemoteDesc: 'Try the LetGo remote web frontend in your browser (in-memory mock service, demo data).',
  },
  nav: {
    features: 'Features',
    design: 'Design',
    arch: 'Architecture',
    demos: 'Live demo',
    changelog: 'Changelog',
    download: 'Download',
    github: 'GitHub',
    menu: 'Open navigation menu',
    langSwitch: 'Switch language',
  },
  hero: {
    kicker: 'Go native · CGO_ENABLED=0',
    titleLead: 'A featherweight',
    titleEm: 'cross-platform download manager',
    sub: 'Native mygo UI, segmented parallel downloads, BitTorrent, browser handoff and a built-in remote web console. No Electron, no Qt — the whole project is pure Go.',
    ctaDownload: 'Download latest',
    ctaDemo: 'Try it online',
    ctaSource: 'View source',
    versionLoading: 'Loading latest release…',
    versionFail: 'Could not load the version — see the download page',
    versionLabel: 'Latest release',
    downloadPrefix: 'Download',
    metaLicense: 'MPL 2.0 open source',
    metaLangs: '6 UI languages',
    metaArch: 'x86_64 · ARM64 · ARMv7 · LoongArch',
    shotMainAlt: 'LetGo remote web console task list (dark theme, demo data)',
    shotSideAlt: 'LetGo desktop task details window (Windows screenshot)',
    chipLabel: 'UI process memory',
    chipNote: 'Edge on the same machine: 101 MB',
  },
  metrics: {
    items: [
      { value: '0', unit: 'CGO', label: 'Pure Go build, no C/C++ toolchain needed' },
      { value: '4', unit: 'processes', label: 'Tray, UI, engine and TUI start on demand' },
      { value: '64.4', unit: 'MB', label: 'UI process memory in the screenshot' },
      { value: '6', unit: 'languages', label: 'Simplified & Traditional Chinese, English, Japanese, German, Russian' },
    ],
  },
  features: {
    index: '01',
    eyebrow: 'Features',
    title: 'Every capability you expect, none missing',
    sub: 'From plain files to seeding torrents, from the desktop tray to the remote web console — all designed around a small resource footprint.',
    items: [
      {
        title: 'Segmented parallel downloads',
        desc: 'HTTP / HTTPS / FTP / WebDAV with parallel segments, resume and integrity checks; AIMD adaptive concurrency, multi-mirror failover, per-host circuit breaking and smart retries.',
      },
      {
        title: 'BitTorrent built in',
        desc: 'Magnet links and torrent files, seeding, DHT / PEX, ratio and seeding-time limits, selective and sequential download (stream while downloading), .torrent export.',
      },
      {
        title: 'Remote web console',
        desc: 'The optional remote HTTP service ships its own web frontend, so a phone or a second computer can manage tasks. TLS termination, built-in user plus OIDC OAuth login, and login rate limiting.',
      },
      {
        title: 'Native UI, tiny memory footprint',
        desc: 'The UI is drawn with native mygo controls and the whole project builds with CGO_ENABLED=0 — no Electron, no Qt. The resident tray uses an order of magnitude less memory than Electron-based tools.',
      },
      {
        title: 'Browser handoff and letgo://',
        desc: 'Chrome and Firefox extensions hand downloads over through a local port; the letgo:// URL scheme supports cold start and single-instance forwarding; clipboard watching pops up the new-task dialog.',
      },
      {
        title: 'Installers for every platform',
        desc: 'Windows MSI/EXE, macOS DMG/ZIP/PKG, Linux Flatpak plus deb, rpm and Arch packages for x86_64 / aarch64 / armv7 / LoongArch.',
      },
    ],
  },
  design: {
    index: '02',
    eyebrow: 'Design',
    title: 'Why it works this way',
    sub: 'Three principles run through the whole project: use less memory, separate responsibilities, define the contract first.',
    items: [
      {
        title: 'Trade a native UI for low memory',
        desc: 'While the tray is resident it keeps only the tray runtime and one UI channel. With no UI session and no active task, the download engine exits on its own.',
      },
      {
        title: 'Split into processes that only know what they need',
        desc: 'The tray does not link the store, scheduler, protocols or BitTorrent directly. Once the engine is released, only the tray remains in memory.',
      },
      {
        title: 'Contract first',
        desc: 'Every cross-process call goes through one method contract, so the desktop UI, the remote API and the web frontend stay in sync without duplicate implementations.',
      },
    ],
    shotAlt: 'Memory usage of the LetGo UI process in Windows Task Manager',
    shotCaption: 'Windows 10 Task Manager: UI process 64.4 MB, tray process 14.7 MB, an Edge process on the same machine 101 MB.',
  },
  arch: {
    index: '03',
    eyebrow: 'Architecture',
    title: 'Four processes, started on demand',
    sub: 'A three-process architecture plus a standalone terminal UI: each one starts when it is needed and exits when it is done.',
    cols: ['Process', 'Responsibility', 'When it runs'],
    procs: [
      ['letgo', 'Tray, single-instance lock, letgo:// forwarding, browser handoff, UI and engine process management', 'Always resident'],
      ['letgo-ui', 'Native mygo windows: task list, settings, details panel', 'While a window is open'],
      ['letgo-engine', 'SQLite, scheduler, download engine, protocols, BitTorrent', 'While tasks or the remote service run'],
      ['letgo-tui', 'Full-screen terminal UI built on Bubble Tea, separate binary', 'When started manually'],
    ],
    platformsLabel: 'Installer coverage',
    platforms: [
      { os: 'Windows', arch: 'x86_64 · ARM64', fmt: 'MSI / EXE' },
      { os: 'macOS', arch: 'Apple Silicon · Intel', fmt: 'DMG / ZIP / PKG' },
      { os: 'Linux', arch: 'x86_64 · ARM64 · ARMv7', fmt: 'Flatpak · deb · rpm · Arch' },
      { os: 'LoongArch', arch: 'Old-world ABI 1.0 · New-world ABI 2.0', fmt: 'deb · rpm · Arch' },
    ],
  },
  demos: {
    index: '04',
    eyebrow: 'Live demo',
    title: 'Try before you install',
    sub: 'Both interfaces really run in your browser: the desktop one is Go compiled to WebAssembly, the remote one is the bundled web frontend with an in-memory mock. All data is demo data.',
    desktop: {
      title: 'Desktop UI',
      tag: 'Native mygo UI → WASM',
      desc: 'mygoui compiled to wasm and running in the browser — task progress, BT details and the settings page are all clickable.',
      cta: 'Open the desktop demo',
      alt: 'Preview of the LetGo desktop UI',
    },
    remote: {
      title: 'Remote web console',
      tag: 'Bundled frontend + in-memory mock',
      desc: 'The exact web frontend shipped in the release, backed by an in-memory mock service: login, task management and rate limits are all interactive.',
      cta: 'Open the remote demo',
      alt: 'Preview of the LetGo remote web console',
    },
  },
  gallery: {
    index: '05',
    eyebrow: 'Interface',
    title: 'What it looks like',
    sub: 'The desktop UI and the remote web console share one contract, and both switch language and theme.',
    tabs: [
      {
        id: 'main',
        label: 'Task list',
        src: '/screens/remote-en-main-dark.webp',
        caption: 'The remote web console task list (dark theme): groups, filters, progress, speed and remaining time on one screen.',
      },
      {
        id: 'detail',
        label: 'Task details',
        src: '/screens/remote-en-detail-dark.webp',
        caption: 'BitTorrent task details: piece progress, connections, ratio and the tracker list.',
      },
      {
        id: 'settings',
        label: 'Settings',
        src: '/screens/remote-en-settings-dark.webp',
        caption: 'The settings page shares the same options as the desktop UI and applies changes live.',
      },
      {
        id: 'light',
        label: 'Light theme',
        src: '/screens/remote-en-main-light.webp',
        caption: 'The remote web console supports light, dark and follow-system themes.',
      },
      {
        id: 'mobile',
        label: 'On a phone',
        src: '/screens/remote-en-mobile-dark.webp',
        caption: 'Open the same remote address on a phone to inspect and manage every task.',
      },
      {
        id: 'desktop',
        label: 'Desktop',
        src: '/screens/desktop-detail.webp',
        caption: 'Windows, real machine: the task details window with the piece-progress heat map.',
      },
      {
        id: 'full',
        label: 'Full desktop',
        src: '/screens/desktop-full.webp',
        caption: 'Windows 10, real machine: main window, task details window and memory usage in Task Manager.',
      },
    ],
    note: 'Remote web screenshots use demo data. The Windows screenshots were taken on a build from before the lgdm → LetGo rename; the interface is the same.',
  },
  compare: {
    index: '06',
    eyebrow: 'Comparison',
    title: 'How it compares',
    sub: 'Different ways to do the same job: a self-drawn native UI with on-demand processes, or shipping a browser engine with it.',
    cols: ['Capability', 'LetGo', 'Electron-based tools', 'Command-line tools'],
    rows: [
      ['Interface', 'Self-drawn with native mygo controls', 'Bundled Chromium', 'No UI, needs a separate GUI'],
      ['Resident memory', 'Tray resident, UI process about 64 MB (measured)', 'Often 100 MB or more', 'Depends on the GUI you add'],
      ['BitTorrent', 'Built in: magnets, torrents, seeding, DHT / PEX', 'Depends on the tool', 'Most have it'],
      ['Remote web console', 'Bundled frontend with login and rate limiting', 'Usually needs a third-party add-on', 'You have to set up a frontend'],
      ['Browser handoff', 'Chrome and Firefox extensions', 'Partially supported', 'Third-party extensions'],
      ['Terminal UI', 'Built-in letgo tui', 'Usually none', 'The command line itself'],
      ['Installer coverage', 'Windows / macOS / Linux / LoongArch', 'Depends on the tool', 'Self-hosted'],
      ['License', 'MPL 2.0', 'Varies', 'Varies'],
    ],
    note: 'This is a general picture; details depend on the specific tool.',
  },
  faq: {
    index: '07',
    eyebrow: 'FAQ',
    title: 'Things you might wonder',
    items: [
      {
        q: 'Is LetGo free and open source?',
        a: 'Yes. It is licensed under the Mozilla Public License 2.0, and the source code and all build scripts live on GitHub.',
      },
      {
        q: 'Which systems and CPU architectures are supported?',
        a: 'Windows (x86_64 / ARM64), macOS (Apple Silicon / Intel), Linux (x86_64 / ARM64 / ARMv7) and LoongArch (old-world ABI 1.0 and new-world ABI 2.0).',
      },
      {
        q: 'Can it download BitTorrent and magnet links?',
        a: 'Yes. BitTorrent is built in: magnet links and torrent files, seeding, DHT / PEX, selective download, sequential download (stream while downloading) and .torrent export.',
      },
      {
        q: 'Is the memory footprint really that small?',
        a: 'While the tray is resident it keeps only the tray runtime and one UI channel, and the engine exits when there is no UI session and no active task. In the Windows screenshot the UI process uses 64.4 MB, while a Chromium-based Edge process on the same machine uses 101 MB.',
      },
      {
        q: 'How do I manage tasks from a phone or another computer?',
        a: 'Enable the API and the bundled web frontend under Settings → Remote service, then open the same address in a browser on your phone or another computer. Built-in user and OIDC OAuth login, TLS termination and login rate limiting are supported.',
      },
      {
        q: 'How do the browser extensions work?',
        a: 'The Chrome and Firefox extensions hand downloads to LetGo through a local port. The letgo:// URL scheme (cold start and single-instance forwarding) and clipboard watching are supported as well.',
      },
      {
        q: 'Can I use it without a graphical interface?',
        a: 'Yes. letgo -no-gui keeps the tray and engine running in the background; letgo config covers every setting from the command line; letgo tui gives you a full-screen terminal UI.',
      },
      {
        q: 'Which interface languages are available?',
        a: 'Simplified Chinese, Traditional Chinese, English, Japanese, German and Russian — six in total, shared by the desktop UI and the remote web frontend.',
      },
    ],
  },
  latest: {
    index: '08',
    eyebrow: 'Releases',
    title: 'Recent releases',
    sub: '{count} releases in total, all downloadable from GitHub Releases.',
    viewAll: 'See the full changelog',
    published: 'Published',
    assets: '{count} files',
    releasePage: 'Release page',
    noNotes: 'This release has no notes and only contains build artifacts.',
    notesLangNote: 'Release notes are published in Chinese.',
  },
  cta: {
    title: 'Install it and see for yourself',
    sub: 'One installer, four processes that start on demand. Uninstall whenever you like — no browser engine stays behind.',
    primary: 'Download latest',
    secondary: 'Try it online',
  },
  footer: {
    tagline: 'A pure-Go cross-platform download manager',
    license: 'Mozilla Public License 2.0',
    source: 'Source repository',
    issues: 'Report an issue',
    usage: 'Usage guide',
    architecture: 'Architecture docs',
    langHeading: 'Language',
  },
  download: {
    title: 'Download LetGo',
    sub: 'The latest release list is fetched live from the GitHub API when the page loads, so download links always point at the official assets of the newest release.',
    repoLabel: 'Repository',
    loading: 'Loading the latest release…',
    latestPrefix: 'Latest release',
    liveNote: 'Fetched live from the GitHub API',
    snapshotNote: 'Build-time snapshot (fallback after a failed fetch)',
    publishedAt: 'Published',
    fetchFailed: 'Live fetch failed — please open the Releases page directly',
    yourPlatform: 'Your platform',
    recommended: 'Recommended',
    groups: {
      windows: 'Windows',
      macos: 'macOS',
      linux: 'Linux',
      browser: 'Browser extensions',
      other: 'Other',
    },
    historyTitle: 'Previous releases',
    historySub: 'Every release is available from GitHub Releases — {count} in total.',
    cols: ['Release', 'Published', 'Assets', 'Link'],
    releasePage: 'Release page',
  },
  changelog: {
    title: 'Changelog',
    sub: '{count} releases, from GitHub Releases (a build-time snapshot; download links always point at the newest release).',
    releasePage: 'Release page',
    downloadAssets: 'Download {count} files',
    noNotes: 'This release has no notes and only contains build artifacts.',
    notesLangNote: 'Release notes are published in Chinese.',
  },
  demo: {
    back: 'Back to home',
    desktop: {
      bar: 'Desktop demo — mygoui compiled to WebAssembly, running in your browser',
      tag: 'Demo data · no backend involved',
      other: 'Remote demo',
      iframeTitle: 'LetGo desktop UI online demo',
      note: 'The first load downloads about 7 MB of gzip-compressed wasm (about 30 MB uncompressed). Task progress is simulated, while adding, pausing, deleting and settings all go through the real UI code paths.',
    },
    remote: {
      bar: 'Remote web console demo — the same pages as the bundled frontend, backed by an in-memory mock',
      tag: 'Sign in with demo / any password',
      other: 'Desktop demo',
      iframeTitle: 'LetGo remote web console online demo',
      note: 'Task progress, BT details and settings are demo data. In real use, enable the API under Settings → Remote service and open the same interface on a phone or another computer.',
    },
  },
  gate: {
    title: '选择语言',
    sub: 'Choose your language',
    zh: '中文',
    en: 'English',
  },
  notFound: {
    title: 'Page not found',
    sub: 'There is nothing at this address.',
    zh: '回到中文首页',
    en: 'Back to the English home page',
  },
};

export const dict: Record<Lang, Dict> = { zh, en };

/** 把 `{count}` 这类占位符替换成实际值。 */
export function fill(text: string, vars: Record<string, string | number>): string {
  return text.replace(/\{(\w+)\}/g, (_, key: string) => String(vars[key] ?? `{${key}}`));
}
