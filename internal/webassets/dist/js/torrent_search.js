/* =====================================================================
   torrent_search.js —— BT 种子搜索页（实验室功能）
   ---------------------------------------------------------------------
   搜索请求发给引擎侧 search_torrents（后端再调公开索引），避免浏览器
   直接访问外部索引时的 CORS 与代理不一致问题。

   与设置页一致：所有节点都用 UI.el 构造，不拼 innerHTML；外部索引返回的
   标题只作为文本节点内容，不会被当成 HTML 解析。
   ===================================================================== */

const TorrentSearchPage = (() => {
  'use strict';

  // 与后端 torrentsearch.allowedCategories 及桌面端分类下拉一致（不含成人分类）。
  const CATEGORIES = [
    { code: 0, labelKey: 'mainFilterAll' },
    { code: 100, labelKey: 'torrentSearchCategoryAudio' },
    { code: 200, labelKey: 'torrentSearchCategoryVideo' },
    { code: 300, labelKey: 'torrentSearchCategoryApps' },
    { code: 400, labelKey: 'torrentSearchCategoryGames' },
    { code: 600, labelKey: 'torrentSearchCategoryOther' },
  ];

  let categoryCode = 0;
  let items = [];
  let state = 'idle'; // idle | searching | done | error
  let errText = '';
  let seq = 0;        // 递增序号：忽略过期或已离开页面后的慢响应
  let bound = false;

  function bindOnce() {
    if (bound) return;
    bound = true;
    const form = UI.$('ts-form');
    if (form) {
      form.addEventListener('submit', (ev) => {
        ev.preventDefault();
        runSearch();
      });
    }
    const catSel = UI.$('ts-category');
    if (catSel) {
      catSel.addEventListener('change', () => {
        categoryCode = Number(catSel.value) || 0;
      });
    }
  }

  function renderCategories() {
    const catSel = UI.$('ts-category');
    if (!catSel) return;
    UI.clear(catSel);
    CATEGORIES.forEach((c) => {
      const opt = UI.el('option', { value: String(c.code), text: I18n.t(c.labelKey) });
      if (c.code === categoryCode) opt.selected = true;
      catSel.appendChild(opt);
    });
    catSel.value = String(categoryCode);
  }

  function renderStatus() {
    const node = UI.$('ts-status');
    if (!node) return;
    let text = '';
    if (state === 'idle') text = I18n.t('torrentSearchPrompt');
    else if (state === 'searching') text = I18n.t('torrentSearchSearching');
    else if (state === 'done') {
      text = items.length ? I18n.t('mainToolbarSearchResults', { count: String(items.length) }) : I18n.t('torrentSearchEmpty');
    } else if (state === 'error') {
      text = I18n.t('torrentSearchFailed', { err: errText });
    }
    node.textContent = text;

    const btn = UI.$('ts-submit');
    if (btn) {
      btn.disabled = state === 'searching';
      btn.textContent = I18n.t('torrentSearchButton');
    }
  }

  function formatDate(unixSec) {
    const n = Number(unixSec);
    if (!n || n <= 0) return '—';
    const d = new Date(n * 1000);
    if (Number.isNaN(d.getTime())) return '—';
    const m = String(d.getMonth() + 1).padStart(2, '0');
    const day = String(d.getDate()).padStart(2, '0');
    return d.getFullYear() + '-' + m + '-' + day;
  }

  function renderResults() {
    const host = UI.$('ts-results');
    if (!host) return;
    UI.clear(host);
    items.forEach((it) => {
      const head = UI.el('div', { class: 'ts-item-head' });
      head.appendChild(UI.el('span', { class: 'ts-item-name', text: it.name || it.info_hash, title: it.name || '' }));
      const status = String(it.status || '').toLowerCase();
      if (status === 'vip' || status === 'trusted') {
        head.appendChild(UI.el('span', { class: 'ts-badge', text: status.toUpperCase() }));
      }

      const meta = UI.el('div', {
        class: 'ts-item-meta',
        text: I18n.t('torrentSearchMeta', {
          size: UI.fmtBytes(it.size),
          seed: String(it.seeders || 0),
          leech: String(it.leechers || 0),
          date: formatDate(it.added),
        }),
      });

      const actions = UI.el('div', { class: 'ts-item-actions' });
      actions.appendChild(UI.el('button', {
        type: 'button',
        class: 'btn primary',
        text: I18n.t('torrentSearchDownload'),
        onclick: () => {
          if (it.magnet) TaskDialog.open('add', null, { url: it.magnet });
        },
      }));
      actions.appendChild(UI.el('button', {
        type: 'button',
        class: 'btn',
        text: I18n.t('torrentSearchCopyMagnet'),
        onclick: async () => {
          const ok = await UI.copyText(it.magnet || '');
          UI.toast(I18n.t(ok ? 'webCopied' : 'webCopyFailed'), ok ? 'ok' : 'bad');
        },
      }));

      host.appendChild(UI.el('div', { class: 'ts-item' }, [head, meta, actions]));
    });
  }

  async function runSearch() {
    const input = UI.$('ts-query');
    if (!input) return;
    const query = input.value.trim();
    if (!query) {
      input.focus();
      return;
    }
    const mySeq = ++seq;
    state = 'searching';
    errText = '';
    items = [];
    renderStatus();
    renderResults();
    try {
      const res = await API.call('search_torrents', { query: query, category: categoryCode });
      if (mySeq !== seq) return;
      items = (res && Array.isArray(res.results)) ? res.results : [];
      state = 'done';
    } catch (e) {
      if (mySeq !== seq) return;
      items = [];
      errText = (e && e.message) ? e.message : String(e || '');
      state = 'error';
    }
    renderStatus();
    renderResults();
  }

  function open() {
    bindOnce();
    renderCategories();
    renderStatus();
    renderResults();
    const input = UI.$('ts-query');
    if (input) input.focus();
  }

  // onClose 离开搜索页时作废旧请求并复位 loading 状态。
  function onClose() {
    seq++;
    if (state === 'searching') {
      state = 'idle';
      renderStatus();
    }
  }

  // relocalize 切语言后重画动态生成的下拉选项、按钮与状态/结果文案。
  function relocalize() {
    bindOnce();
    renderCategories();
    renderStatus();
    renderResults();
  }

  return { open, onClose, relocalize };
})();
