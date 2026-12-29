/* =====================================================================
   mock.js —— LetGo 远程管理前端「纯静态演示」拦截层
   ---------------------------------------------------------------------
   本文件必须在 i18n.js 等业务脚本之前加载：它覆盖 window.fetch，
   按 URL 拦截远程服务的全部端点，返回与 internal/remotehttp 真实
   服务端**完全同形**的 JSON：

     · 业务 API   POST /letgo.v1.DownloadService/<方法>
                  成功响应 = 契约层 DTO 原样序列化（无 ok 包装，
                  见 internal/rpc/httpx/server.go serveCall）；
                  失败响应 = {"ok":false,"error":"..."}（非 200）。
     · 认证 API   /auth/login  → {"token","user":{"id","username"}}
                  /auth/me     → publicUser {"id","username"}
                  /auth/logout → {"ok":true}
                  /auth/methods→ {"password":true,"oauth":false}
     · 只读端点   /disk /version /logs /torrent 都带 {"ok":true,...}
                  （见 remotehttp 的 disk.go / meta.go / torrent.go）。
     · 消息流     stream_messages 返回 NDJSON 流（Content-Type:
                  application/x-ndjson），每行一条 api.Message：
                  {"kind":"event","event":{"why":...,"task":...}}。
     · 语言包     /locales/<lang>.json 重写到本目录 locales/ 下，
                  交给原生 fetch 走静态文件，不改 i18n.js 源码。

   演示账号：demo / letgo（或任意非空用户名 + 任意非空密码）。
   ===================================================================== */

