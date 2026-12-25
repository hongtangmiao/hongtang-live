'use strict';
// 多 UI 模式切换器：默认 Apple HIG，支持 Apple / Material 3 / Fluent×像素 / Atlassian / X2 桌面 OS
(function () {
  const K_UI = 'hl-ui-mode';
  const K_X2 = 'hl-x2-tone';
  const r = document.documentElement;
  const isMobile = () => window.innerWidth <= 860;

  const MODES = [
    { id: 'apple',     zh: 'Apple HIG',     ja: 'Apple HIG',      descZh: '毛玻璃顶栏 · 大留白 Bento', descJa: 'ガラスバー · Bento' },
    { id: 'm3',        zh: 'Material 3',    ja: 'Material 3',     descZh: '色调层级 · 辅助双栏',       descJa: 'トーナル · 補助ペイン' },
    { id: 'fluent',    zh: 'Fluent × 像素', ja: 'Fluent × ピクセル', descZh: '4px 网格 · 夜蓝像素风',     descJa: '4px グリッド · ピクセル' },
    { id: 'atlassian', zh: 'Atlassian',     ja: 'Atlassian',      descZh: '56px 顶栏 · 目录树与徽章',   descJa: 'ワークスペース · バッジ' },
    { id: 'x2',        zh: 'X2 桌面 OS',    ja: 'X2 デスクトップ',  descZh: '多窗口工作台与 Dock',       descJa: 'マルチウィンドウ', desktopOnly: true },
  ];
  const VALID = new Set(MODES.map(m => m.id));

  function normalize(raw) {
    if (raw === 'classic') return 'fluent';
    return VALID.has(raw) ? raw : null;
  }

  const params = new URLSearchParams(location.search);
  let prefUi = normalize(params.get('ui')) || normalize(store.get(K_UI)) || 'apple';
  let x2Tone = store.get(K_X2) || 'dark';
  let activeUi = (isMobile() && prefUi === 'x2') ? 'apple' : prefUi;

  function setMode(nextRaw) {
    const next = normalize(nextRaw);
    if (!next) return;
    if (isMobile() && next === 'x2') return;
    const prev = activeUi;
    if (prev === 'x2' && next !== 'x2' && window.HL_X2) window.HL_X2.exitFullscreen();
    prefUi = next;
    store.set(K_UI, prefUi);
    const curParams = new URLSearchParams(location.search);
    if (curParams.has('ui')) {
      curParams.set('ui', prefUi);
      try { history.replaceState(null, '', '?' + curParams + location.hash); } catch (e) {}
    }
    applyUi(prev);
  }

  function setX2Tone(tone) {
    x2Tone = tone === 'light' ? 'light' : 'dark';
    store.set(K_X2, x2Tone);
    applyUi(activeUi);
  }

  function toggleX2Tone() {
    setX2Tone(x2Tone === 'light' ? 'dark' : 'light');
  }

  /* 保留隐藏彩蛋：PC 端 Fluent×像素模式下双击颜文字可切入 X2 桌面 OS */
  document.addEventListener('dblclick', e => {
    if (activeUi !== 'fluent' || isMobile()) return;
    if (e.target.closest('.dl-face, .nw-face')) setMode('x2');
  });

  function syncThemeForUi(ui) {
    if (ui === 'm3' || ui === 'atlassian') {
      r.dataset.theme = 'light';
    } else if (ui === 'fluent') {
      r.dataset.theme = 'dark';
    } else if (ui === 'apple') {
      const qt = new URLSearchParams(location.search).get('theme');
      const saved = (qt === 'dark' || qt === 'light') ? qt : (store.get('amk-theme') || 'light');
      r.dataset.theme = saved;
    }
  }

  function applyUi(prevOverride) {
    const prev = prevOverride || activeUi;
    const next = (isMobile() && prefUi === 'x2') ? 'apple' : prefUi;
    if (prev === 'x2' && next !== 'x2' && window.HL_X2) window.HL_X2.exitFullscreen();
    activeUi = next;
    r.dataset.ui = activeUi;
    r.dataset.x2Tone = x2Tone;
    syncThemeForUi(activeUi);
    r.classList.remove('atl-drawer-open');
    const rendered = window.HL_SHELLS ? window.HL_SHELLS.onModeChange(activeUi) : false;
    if (activeUi === 'x2' && window.HL_X2) {
      if (typeof loadHome === 'function') loadHome();
      window.HL_X2.paint();
    } else if (prev === 'x2' && !rendered && typeof render === 'function') {
      render(true);
    }
  }

  window.HL_UI = {
    MODES,
    isMobile,
    getMode: () => activeUi,
    getPrefMode: () => prefUi,
    setMode,
    getX2Tone: () => x2Tone,
    setX2Tone,
    toggleX2Tone,
    applyUi,
  };

  if (typeof window.paintHomeCards === 'function') {
    const origPaint = window.paintHomeCards;
    window.paintHomeCards = function () {
      const res = origPaint.apply(this, arguments);
      if (activeUi === 'x2' && window.HL_X2) window.HL_X2.paint();
      return res;
    };
  }

  window.addEventListener('resize', () => {
    const next = (isMobile() && prefUi === 'x2') ? 'apple' : prefUi;
    if (next !== activeUi) applyUi(activeUi);
    else if (activeUi === 'x2' && window.HL_X2) window.HL_X2.onResize();
  });

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', () => applyUi(activeUi));
  else applyUi(activeUi);
})();
