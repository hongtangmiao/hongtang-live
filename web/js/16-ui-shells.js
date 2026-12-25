'use strict';
// 多 UI 壳层适配器（Apple HIG / Material 3 / Fluent×像素 / Atlassian）与角落低干扰 UI 切换器
(function () {
  const isZh = () => (typeof lang !== 'undefined' ? lang === 'zh' : true);
  const TABS = [
    { id: 'home',   key: 'nav_home',   ti: 'ti-home' },
    { id: 'now',    key: 'nav_now',    ti: 'ti-clock' },
    { id: 'music',  key: 'nav_music',  ti: 'ti-music' },
    { id: 'videos', key: 'nav_videos', ti: 'ti-device-tv' },
    { id: 'status', key: 'nav_status', ti: 'ti-server-2' },
  ];

  const UI_ICON = '<svg viewBox="0 0 20 20" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><rect x="2.5" y="2.5" width="6" height="6" rx="1.5"/><rect x="11.5" y="2.5" width="6" height="6" rx="1.5"/><rect x="2.5" y="11.5" width="6" height="6" rx="1.5"/><rect x="11.5" y="11.5" width="6" height="6" rx="1.5"/></svg>';
  const THEME_ICON = '<svg viewBox="0 0 20 20" width="15" height="15" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true"><path d="M16 12.5A7 7 0 0 1 7.5 4a7 7 0 1 0 8.5 8.5Z"/></svg>';
  const MENU_ICON = '<svg viewBox="0 0 20 20" width="16" height="16" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" aria-hidden="true"><path d="M3 5.5h14M3 10h14M3 14.5h14"/></svg>';

  let inited = false;
  let lastRoute = 'home';

  function uiBtnHtml(cls) {
    return `<button class="hl-ui-btn ${cls || ''}" type="button" data-ui-trigger="1" aria-haspopup="menu" aria-expanded="false" title="UI">${UI_ICON}</button>`;
  }

  function langBtnHtml(cls) {
    return `<button class="lang-toggle ${cls || ''}" type="button" aria-label="言語 / 语言"><span data-lang="ja">日</span><span data-lang="zh">中</span></button>`;
  }

  function buildAppleNav() {
    const main = document.querySelector('.main');
    if (!main || document.getElementById('dsAppleNav')) return;
    const nav = document.createElement('header');
    nav.id = 'dsAppleNav';
    nav.className = 'ds-apple-nav';
    nav.innerHTML = `
      <div class="ds-apple-inner">
        <button class="ds-apple-brand" type="button" data-route="account">
          <span class="ds-apple-ava"><img class="self-avatar" src="img/avatar.png" alt=""></span>
          <span class="ds-apple-name">${esc(SITE.name || SITE.title || 'Live')}</span>
        </button>
        <nav class="ds-apple-seg" aria-label="Navigation">
          ${TABS.map(it => `<a class="ds-apple-tab" data-tab="${it.id}" href="#${it.id}"><span data-i18n="${it.key}">${t(it.key)}</span></a>`).join('')}
        </nav>
        <div class="ds-apple-tools">
          <button class="ds-apple-ico" type="button" data-theme-toggle="1" title="Theme" aria-label="Theme">${THEME_ICON}</button>
          ${langBtnHtml('ds-apple-lang')}
          ${uiBtnHtml('ds-apple-ui')}
        </div>
      </div>`;
    main.insertBefore(nav, main.firstChild);
  }

  function buildFluentCmd() {
    const main = document.querySelector('.main');
    if (!main || document.getElementById('dsFluentCmd')) return;
    const bar = document.createElement('div');
    bar.id = 'dsFluentCmd';
    bar.className = 'ds-fluent-cmd';
    bar.innerHTML = `
      <div class="ds-fl-left">
        <button class="ds-fl-btn" id="dsFluentNavBtn" type="button" aria-label="Toggle navigation">${MENU_ICON}</button>
        <span class="ds-fl-title" id="dsFluentTitle"></span>
      </div>
      <div class="ds-fl-right">
        <button class="ds-fl-btn" id="dsFluentRefresh" type="button"><i class="ti ti-refresh" aria-hidden="true"></i><span data-fl-txt="refresh"></span></button>
        <a class="ds-fl-btn" href="#stats"><i class="ti ti-cpu" aria-hidden="true"></i><span data-i18n="nav_stats">${t('nav_stats')}</span></a>
        ${langBtnHtml('ds-fl-lang')}
        ${uiBtnHtml('ds-fl-ui')}
      </div>`;
    main.insertBefore(bar, main.firstChild);

    bar.querySelector('#dsFluentNavBtn').addEventListener('click', () => {
      document.documentElement.classList.toggle('fl-nav-collapsed');
    });
    bar.querySelector('#dsFluentRefresh').addEventListener('click', () => {
      if (typeof render === 'function') render(true);
      if (typeof toast === 'function') toast(isZh() ? '已刷新当前视图' : '更新しました');
    });
  }

  function buildAtlassianShell() {
    if (!document.getElementById('dsAtlTop')) {
      const top = document.createElement('header');
      top.id = 'dsAtlTop';
      top.className = 'ds-atl-top';
      top.innerHTML = `
        <div class="ds-atl-l">
          <button class="ds-atl-menu" id="dsAtlMenuBtn" type="button" aria-label="Menu">${MENU_ICON}</button>
          <a class="ds-atl-brand" href="#home">
            <span class="ds-atl-mark"><img class="self-avatar" src="img/avatar.png" alt=""></span>
            <span class="ds-atl-btxt"><b>${esc(SITE.name || SITE.title || 'Live')}</b><small>${esc(SITE.domain || 'live')}</small></span>
          </a>
          <nav class="ds-atl-qnav" aria-label="Quick navigation">
            <a class="ds-atl-qlink" data-tab="home" href="#home"><span data-i18n="nav_home">${t('nav_home')}</span></a>
            <a class="ds-atl-qlink" data-tab="status" href="#status"><span data-i18n="nav_status">${t('nav_status')}</span></a>
            <a class="ds-atl-qlink" data-tab="stats" href="#stats"><span data-i18n="nav_stats">${t('nav_stats')}</span></a>
          </nav>
        </div>
        <div class="ds-atl-r">
          ${langBtnHtml('ds-atl-lang')}
          ${uiBtnHtml('ds-atl-ui')}
          <button class="ds-atl-ava" type="button" data-route="account" title="Account">
            <img class="self-avatar" src="img/avatar.png" alt="">
          </button>
        </div>`;
      document.body.insertBefore(top, document.body.firstChild);
      top.querySelector('#dsAtlMenuBtn').addEventListener('click', () => {
        document.documentElement.classList.toggle('atl-drawer-open');
      });
    }

    if (!document.getElementById('dsAtlBackdrop')) {
      const bd = document.createElement('div');
      bd.id = 'dsAtlBackdrop';
      bd.className = 'ds-atl-backdrop';
      bd.addEventListener('click', () => document.documentElement.classList.remove('atl-drawer-open'));
      document.body.appendChild(bd);
    }

    const sb = document.querySelector('.sidebar');
    if (sb && !sb.querySelector('.ds-atl-sec')) {
      const firstNav = sb.querySelector('.nav-item[data-tab="home"]');
      const sec1 = document.createElement('div');
      sec1.className = 'ds-atl-sec';
      sec1.dataset.atlSec = 'work';
      if (firstNav) sb.insertBefore(sec1, firstNav);

      const foot = sb.querySelector('.side-foot');
      const sec2 = document.createElement('div');
      sec2.className = 'ds-atl-sec';
      sec2.dataset.atlSec = 'ops';
      const statsLink = document.createElement('a');
      statsLink.className = 'nav-item ds-atl-extra';
      statsLink.dataset.tab = 'stats';
      statsLink.href = '#stats';
      statsLink.innerHTML = `<i class="ti ti-cpu nav-ti" aria-hidden="true"></i><span data-i18n="nav_stats">${t('nav_stats')}</span>`;
      const acctLink = document.createElement('a');
      acctLink.className = 'nav-item ds-atl-extra';
      acctLink.dataset.tab = 'account';
      acctLink.href = '#account';
      acctLink.innerHTML = `<i class="ti ti-user nav-ti" aria-hidden="true"></i><span data-i18n="nav_account">${t('nav_account')}</span>`;
      if (foot) {
        sb.insertBefore(sec2, foot);
        sb.insertBefore(statsLink, foot);
        sb.insertBefore(acctLink, foot);
      }
    }

    const topbar = document.querySelector('.topbar');
    if (topbar && !document.getElementById('dsAtlCrumb')) {
      const crumb = document.createElement('div');
      crumb.id = 'dsAtlCrumb';
      crumb.className = 'ds-atl-crumb';
      topbar.insertBefore(crumb, topbar.firstChild);
    }
  }

  function ensureCornerTriggers() {
    const sideTools = document.querySelector('.sidebar .side-tools');
    if (sideTools && !sideTools.querySelector('[data-ui-trigger]')) {
      sideTools.insertAdjacentHTML('beforeend', uiBtnHtml('side-ui-btn'));
    }
    const topbar = document.querySelector('.topbar');
    if (topbar && !topbar.querySelector('.top-ui-btn')) {
      const langTop = topbar.querySelector('.top-lang');
      const wrap = document.createElement('span');
      wrap.innerHTML = uiBtnHtml('top-ui-btn');
      const btn = wrap.firstElementChild;
      if (langTop && langTop.parentElement === topbar) topbar.insertBefore(btn, langTop);
      else topbar.appendChild(btn);
    }
  }

  function ensurePicker() {
    let pop = document.getElementById('hlUiPop');
    if (pop) return pop;
    pop = document.createElement('div');
    pop.id = 'hlUiPop';
    pop.className = 'hl-ui-pop';
    pop.setAttribute('role', 'menu');
    pop.hidden = true;
    document.body.appendChild(pop);
    pop.addEventListener('click', e => {
      const b = e.target.closest('button[data-pick-ui]');
      if (!b || !window.HL_UI) return;
      closePicker();
      window.HL_UI.setMode(b.dataset.pickUi);
    });
    return pop;
  }

  function renderPicker() {
    const pop = ensurePicker();
    if (!window.HL_UI) return;
    const zh = isZh();
    const cur = window.HL_UI.getMode();
    const mob = window.HL_UI.isMobile();
    const list = window.HL_UI.MODES.filter(m => !(mob && m.desktopOnly));
    pop.innerHTML = `
      <div class="hl-ui-pop-hd">${zh ? '界面规范' : 'UI スタイル'}</div>
      ${list.map(m => `
        <button class="hl-ui-opt${m.id === cur ? ' is-on' : ''}" type="button" role="menuitemradio" aria-checked="${m.id === cur}" data-pick-ui="${m.id}">
          <span class="hl-ui-opt-t"><b>${esc(zh ? m.zh : m.ja)}</b><small>${esc(zh ? m.descZh : m.descJa)}</small></span>
          <span class="hl-ui-chk" aria-hidden="true">${m.id === cur ? '✓' : ''}</span>
        </button>`).join('')}`;
  }

  function closePicker() {
    const pop = document.getElementById('hlUiPop');
    if (pop) pop.hidden = true;
    document.querySelectorAll('[data-ui-trigger]').forEach(b => b.setAttribute('aria-expanded', 'false'));
  }

  function togglePicker(anchor) {
    const pop = ensurePicker();
    const willOpen = pop.hidden || pop._anchor !== anchor;
    if (!willOpen) { closePicker(); return; }
    renderPicker();
    pop._anchor = anchor;
    pop.hidden = false;
    document.querySelectorAll('[data-ui-trigger]').forEach(b => b.setAttribute('aria-expanded', String(b === anchor)));

    const r = anchor.getBoundingClientRect();
    const pw = pop.offsetWidth || 228;
    const ph = pop.offsetHeight || 240;
    const vw = window.innerWidth;
    const vh = window.innerHeight;
    let left = r.right - pw;
    if (left < 10) left = Math.min(r.left, vw - pw - 10);
    left = Math.max(10, Math.min(left, vw - pw - 10));
    let top = r.bottom + 8;
    if (top + ph > vh - 12) top = Math.max(10, r.top - ph - 8);
    pop.style.left = Math.round(left) + 'px';
    pop.style.top = Math.round(top) + 'px';
  }

  function syncStatic() {
    const zh = isZh();
    document.querySelectorAll('.lang-toggle [data-lang]').forEach(el => {
      el.classList.toggle('on', el.dataset.lang === (zh ? 'zh' : 'ja'));
    });
    document.querySelectorAll('[data-i18n]').forEach(el => {
      el.textContent = t(el.dataset.i18n);
    });
    const flRef = document.querySelector('[data-fl-txt="refresh"]');
    if (flRef) flRef.textContent = zh ? '刷新' : '更新';
    document.querySelectorAll('[data-atl-sec="work"]').forEach(el => {
      el.textContent = zh ? '工作区' : 'ワークスペース';
    });
    document.querySelectorAll('[data-atl-sec="ops"]').forEach(el => {
      el.textContent = zh ? '运维与账户' : 'システム・アカウント';
    });
    const tip = zh ? '切换界面规范' : 'UI スタイル切替';
    document.querySelectorAll('[data-ui-trigger]').forEach(b => {
      b.title = tip;
      b.setAttribute('aria-label', tip);
    });
    const setAria = (sel, zhTxt, jaTxt) => {
      const el = document.querySelector(sel);
      if (el) el.setAttribute('aria-label', zh ? zhTxt : jaTxt);
    };
    setAria('.sidebar', '主导航', 'メインナビゲーション');
    setAria('.bottom-nav', '底部导航', 'ボトムナビゲーション');
    setAria('.ds-apple-seg', '主导航', 'メインナビゲーション');
    setAria('#dsAppleNav [data-theme-toggle]', '切换深浅色', 'テーマを切り替え');
    setAria('#dsAtlTop .ds-atl-ava', '账户', 'アカウント');
    setAria('#dsAtlMenuBtn', '导航菜单', 'メニュー');
    setAria('#dsFluentNavBtn', '折叠导航栏', 'ナビゲーションを切替');
    sync(lastRoute);
  }

  function sync(route) {
    lastRoute = route || lastRoute || 'home';
    document.documentElement.classList.remove('atl-drawer-open');
    document.querySelectorAll('.ds-apple-tab, .ds-atl-qlink').forEach(a => {
      a.classList.toggle('active', a.dataset.tab === lastRoute);
    });
    const panel = (typeof PANELS !== 'undefined' && PANELS[lastRoute]) ? PANELS[lastRoute] : null;
    const label = panel ? t(panel.key) : '';
    const flTitle = document.getElementById('dsFluentTitle');
    if (flTitle) flTitle.textContent = label;
    const crumb = document.getElementById('dsAtlCrumb');
    if (crumb) {
      const siteName = esc(SITE.name || SITE.title || 'Live');
      const dom = esc(SITE.domain || 'workspace');
      crumb.innerHTML = `<a href="#home">${siteName}</a><span>/</span><a href="#home">${dom}</a><span>/</span><b>${esc(label)}</b>`;
    }
    syncM3HomePanes();
  }

  /* Material 3 Canonical Supporting Pane（首页左主栏 + 右 360px 辅助栏，零破坏 ID 轮询） */
  function syncM3HomePanes() {
    if (!window.HL_UI || window.HL_UI.getMode() !== 'm3' || lastRoute !== 'home') return;
    const v = document.getElementById('view');
    if (!v || v.querySelector('.m3-panes')) return;
    const prof = v.querySelector('.profile-card');
    const health = v.querySelector('#hmHealthBox');
    const nowBox = v.querySelector('#hmNowBox');
    const musicBox = v.querySelector('#hmMusicBox');
    const sysBox = v.querySelector('#hmSysBox');
    const upBox = v.querySelector('#hmUptimeBox');
    const animePair = v.querySelector('.hm-anime-pair');
    if (!health || !nowBox) return;

    const wrap = document.createElement('div');
    wrap.className = 'm3-panes';
    const focus = document.createElement('div');
    focus.className = 'm3-focus';
    const support = document.createElement('aside');
    support.className = 'm3-support';

    [nowBox, health, musicBox, animePair].forEach(el => { if (el) focus.appendChild(el); });
    [prof, sysBox, upBox].forEach(el => { if (el) support.appendChild(el); });
    wrap.appendChild(focus);
    wrap.appendChild(support);
    v.innerHTML = '';
    v.appendChild(wrap);
  }

  function init() {
    if (inited) return;
    inited = true;
    buildAppleNav();
    buildFluentCmd();
    buildAtlassianShell();
    ensureCornerTriggers();
    ensurePicker();

    document.addEventListener('click', e => {
      const trig = e.target.closest('[data-ui-trigger]');
      if (trig) {
        e.stopPropagation();
        togglePicker(trig);
        return;
      }
      if (!e.target.closest('#hlUiPop')) closePicker();
    });
    document.addEventListener('keydown', e => {
      if (e.key === 'Escape') {
        closePicker();
        document.documentElement.classList.remove('atl-drawer-open');
      }
    });
    window.addEventListener('resize', closePicker);
    syncStatic();
  }

  window.HL_SHELLS = {
    init,
    sync,
    syncStatic,
    onModeChange: () => {
      init();
      closePicker();
      if (window.__hlBootReady && typeof render === 'function' && window.HL_UI && window.HL_UI.getMode() !== 'x2') {
        const v = document.getElementById('view');
        const hasM3 = !!(v && v.querySelector('.m3-panes'));
        if ((window.HL_UI.getMode() === 'm3' && lastRoute === 'home' && !hasM3) || (window.HL_UI.getMode() !== 'm3' && hasM3)) {
          render(true);
          return true;
        }
      }
      syncStatic();
      return false;
    },
  };

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
  else init();
})();