(function () {
  'use strict';

  if (window.__LETCO_DEMO_MOCK__) return; // 防重复装载
  window.__LETCO_DEMO_MOCK__ = true;

  var NATIVE_FETCH = window.fetch ? window.fetch.bind(window) : null;

  // BASE_DIR：从 mock.js 自身的 src 推断本演示目录，供语言包等静态
  // 资源把「根绝对路径」重写成「相对路径」，嵌入落地页任意子路径都能用。
  var BASE_DIR = (function () {
    var s = document.currentScript && document.currentScript.src;
    if (!s) return './';
    return s.slice(0, s.lastIndexOf('/') + 1);
  })();

  var SERVICE_PREFIX = '/letgo.v1.DownloadService/';
  // Go 零值时间在 JSON 里的形状；前端的 fmtDateTime 会把它显示成 "-"。
  var ZERO_TIME = '0001-01-01T00:00:00Z';

  function nowIso(offsetSec) {
    var d = new Date(Date.now() + (offsetSec || 0) * 1000);
    return d.toISOString().replace(/\.\d{3}Z$/, 'Z');
  }

  function json(status, obj) {
    return new Response(JSON.stringify(obj), {
      status: status,
      headers: { 'Content-Type': 'application/json' },
    });
  }

  function fail(status, msg) {
    return json(status, { ok: false, error: msg });
  }

  // ------------------------------------------------------------------
  // 设置快照：字段与 internal/api.Settings 的 JSON tag 一一对应，
  // 取值贴近 internal/settings.Defaults()（见 settings.go applyDefaults）。
  // ------------------------------------------------------------------

  function defaultSettings() {
    return {
      default_save_dir: '/home/demo/Downloads',
      default_threads: 4,
      min_chunk_size: 10485760,          // 10 MiB
      user_agent: 'Wget/1.21.3',
      cookies: '',
      ftp_passive: true,
      prealloc: true,
      task_sort: 'created_desc',
      proxy_mode: 'system',
      proxy_url: '',
      proxy_bypass: '',
      proxy_auto_config_url: '',
      limit_enabled: false,
      download_limit_kib: 0,
      upload_limit_kib: 0,
      light_mode: true,
      max_concurrent: 3,
      max_retries: 8,
      stall_timeout_sec: 60,
      auto_start: false,
      start_minimized: false,
      resume_on_startup: true,
      confirm_before_exit: true,
      desktop_notifications: true,
      clipboard_watch: false,
      post_download_action: '',
      post_download_script: '',
      log_level: 'info',
      language: '',                       // 空 = 跟随系统
      rpc_transport: 'grpc',
      bt_port: 6881,
      bt_max_peers: 50,
      bt_max_download_conns: 50,
      bt_max_upload_conns: 50,
      bt_download_limit_kib: 0,
      bt_upload_limit_kib: 0,
      bt_dht: true,
      bt_pex: true,
      bt_seed_ratio: 2.0,
      bt_seed_time_limit_min: 0,
      bt_max_seeding: 2,
      bt_max_uploading: 2,
      bt_seed_rotate_min: 10,
      bt_seed_min_dwell_min: 3,
      bt_max_concurrent: 2,
      bt_trackers: '',
      bt_max_unverified_mib: 32,
      bt_max_peer_req_kib: 256,
      bt_peers_high_water: 200,
      bt_encryption: 'preferred',
      bt_http_tracker: true,
      bt_udp_tracker: true,
      bt_ipv6_mode: 'dual',
      bt_local_discovery: true,
      bt_utp: true,
      bt_upnp: true,
      adaptive_enabled: true,
      adaptive_concurrency: true,
      adaptive_retry: true,
      multi_source: true,
      bandwidth_broker: true,
      adaptive_min_concurrency: 1,
      adaptive_max_concurrency: 32,
      bandwidth_bt_download_weight: 2,
      bandwidth_bt_upload_weight: 1,
      bandwidth_schedule: '',
      // 远程 HTTP 服务：演示环境按「已启用」呈现（真实默认是关闭）。
      remote_enabled: true,
      remote_mode: 'api',
      remote_host: '127.0.0.1',
      remote_port: 18710,
      remote_static_dir: '',
      remote_tls_cert: '',
      remote_tls_key: '',
      remote_oauth_config: '',
    };
  }

  var settings = defaultSettings();

  // ------------------------------------------------------------------
  // 任务数据：9 条，覆盖全部 7 种状态与 HTTP(S)/BT 两类协议。
  // chunk 布局与引擎一致：chunk_ranges 是 [start0,end0,start1,end1,...]
  // 的扁平数组，chunk_progress 是每个分块从自身起点算的已下字节。
  // ------------------------------------------------------------------

  var nextTaskId = 10;

  function buildChunkLayout(total, count) {
    var ranges = [];
    var progress = [];
    var size = Math.max(1, Math.ceil(total / count));
    for (var i = 0; i < count; i++) {
      var s = i * size;
      var e = Math.min(s + size, total);
      ranges.push(s, e);
      progress.push(0);
    }
    return { ranges: ranges, progress: progress };
  }

  // 把 downloaded 均匀摊到各分块上（模拟引擎顺序推进的分块进度）。
  function spreadProgress(task) {
    var n = task.chunk_count;
    for (var i = 0; i < n; i++) {
      var s = task.chunk_ranges[i * 2];
      var e = task.chunk_ranges[i * 2 + 1];
      var size = e - s;
      var v = task.downloaded - s;
      if (v < 0) v = 0;
      if (v > size) v = size;
      task.chunk_progress[i] = v;
    }
  }

  function makeTask(spec) {
    var total = spec.total_size || 0;
    var count = spec.chunk_count || 8;
    var layout = buildChunkLayout(total, count);
    var t = {
      id: spec.id,
      url: spec.url,
      save_path: spec.save_path,
      protocol: spec.protocol,
      total_size: total,
      downloaded: 0,
      support_range: true,
      etag: '',
      last_modified: '',
      is_allocated: total > 0,
      chunk_count: count,
      min_chunk_size: settings.min_chunk_size,
      chunk_progress: layout.progress,
      chunk_ranges: layout.ranges,
      status: spec.status,
      auth_data: '',
      error_message: spec.error_message || '',
      created_at: spec.created_at,
      updated_at: spec.updated_at || nowIso(),
      completed_at: spec.completed_at || ZERO_TIME,
      priority: spec.priority || 0,
    };
    if (spec.digest) { t.digest = spec.digest; t.digest_algorithm = spec.digest_algorithm || 'sha256'; }
    if (spec.error_kind) t.error_kind = spec.error_kind;
    if (spec.final_url) t.final_url = spec.final_url;
    if (spec.group) t.group = spec.group;
    if (spec.mirrors) t.mirrors = spec.mirrors;
    if (spec.scheduled_start_at) t.scheduled_start_at = spec.scheduled_start_at;
    if (spec.scheduled_stop_at) t.scheduled_stop_at = spec.scheduled_stop_at;
    if (spec.download_limit_kib) t.download_limit_kib = spec.download_limit_kib;
    if (spec.upload_limit_kib) t.upload_limit_kib = spec.upload_limit_kib;
    // BT 字段（契约里全部 omitempty）
    if (spec.protocol === 'BT') {
      if (spec.bt_file) t.bt_file = spec.bt_file;
      t.bt_trackers = spec.bt_trackers || [
        'udp://tracker.opentrackr.org:1337/announce',
        'udp://tracker.torrent.eu.org:451/announce',
        'https://torrent.ubuntu.com/announce',
      ];
      if (spec.bt_sequential) t.bt_sequential = true;
      if (spec.bt_files) t.bt_files = spec.bt_files;
      if (spec.bt_uploaded) t.bt_uploaded = spec.bt_uploaded;
      if (spec.bt_force_seeding) t.bt_force_seeding = true;
      if (spec.bt_seed_stopped) t.bt_seed_stopped = true;
    }
    if (total > 0) {
      t.downloaded = Math.round(total * (spec.fraction || 0));
      spreadProgress(t);
    }
    recomputeEta(t);
    return t;
  }

  // ETA 与置信区间：仅在下载中且有速度估算时有意义。
  function recomputeEta(t) {
    delete t.eta_seconds; delete t.eta_low; delete t.eta_high;
    if (t.status !== 'Downloading' || !(t.total_size > 0) || !(t.downloaded < t.total_size)) return;
    var speed = t._speed || 0;
    if (speed <= 0) return;
    var secs = Math.max(1, Math.round((t.total_size - t.downloaded) / speed));
    t.eta_seconds = secs;
    t.eta_low = Math.round(secs * 0.8);
    t.eta_high = Math.round(secs * 1.35);
  }

  var M1 = 'magnet:?xt=urn:btih:';
  var HASH_DEBIAN = '3ad1e37c4f2b8f57a0c4e1b9d6f2a8c35e7d9b12';
  var HASH_UBUNTU = '9f2c41ba77e0d35c861b4af92d0e7c58a1b3d6f4';
  var HASH_ARCH = 'd41d8cd98f00b204e9800998ecf8427e0a1b2c3d';

  var tasks = [
    makeTask({
      id: '1', url: 'https://releases.ubuntu.com/24.04.1/ubuntu-24.04.1-desktop-amd64.iso',
      save_path: '/home/demo/Downloads/ubuntu-24.04.1-desktop-amd64.iso', protocol: 'HTTPS',
      total_size: 2338562048, status: 'Downloading', fraction: 0.42, group: '系统镜像',
      created_at: nowIso(-7200), final_url: 'https://mirror.nju.edu.cn/ubuntu-releases/24.04.1/ubuntu-24.04.1-desktop-amd64.iso',
      mirrors: ['https://mirror.nju.edu.cn/ubuntu-releases/24.04.1/ubuntu-24.04.1-desktop-amd64.iso'],
    }),
    makeTask({
      id: '2', url: 'http://ipv4.download.thinkbroadband.com/1GB.zip',
      save_path: '/home/demo/Downloads/1GB.zip', protocol: 'HTTP',
      total_size: 1073741824, status: 'Downloading', fraction: 0.11,
      created_at: nowIso(-3600),
    }),
    makeTask({
      id: '3', url: M1 + HASH_DEBIAN + '&dn=debian-13.2.0-amd64-DVD-1.iso&tr=udp%3A%2F%2Ftracker.opentrackr.org%3A1337%2Fannounce',
      save_path: '/home/demo/Downloads/debian-13/debian-13.2.0-amd64-DVD-1.iso', protocol: 'BT',
      total_size: 3841982464, status: 'Downloading', fraction: 0.63, group: '系统镜像',
      bt_uploaded: 134217728, bt_sequential: false, created_at: nowIso(-86400),
      digest_algorithm: 'sha1', digest: HASH_DEBIAN,
    }),
    makeTask({
      id: '4', url: M1 + HASH_UBUNTU + '&dn=ubuntu-minimal-24.04-desktop-amd64.iso&tr=udp%3A%2F%2Ftracker.torrent.eu.org%3A451%2Fannounce',
      save_path: '/home/demo/Downloads/ubuntu-minimal-24.04-desktop-amd64.iso', protocol: 'BT',
      total_size: 261094912, status: 'Seeding', fraction: 1, group: '系统镜像',
      bt_uploaded: 597688320, created_at: nowIso(-172800), completed_at: nowIso(-86400),
      digest_algorithm: 'sha1', digest: HASH_UBUNTU,
    }),
    makeTask({
      id: '5', url: 'https://download.blender.org/peach/bigbuckbunny_movies/BigBuckBunny_320x180.mp4',
      save_path: '/home/demo/Downloads/BigBuckBunny_320x180.mp4', protocol: 'HTTPS',
      total_size: 64459946, status: 'Paused', fraction: 0.45, group: '影音',
      created_at: nowIso(-259200),
    }),
    makeTask({
      id: '6', url: 'http://ftp.gnu.org/gnu/bash/bash-5.2.15.tar.gz',
      save_path: '/home/demo/Downloads/bash-5.2.15.tar.gz', protocol: 'HTTP',
      total_size: 10691022, status: 'Completed', fraction: 1,
      created_at: nowIso(-604800), completed_at: nowIso(-600000),
      etag: '"6550c8f2-a2e8e"',
      digest_algorithm: 'sha256', digest: 'd387d492c34ee51e9e5d4c9c8f7b3e5f6c9a1d2e3f4a5b6c7d8e9f0a1b2c3d4e',
    }),
    makeTask({
      id: '7', url: M1 + HASH_ARCH + '&dn=archlinux-2026.12.01-x86_64.iso&tr=https%3A%2F%2Ftorrent.archlinux.org%2Fannounce',
      save_path: '/home/demo/Downloads/archlinux-2026.12.01-x86_64.iso', protocol: 'BT',
      total_size: 1217385472, status: 'Pending', fraction: 0, group: '系统镜像',
      created_at: nowIso(-120),
    }),
    makeTask({
      id: '8', url: 'http://old.kernel.org/pub/linux/kernel/v5.x/linux-5.15.160.tar.xz',
      save_path: '/home/demo/Downloads/linux-5.15.160.tar.xz', protocol: 'HTTP',
      total_size: 138374496, status: 'Failed', fraction: 0.28,
      error_message: '连接超时：源服务器在 60 秒内未响应（已重试 8 次）', error_kind: 'timeout',
      created_at: nowIso(-432000),
    }),
    makeTask({
      id: '9', url: 'https://example.com/files/2026-holiday-photos.zip',
      save_path: '/home/demo/Downloads/2026-holiday-photos.zip', protocol: 'HTTPS',
      total_size: 4294967296, status: 'FileLost', fraction: 0.97,
      error_message: '本地文件已被移动或删除', error_kind: 'permission',
      created_at: nowIso(-1209600), completed_at: nowIso(-1100000),
    }),
  ];

  // is_preparing 的内部标记：任务 7 刚添加，处于元数据准备阶段。
  var preparingFlags = { '7': true };

  function findTask(id) {
    for (var i = 0; i < tasks.length; i++) if (tasks[i].id === id) return tasks[i];
    return null;
  }

  // cloneTask 产出去掉内部字段（_ 前缀）的纯契约快照，供响应与事件使用。
  function cloneTask(t) {
    if (!t) return null;
    var out = {};
    for (var k in t) {
      if (Object.prototype.hasOwnProperty.call(t, k) && k.charAt(0) !== '_') out[k] = t[k];
    }
    out.chunk_progress = (t.chunk_progress || []).slice();
    out.chunk_ranges = (t.chunk_ranges || []).slice();
    if (t.bt_files) out.bt_files = t.bt_files.slice();
    if (t.bt_trackers) out.bt_trackers = t.bt_trackers.slice();
    if (t.mirrors) out.mirrors = t.mirrors.slice();
    return out;
  }

  // ------------------------------------------------------------------
  // 全局累计流量（模拟持久累计口径：删除任务不清零）。
  // ------------------------------------------------------------------

  var totalDownloaded = 41 * 1073741824 + 337018880;
  var totalUploaded = 6 * 1073741824 + 649107456;

  // ------------------------------------------------------------------
  // 事件广播：NDJSON 流订阅者集合 + 600ms 模拟推进定时器。
  // ------------------------------------------------------------------

  var subscribers = new Set();
  var enc = new TextEncoder();

  function pushMessage(msg) {
    var line = enc.encode(JSON.stringify(msg) + '\n');
    subscribers.forEach(function (sink) {
      try { sink(line); } catch (e) { /* 流已关闭：交给 cancel 清理 */ }
    });
  }

  function eventMsg(ev) {
    return { kind: 'event', event: ev };
  }

  function broadcastTask(t, why) {
    var ev = {
      why: why,
      task: cloneTask(t),
      speed_bps: t._speed || 0,
      upload_bps: 0,
      total_downloaded: totalDownloaded,
      total_uploaded: totalUploaded,
    };
    if (why === 'progress' && t.eta_seconds) {
      ev.eta_seconds = t.eta_seconds;
      if (t.eta_low) ev.eta_low = t.eta_low;
      if (t.eta_high) ev.eta_high = t.eta_high;
    }
    pushMessage(eventMsg(ev));
  }

  var TICK_MS = 600;

  // 每个 tick：推进下载中/做种中的任务，然后广播一条全局 speed 事件。
  setInterval(function () {
    var downDelta = 0;
    var upDelta = 0;
    tasks.forEach(function (t) {
      if (t.status === 'Downloading') {
        // 400 KB ~ 3.2 MB / tick，带抖动，像真实带宽。
        var v = Math.round((400 * 1024 + Math.random() * 2.8 * 1024 * 1024) * (t.protocol === 'BT' ? 0.7 : 1));
        var before = t.downloaded;
        t.downloaded = Math.min(t.total_size, t.downloaded + v);
        var actual = t.downloaded - before;
        downDelta += actual;
        t._speed = actual / (TICK_MS / 1000);
        spreadProgress(t);
        if (t.protocol === 'BT') {
          t.bt_uploaded = (t.bt_uploaded || 0) + Math.round(actual * 0.15);
          upDelta += Math.round(actual * 0.15);
        }
        t.updated_at = nowIso();
        if (t.downloaded >= t.total_size) {
          // 下载完成：HTTP 直接完成；BT 进入做种。
          t.completed_at = nowIso();
          t._speed = 0;
          delete t.eta_seconds; delete t.eta_low; delete t.eta_high;
          if (t.protocol === 'BT') { t.status = 'Seeding'; } else { t.status = 'Completed'; }
          broadcastTask(t, t.status === 'Seeding' ? 'progress' : 'completed');
        } else {
          recomputeEta(t);
          broadcastTask(t, 'progress');
        }
      } else if (t.status === 'Seeding') {
        // 做种：只涨上传量，做种速度按 20~150 KB/s 抖动。
        var up = Math.round(20 * 1024 + Math.random() * 130 * 1024);
        t.bt_uploaded = (t.bt_uploaded || 0) + up;
        upDelta += up;
        t._upSpeed = up / (TICK_MS / 1000);
        t.updated_at = nowIso();
        broadcastTask(t, 'progress');
      }
    });
    totalDownloaded += downDelta;
    totalUploaded += upDelta;

    // 全局速度事件（契约：why:"speed" 时 task 为 nil）。
    pushMessage(eventMsg({
      why: 'speed',
      task: null,
      speed_bps: downDelta / (TICK_MS / 1000),
      upload_bps: upDelta / (TICK_MS / 1000),
      total_downloaded: totalDownloaded,
      total_uploaded: totalUploaded,
    }));
  }, TICK_MS);

  // ------------------------------------------------------------------
  // 列表筛选与排序（与 store.ListTasks 的 SQL 语义对齐，前端固定取
  // filter:"all" 后本地过滤，这里两种都支持）。
  // ------------------------------------------------------------------

  function displayName(t) {
    if (t.save_path) {
      var parts = String(t.save_path).split(/[\\/]+/).filter(Boolean);
      if (parts.length) return parts[parts.length - 1];
    }
    return t.url || '';
  }

  function listTasks(params) {
    var filter = (params && params.filter) || 'all';
    var sort = (params && params.sort) || 'created_desc';
    var out = tasks.filter(function (t) {
      if (!filter || filter === 'all') return true;
      return t.status.toLowerCase() === filter;
    });
    out.sort(function (a, b) {
      switch (sort) {
        case 'created_asc': return a.created_at < b.created_at ? -1 : 1;
        case 'name_asc': return displayName(a).localeCompare(displayName(b));
        case 'name_desc': return displayName(b).localeCompare(displayName(a));
        case 'completed_desc': return (b.completed_at || '') < (a.completed_at || '') ? -1 : 1;
        case 'completed_asc': return (a.completed_at || '') < (b.completed_at || '') ? -1 : 1;
        default: return a.created_at < b.created_at ? 1 : -1; // created_desc
      }
    });
    return { tasks: out.map(cloneTask) };
  }

  // ------------------------------------------------------------------
  // BT 详情（bt_info）：字段与 internal/api.BTDetail 对齐。
  // ------------------------------------------------------------------

  function btInfo(taskId) {
    var t = findTask(taskId);
    if (!t) return null;
    var total = t.total_size || 0;
    var downloaded = t.downloaded || 0;
    var pieceLength = 256 * 1024;
    var pieces = Math.max(1, Math.ceil(total / pieceLength));
    var bucketCount = 96; // piece_buckets 桶数
    var buckets = new Array(bucketCount);
    var complete = new Array(bucketCount);
    var done = total > 0 ? downloaded / total : 0;
    for (var i = 0; i < bucketCount; i++) {
      var frac = (i + 1) / bucketCount;
      // 已完成桶全满（255），边界桶部分填充，未完成桶留 0 或零星块。
      if (frac <= done) { buckets[i] = 255; complete[i] = 255; }
      else if (frac - done < 1 / bucketCount) {
        var v = Math.round(255 * Math.max(0, (done - (frac - 1 / bucketCount)) * bucketCount));
        buckets[i] = v; complete[i] = v;
      } else {
        buckets[i] = t.status === 'Seeding' ? 255 : Math.round(Math.random() * 24);
        complete[i] = t.status === 'Seeding' ? 255 : 0;
      }
    }
    var files = btFileList(t);
    var sumLen = files.reduce(function (s, f) { return s + f.length; }, 0) || total || 1;
    var perFileDone = total > 0 ? downloaded / sumLen : 0;
    var detail = {
      name: displayName(t).replace(/\.iso$/i, '') || 'demo-torrent',
      info_hash: (t.digest || ui_magnetHash(t.url) || '').toLowerCase(),
      total: sumLen,
      downloaded: Math.round(sumLen * perFileDone),
      uploaded: t.bt_uploaded || 0,
      speed_bps: t.status === 'Downloading' ? (t._speed || 0) : 0,
      upload_bps: t.status === 'Seeding' ? (t._upSpeed || 0) : (t.status === 'Downloading' ? (t._speed || 0) * 0.15 : 0),
      peers: t.status === 'Downloading' ? 7 + (Math.floor(Date.now() / 5000) % 9) : (t.status === 'Seeding' ? 3 : 0),
      total_peers: 64,
      seeders: 42,
      leechers: 9,
      piece_length: pieceLength,
      pieces: pieces,
      pieces_done: Math.round(pieces * done),
      piece_buckets: buckets,
      complete_piece_buckets: complete,
      seeding: t.status === 'Seeding',
      complete: downloaded >= total && total > 0,
      files: files.map(function (f) {
        return {
          path: f.path, length: f.length,
          completed: (t.bt_files && t.bt_files.indexOf(f.path) < 0) ? 0 : Math.round(f.length * Math.min(1, perFileDone + 0.02)),
          selected: !t.bt_files || t.bt_files.indexOf(f.path) >= 0,
        };
      }),
      trackers: t.bt_trackers || [],
      tracker_statuses: [
        { url: 'udp://tracker.opentrackr.org:1337/announce', status: 'ok', successes: 14, failures: 0 },
        { url: 'udp://tracker.torrent.eu.org:451/announce', status: 'ok', successes: 9, failures: 1 },
        { url: 'https://torrent.ubuntu.com/announce', status: 'timeout', message: 'announce 超时', successes: 2, failures: 3 },
      ],
      peer_list: makePeers(t),
      state: t.status === 'Seeding' ? 'seeding' : (t.status === 'Downloading' ? 'downloading' : (downloaded >= total ? 'completed' : 'searching')),
    };
    return detail;
  }

  function ui_magnetHash(url) {
    var m = String(url || '').match(/xt=urn:bt(?:ih|mh):([0-9a-f]+)/i);
    return m ? m[1] : '';
  }

  // 种子内文件清单：按任务 URL / infohash 给固定的假清单。
  function btFileList(t) {
    if (t.url.indexOf(HASH_DEBIAN) >= 0) {
      return [
        { path: 'debian-mixed.iso', length: 658509824 },
        { path: 'md5sums.txt', length: 8192 },
        { path: 'README.html', length: 32768 },
      ];
    }
    if (t.url.indexOf(HASH_ARCH) >= 0) {
      return [
        { path: 'archlinux/x86_64/archlinux-2026.12.01.iso', length: 1217349632 },
        { path: 'archlinux/x86_64/sha256sums.txt', length: 128 },
      ];
    }
    // 默认（ubuntu-minimal 等）：单文件种子。
    return [{ path: displayName(t), length: t.total_size || 261094912 }];
  }

  function makePeers(t) {
    if (t.status !== 'Downloading' && t.status !== 'Seeding') return undefined;
    var peers = [];
    var n = 4;
    for (var i = 0; i < n; i++) {
      var down = t.status === 'Downloading' ? Math.random() * 260 * 1024 : 0;
      var up = t.status === 'Seeding' ? Math.random() * 120 * 1024 : Math.random() * 30 * 1024;
      peers.push({
        addr: '203.0.113.' + (10 + i * 7) + ':' + (46000 + i * 313),
        source: i % 2 ? 'dht' : 'tracker',
        network: 'tcp',
        down_bps: down,
        up_bps: up,
        downloaded: Math.round(down * 240),
        uploaded: Math.round(up * 240),
        pieces: 4 + i * 17,
      });
    }
    return peers;
  }

  // ------------------------------------------------------------------
  // 体积探测（probe）：HTTP 回大小与文件名；magnet 回种子名与文件清单。
  // ------------------------------------------------------------------

  function probe(url) {
    url = String(url || '');
    if (/^magnet:/i.test(url)) {
      var hash = ui_magnetHash(url);
      var m = url.match(/[?&]dn=([^&]+)/);
      var name = m ? decodeURIComponent(m[1].replace(/\+/g, ' ')) : ('torrent-' + (hash || 'demo').slice(0, 8));
      var total = 256 * 1048576 + (parseInt(hash.slice(0, 4), 16) || 512) * 1024;
      return {
        total_size: total,
        bt_name: name,
        bt_files: [
          { path: name, length: total - 4096 },
          { path: 'info/about.txt', length: 4096 },
        ],
      };
    }
    if (/\.torrent($|\?|#)/i.test(url)) {
      return { total_size: 48 * 1024, bt_name: ui_base(url).replace(/\.torrent$/i, '') || 'demo', bt_files: [{ path: 'demo-file.bin', length: 48 * 1048576 }] };
    }
    var base = ui_base(url) || 'download.bin';
    // 按 URL 长度生成一个稳定的伪随机大小（32 MiB ~ 2 GiB）。
    var seed = 0;
    for (var i = 0; i < url.length; i++) seed = (seed * 31 + url.charCodeAt(i)) >>> 0;
    var size = 32 * 1048576 + (seed % 2000) * 1048576;
    return { total_size: size, filename: base };
  }

  function ui_base(p) {
    var clean = String(p || '').split(/[?#]/)[0];
    var parts = clean.split(/[\\/]+/).filter(Boolean);
    return parts.length ? parts[parts.length - 1] : '';
  }

  // ------------------------------------------------------------------
  // 业务方法分发表。返回 {status, body}；body 直接序列化为响应。
  // 注意：成功响应没有 ok 包装（httpx serveCall 直接编码 DTO），
  // Empty 结构体序列化为 {}。
  // ------------------------------------------------------------------

  var methods = {
    list: function (b) { return json(200, listTasks(b)); },

    add: function (b) {
      var url = String((b && b.url) || '').trim();
      if (!url) return fail(400, '下载链接为空');
      var isBT = /^magnet:/i.test(url) || /\.torrent($|\?|#)/i.test(url) || (b.protocol === 'BT');
      var id = String(nextTaskId++);
      var total = 0;
      if (isBT) { total = probe(url).total_size || 0; }
      else if (b.total_size) { total = b.total_size; }
      var t = makeTask({
        id: id, url: url,
        save_path: (b && b.save_path) || (settings.default_save_dir + '/' + (ui_base(url) || 'task-' + id)),
        protocol: b.protocol || (isBT ? 'BT' : (url.indexOf('https://') === 0 ? 'HTTPS' : 'HTTP')),
        total_size: total, status: 'Pending',
        chunk_count: (b && b.chunk_count) || 8,
        group: b.group, priority: b.priority || 0,
        bt_sequential: isBT && b.bt_sequential, bt_files: isBT ? b.bt_files : undefined,
        created_at: nowIso(),
      });
      t.min_chunk_size = (b && b.min_chunk_size) || settings.min_chunk_size;
      tasks.push(t);
      preparingFlags[id] = true;
      pushMessage(eventMsg({
        why: 'added', task: cloneTask(t), speed_bps: 0, upload_bps: 0,
        total_downloaded: totalDownloaded, total_uploaded: totalUploaded,
      }));
      return json(200, cloneTask(t));
    },

    start: function (b) {
      var t = findTask(b && b.id);
      if (!t) return fail(404, '任务不存在');
      if (t.protocol === 'BT' && t.status === 'Completed') t.status = 'Seeding';
      else t.status = 'Downloading';
      t.error_message = ''; delete t.error_kind;
      preparingFlags[t.id] = false;
      t.updated_at = nowIso();
      broadcastTask(t, 'resumed');
      return json(200, {}); // api.Empty
    },

    pause: function (b) {
      var t = findTask(b && b.id);
      if (!t) return fail(404, '任务不存在');
      if (t.status === 'Downloading' || t.status === 'Pending' || t.status === 'Seeding') t.status = 'Paused';
      t._speed = 0; t._upSpeed = 0;
      delete t.eta_seconds; delete t.eta_low; delete t.eta_high;
      t.updated_at = nowIso();
      broadcastTask(t, 'paused');
      return json(200, {});
    },

    reset_task: function (b) {
      var t = findTask(b && b.id);
      if (!t) return fail(404, '任务不存在');
      t.downloaded = 0;
      spreadProgress(t);
      t.status = 'Pending';
      t.completed_at = ZERO_TIME;
      t.error_message = ''; delete t.error_kind;
      t._speed = 0;
      delete t.eta_seconds; delete t.eta_low; delete t.eta_high;
      t.updated_at = nowIso();
      preparingFlags[t.id] = true;
      broadcastTask(t, 'progress');
      return json(200, {});
    },

    delete: function (b) {
      var idx = -1;
      for (var i = 0; i < tasks.length; i++) if (tasks[i].id === (b && b.id)) { idx = i; break; }
      if (idx < 0) return fail(404, '任务不存在');
      var id = tasks[idx].id;
      tasks.splice(idx, 1);
      delete preparingFlags[id];
      // 契约：删除事件 task 为 null。
      pushMessage(eventMsg({
        why: 'deleted', task: null, speed_bps: 0, upload_bps: 0,
        total_downloaded: totalDownloaded, total_uploaded: totalUploaded,
      }));
      return json(200, {});
    },

    set_priority: function (b) {
      var t = findTask(b && b.id);
      if (!t) return fail(404, '任务不存在');
      t.priority = Math.max(0, Math.min(2, Number(b.priority) || 0));
      t.updated_at = nowIso();
      broadcastTask(t, 'progress');
      return json(200, {});
    },

    edit_task: function (b) {
      var t = findTask(b && b.id);
      if (!t) return fail(404, '任务不存在');
      if (b.save_path) t.save_path = b.save_path;
      if (b.chunk_count && t.downloaded === 0) {
        var layout = buildChunkLayout(t.total_size || 1, b.chunk_count);
        t.chunk_count = b.chunk_count;
        t.chunk_ranges = layout.ranges;
        t.chunk_progress = layout.progress;
      }
      if (b.priority !== undefined) t.priority = b.priority;
      if (b.group !== undefined) { if (b.group) t.group = b.group; else delete t.group; }
      if (b.mirrors !== undefined) { if (b.mirrors && b.mirrors.length) t.mirrors = b.mirrors; else delete t.mirrors; }
      if (b.bt_trackers !== undefined && t.protocol === 'BT') t.bt_trackers = b.bt_trackers;
      if (b.scheduled_start_at) t.scheduled_start_at = b.scheduled_start_at; else delete t.scheduled_start_at;
      if (b.scheduled_stop_at) t.scheduled_stop_at = b.scheduled_stop_at; else delete t.scheduled_stop_at;
      if (b.download_limit_kib) t.download_limit_kib = b.download_limit_kib; else delete t.download_limit_kib;
      if (b.upload_limit_kib) t.upload_limit_kib = b.upload_limit_kib; else delete t.upload_limit_kib;
      t.updated_at = nowIso();
      broadcastTask(t, 'progress');
      return json(200, {});
    },

    set_bt_files: function (b) {
      var t = findTask(b && b.task_id);
      if (!t) return fail(404, '任务不存在');
      t.bt_files = (b.files || []).slice();
      t.updated_at = nowIso();
      broadcastTask(t, 'progress');
      return json(200, {});
    },

    export_torrent: function (b) {
      var t = findTask(b && b.id);
      if (!t) return fail(404, '任务不存在');
      if (t.protocol !== 'BT') return fail(400, '非 BT 任务无法导出种子');
      // 造一段可解码的假 bencode（真实导出是引擎重建的元数据；演示里
      // 只要形状对：[]byte 经 JSON 传输即 base64 字符串）。
      var name = displayName(t).replace(/\.iso$/i, '') || 'demo';
      var fake = 'd8:announce' + ':46udp://tracker.opentrackr.org:1337/announce' +
        '4:infod4:name' + ':' + name.length + ':' + name +
        '12:piece length:i262144ee' + 'e';
      return json(200, { data: btoa(fake) });
    },

    resume_seeding: function (b) {
      var t = findTask(b && b.id);
      if (!t) return fail(404, '任务不存在');
      t.status = 'Seeding';
      delete t.bt_seed_stopped;
      t.updated_at = nowIso();
      broadcastTask(t, 'resumed');
      return json(200, {});
    },

    stop_seeding: function (b) {
      var t = findTask(b && b.id);
      if (!t) return fail(404, '任务不存在');
      t.status = 'Completed';
      t.bt_seed_stopped = true;
      t._upSpeed = 0;
      t.updated_at = nowIso();
      broadcastTask(t, 'paused');
      return json(200, {});
    },

    is_preparing: function (b) {
      // 契约响应是 BoolResult：{"value":bool}
      return json(200, { value: !!preparingFlags[b && b.id] });
    },

    probe: function (b) { return json(200, probe(b && b.url)); },

    get_settings: function () { return json(200, JSON.parse(JSON.stringify(settings))); },

    save_settings: function (b) {
      // 真实服务端会做 Normalize；演示直接收下整份快照（前端总是提交
      // 完整设置对象，不会部分覆盖）。
      if (b && typeof b === 'object') settings = JSON.parse(JSON.stringify(b));
      return json(200, {});
    },

    reset_settings: function () {
      settings = defaultSettings();
      return json(200, JSON.parse(JSON.stringify(settings)));
    },

    reset_source_profiles: function () { return json(200, {}); },

    bt_info: function (b) {
      var d = btInfo(b && b.task_id);
      if (!d) return fail(404, '任务不存在');
      return json(200, d);
    },

    remote_builtin_get: function () {
      // 契约：读取响应永远不含密码；未禁用时 disabled 走 omitempty 省略。
      return json(200, { username: 'demo' });
    },

    remote_builtin_configure: function () { return json(200, {}); },

    oauth_binding_list: function () {
      return json(200, {
        bindings: [{ provider: 'github', subject: 'demo-8848', username: 'demo' }],
      });
    },

    oauth_binding_delete: function (b) {
      var out = [];
      (settings._bindings || []).forEach(function (x) {
        if (!(x.provider === (b && b.provider) && x.subject === (b && b.subject))) out.push(x);
      });
      return json(200, {});
    },
  };

  // ------------------------------------------------------------------
  // fetch 拦截。按 URL 路径匹配；未识别的请求透传给原生 fetch，
  // 让 app.css / js/*.js / locales/*.json 等静态文件照常由 http.server 提供。
  // ------------------------------------------------------------------

  window.fetch = function (input, init) {
    init = init || {};
    var url = typeof input === 'string' ? input : (input && input.url) || String(input);
    var method = (init.method || (input && input.method) || 'GET').toUpperCase();

    var resolved;
    try { resolved = new URL(url, document.baseURI); } catch (e) { return NATIVE_FETCH(input, init); }
    var path = resolved.pathname;

    // 语言包：把 i18n.js 发出的根绝对路径 /locales/<lang>.json 重写到
    // 本演示目录下的 locales/，其余原样交给原生 fetch（不改动 i18n.js）。
    if (path.indexOf('/locales/') >= 0) {
      return NATIVE_FETCH(BASE_DIR + 'locales/' + path.slice(path.lastIndexOf('/') + 1), { cache: 'no-cache' });
    }

    // ---- 认证端点 ----
    // 兼容「站点根路径」与「嵌入子路径」两种形态：api.js 发的是根绝对
    // 路径（/auth/...），嵌入时仍按后缀匹配拦截。

    if (endsWith(path, '/auth/methods')) {
      return Promise.resolve(json(200, { password: true, oauth: false }));
    }
    if (endsWith(path, '/auth/login') && method === 'POST') {
      return readJsonBody(init).then(function (body) {
        var username = String((body && body.username) || '').trim();
        var password = String((body && body.password) || '');
        if (!username || !password) return fail(400, '用户名或密码为空');
        // 演示环境：demo/letgo 或任意非空用户名密码都放行，统一签发内置用户会话。
        sessionActive = true;
        return json(200, {
          token: 'demo-session-token-' + Date.now(),
          user: { id: '1', username: 'demo' }, // 对齐 remotehttp publicUser
        });
      });
    }
    if (endsWith(path, '/auth/logout') && method === 'POST') {
      sessionActive = false;
      return Promise.resolve(json(200, { ok: true }));
    }
    if (endsWith(path, '/auth/me')) {
      return Promise.resolve(json(200, { id: '1', username: 'demo' }));
    }

    // ---- 只读监督者端点（带 ok 包装，形状见 remotehttp 各文件） ----

    if (endsWith(path, '/disk')) {
      return Promise.resolve(json(200, { ok: true, unset: false, free: 214 * 1073741824, total: 999 * 1073741824 }));
    }
    if (endsWith(path, '/version')) {
      return Promise.resolve(json(200, { ok: true, version: '1.0.0-demo', commit: 'mock', date: '2026-12-29' }));
    }
    if (endsWith(path, '/logs')) {
      var lines = [
        '2026-12-29 10:00:01 INFO  scheduler: 引擎启动完成（演示数据）',
        '2026-12-29 10:00:02 INFO  remotehttp: 远程服务已启动 http://127.0.0.1:18710 (api)',
        '2026-12-29 10:00:05 INFO  scheduler: 恢复下载 ubuntu-24.04.1-desktop-amd64.iso',
        '2026-12-29 10:00:07 WARN  bittorrent: tracker https://torrent.ubuntu.com/announce announce 超时，已重试',
        '2026-12-29 10:12:40 INFO  scheduler: bash-5.2.15.tar.gz 下载完成',
      ].join('\n');
      return Promise.resolve(json(200, { ok: true, unset: false, lines: lines }));
    }
    if (endsWith(path, '/torrent') && method === 'POST') {
      var fname = 'upload.torrent';
      try {
        if (init.body && typeof init.body.get === 'function') {
          var f = init.body.get('file');
          if (f && f.name) fname = String(f.name);
        }
      } catch (e) { /* FormData 读取失败就用默认名 */ }
      var clean = fname.replace(/[\\/]/g, '');
      if (!/\.torrent$/i.test(clean)) clean += '.torrent';
      return Promise.resolve(json(200, {
        ok: true, path: '/home/demo/.config/LetGo/torrents/' + clean, name: clean,
      }));
    }

    // ---- 业务 API ----

    if (path.indexOf(SERVICE_PREFIX) >= 0) {
      var name = path.slice(path.lastIndexOf('/') + 1);
      // 与真实服务端一致：未鉴权（无 Bearer token）一律 401，错误体形状
      // {"ok":false,"error":"..."}。
      var auth = (init.headers && (init.headers.Authorization || init.headers.authorization)) || '';
      if (name !== 'stream_messages' && !/^Bearer\s+\S+/i.test(String(auth))) {
        return Promise.resolve(fail(401, '缺少会话 token'));
      }
      if (name === 'stream_messages' && method === 'POST') {
        return Promise.resolve(openStream(auth));
      }
      var fn = methods[name];
      if (!fn) return Promise.resolve(fail(404, '未知方法 ' + name));
      return readJsonBody(init).then(function (body) {
        try {
          return fn(body || {});
        } catch (e) {
          return fail(500, '服务端内部错误');
        }
      });
    }

    // 其它请求（静态资源等）原样透传。
    return NATIVE_FETCH(input, init);
  };

  var sessionActive = false;

  function endsWith(s, suffix) {
    return s === suffix || s.slice(-suffix.length) === suffix;
  }

  // readJsonBody：fetch init 的 body 可能是字符串/FormData/Request，
  // 演示只关心 JSON 字符串体，其它情况回空对象。
  function readJsonBody(init) {
    var b = init && init.body;
    if (!b) return Promise.resolve({});
    if (typeof b === 'string') {
      try { return Promise.resolve(JSON.parse(b)); } catch (e) { return Promise.resolve({}); }
    }
    return Promise.resolve({});
  }

  // openStream：构造一条「永远挂着」的 NDJSON 流。每 ~600ms 的模拟 tick
  // 会把事件推给所有订阅者；客户端 abort（切设置页 / 登出）时清理订阅。
  // 响应形状对齐 httpx serveStream：Content-Type: application/x-ndjson，
  // 每行一个 api.Message JSON。
  function openStream(auth) {
    var sink = null;
    var stream = new ReadableStream({
      start: function (controller) {
        sink = function (line) {
          try { controller.enqueue(line); } catch (e) { /* 已关闭 */ }
        };
        subscribers.add(sink);
        // 连上立刻推一份全局速度快照，状态栏先动起来。
        sink(enc.encode(JSON.stringify(eventMsg({
          why: 'speed', task: null,
          speed_bps: 2.4 * 1024 * 1024, upload_bps: 210 * 1024,
          total_downloaded: totalDownloaded, total_uploaded: totalUploaded,
        })) + '\n'));
      },
      cancel: function () {
        if (sink) subscribers.delete(sink);
      },
    });
    return new Response(stream, {
      status: 200,
      headers: { 'Content-Type': 'application/x-ndjson' },
    });
  }
})();
