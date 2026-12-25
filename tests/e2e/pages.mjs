// 浏览器冒烟测试：在真 Chromium 里把多 UI 模式与所有路由点一遍，JS 一报错就算失败，每一步截一张图。
// 用法：tests/e2e/run.sh [网址] [截图目录]，默认测 8091 测试实例（./run-test.sh 起的）。
//
// 算失败：pageerror（未捕获异常）、console.error（网络加载失败除外）、本站 .js / .css / 字体没加载到、
//         页面主体 #view（或 X2 的 #x2Root）是空的、切换语言后 <html lang> 没变、图标字体没加载成功、
//         任一 UI 出现横向滚动溢出、手机宽度下底部导航不可见；设了 EXPECT_RULES 时样式规则总数不符也算失败。
import { chromium } from 'playwright-core';
import fs from 'node:fs';
import path from 'node:path';

const BASE = (process.argv[2] || 'http://127.0.0.1:8091').replace(/\/$/, '');
const OUT = process.argv[3] || path.join(path.dirname(new URL(import.meta.url).pathname), 'screenshots');
const ROUTES = ['home', 'now', 'music', 'videos', 'status', 'account', 'stats'];
const DESKTOP_UIS = ['apple', 'm3', 'fluent', 'atlassian', 'x2'];
const MOBILE_UIS = ['apple', 'm3', 'fluent', 'atlassian'];
const SETTLE_MS = 2200;

fs.mkdirSync(OUT, { recursive: true });
const origin = new URL(BASE).origin;
const fails = [];
const network = [];
let step = '启动';
const isOwnJS = u => u.startsWith(origin) && /\.(js|css|woff2?)(\?|$)/.test(u);
const isOwnAPI = u => u.startsWith(origin + '/api/');

const browser = await chromium.launch({ args: ['--disable-dev-shm-usage', '--no-sandbox'] });
let page = await browser.newPage({ viewport: { width: 1280, height: 860 }, locale: 'ja-JP' });

function watch(p) {
  p.on('pageerror', e => fails.push(`[${step}] 未捕获异常：${e.name}: ${e.message}`));
  p.on('console', m => {
    if (m.type() !== 'error') return;
    const text = m.text();
    if (/^Failed to load resource/.test(text)) network.push(`[${step}] ${text} ${m.location().url || ''}`);
    else fails.push(`[${step}] console.error：${text}`);
  });
  p.on('requestfailed', r => {
    const msg = `[${step}] 请求失败 ${r.url()} ${r.failure()?.errorText || ''}`;
    (isOwnJS(r.url()) ? fails : network).push(msg);
  });
  p.on('response', r => {
    if (r.status() < 400) return;
    const msg = `[${step}] HTTP ${r.status()} ${r.url()}`;
    if (isOwnJS(r.url()) || (isOwnAPI(r.url()) && r.status() >= 500)) fails.push(msg);
    else network.push(msg);
  });
}
watch(page);

let n = 0;
const shot = async s => page.screenshot({ path: path.join(OUT, `${String(++n).padStart(2, '0')}-${s}.png`) });
async function viewNotEmpty(name) {
  const len = await page.evaluate(() => (document.getElementById('view')?.innerText || '').trim().length);
  if (len === 0) fails.push(`[${name}] 页面主体 #view 是空的`);
  return len;
}
async function checkNoOverflow(name) {
  const ov = await page.evaluate(() => ({
    sw: document.documentElement.scrollWidth,
    cw: document.documentElement.clientWidth,
  }));
  if (ov.sw > ov.cw + 2) fails.push(`[${name}] 横向溢出 scrollWidth=${ov.sw} > clientWidth=${ov.cw}`);
}

step = '打开首页（桌面默认 Apple HIG）';
await page.goto(`${BASE}/?lang=ja#home`, { waitUntil: 'load', timeout: 30000 });
await page.waitForTimeout(SETTLE_MS);

const needsSetup = await page.evaluate(() => Boolean(window.HL_SITE && window.HL_SITE.needs_setup));
if (needsSetup) {
  step = '首次部署新手引导弹窗（桌面 Apple HIG）';
  const obVisible = await page.locator('#hlGuideModal').isVisible().catch(() => false);
  if (!obVisible) fails.push('[onboarding] 未初始化站点打开首页时未自动弹出 #hlGuideModal');
  else {
    await shot('apple-onboarding');
    await page.locator('#hlGuideModal .hl-ob-tab').nth(1).click();
    await page.waitForTimeout(200);
    await page.locator('#hlGuideModal [data-ob-later="1"]').click();
    await page.waitForTimeout(250);
    if (await page.locator('#hlGuideModal').isVisible().catch(() => false))
      fails.push('[onboarding] 点击稍后配置后 #hlGuideModal 未关闭');
    if (!(await page.locator('#hlGuideFab').isVisible().catch(() => false)))
      fails.push('[onboarding] 关闭引导后未显示右下角 #hlGuideFab 重开入口');
  }
}

const defUi = await page.evaluate(() => document.documentElement.dataset.ui);
if (defUi !== 'apple') fails.push(`[默认UI] 期望 apple，实际 ${defUi}`);
if (!(await page.locator('#dsAppleNav').isVisible().catch(() => false)))
  fails.push('[apple] 顶部毛玻璃导航 #dsAppleNav 不可见');
await viewNotEmpty('apple-home');
await checkNoOverflow('desktop-apple');
await shot('desktop-apple');

const scripts = await page.evaluate(() => [...document.scripts].map(s => s.getAttribute('src')).filter(Boolean));
console.log('页面加载的脚本：', scripts.join(' '));
const sheets = await page.evaluate(() => [...document.querySelectorAll('link[rel=stylesheet]')].map(l => l.getAttribute('href')));
console.log('页面加载的样式：', sheets.join(' '));
const rules = await page.evaluate(() => {
  const count = list => [...list].reduce((s, r) => s + 1 + (r.cssRules ? count(r.cssRules) : 0), 0);
  let total = 0;
  for (const sh of document.styleSheets) {
    if (!sh.href || new URL(sh.href).origin !== location.origin) continue;
    try { total += count(sh.cssRules); } catch { /* 跨域表读不到 */ }
  }
  return total;
});
console.log(`STYLE_RULES: ${rules}`);
if (process.env.EXPECT_RULES && Number(process.env.EXPECT_RULES) !== rules)
  fails.push(`[样式] 规则总数 ${rules}，应该是 ${process.env.EXPECT_RULES}`);

// 校验桌面 5 套 UI 切换与各自关键骨架
for (const ui of DESKTOP_UIS) {
  if (ui === 'apple') continue;
  step = `桌面切换 UI：${ui}`;
  await page.evaluate(m => { if (window.HL_UI) window.HL_UI.setMode(m); }, ui);
  await page.waitForTimeout(500);
  const actual = await page.evaluate(() => document.documentElement.dataset.ui);
  if (actual !== ui) fails.push(`[desktop-${ui}] 切换后 data-ui=${actual}`);
  if (ui === 'x2') {
    const x2Len = await page.evaluate(() => (document.getElementById('x2Root')?.innerText || '').trim().length);
    if (x2Len === 0) fails.push('[x2] 桌面 X2 视图 #x2Root 是空的');
    await shot('desktop-x2');
    console.log(`桌面 X2：正文 ${x2Len} 字`);
  } else {
    await viewNotEmpty(`desktop-${ui}`);
    await checkNoOverflow(`desktop-${ui}`);
    if (ui === 'm3' && !(await page.locator('.m3-panes').isVisible().catch(() => false)))
      fails.push('[m3] 桌面首页未渲染 .m3-panes 辅助双栏');
    if (ui === 'fluent') {
      if (!(await page.locator('#dsFluentCmd').isVisible().catch(() => false)))
        fails.push('[fluent] 顶部命令栏 #dsFluentCmd 不可见');
      const flTrigCnt = await page.locator('[data-ui-trigger]:visible').count();
      if (flTrigCnt !== 1) fails.push(`[fluent] 桌面应只有 1 个可见切换按钮，实际 ${flTrigCnt} 个`);
      const navBtn = page.locator('#dsFluentNavBtn');
      if (await navBtn.isVisible().catch(() => false)) {
        await navBtn.click();
        await page.waitForTimeout(120);
        await navBtn.click();
        await page.waitForTimeout(120);
      }
    }
    if (ui === 'atlassian' && !(await page.locator('#dsAtlTop').isVisible().catch(() => false)))
      fails.push('[atlassian] 顶部 56px 导航栏 #dsAtlTop 不可见');
    if ((await page.locator('.lang-toggle:visible').count()) === 0)
      fails.push(`[desktop-${ui}] 缺少可见的语言切换按钮 .lang-toggle`);
    await page.locator('[data-ui-trigger]:visible').first().click({ timeout: 3000 });
    await page.waitForTimeout(120);
    if (!(await page.locator('#hlUiPop').isVisible().catch(() => false)))
      fails.push(`[desktop-${ui}] 点击 [data-ui-trigger] 后 #hlUiPop 未弹出`);
    await page.keyboard.press('Escape');
    await page.waitForTimeout(100);
    await shot(`desktop-${ui}`);
    // 抽测非首页子路由在各套 UI 下均可正常渲染且无横向溢出
    for (const sub of ['now', 'music']) {
      await page.evaluate(id => { location.hash = id; }, sub);
      await page.waitForTimeout(500);
      await viewNotEmpty(`desktop-${ui}-${sub}`);
      await checkNoOverflow(`desktop-${ui}-${sub}`);
      if (sub === 'music') {
        const badTile = await page.evaluate(() => {
          const el = document.querySelector('.mx-tile.blue');
          if (!el) return '';
          const cs = getComputedStyle(el);
          return (cs.color === cs.backgroundColor) ? `${cs.color} on ${cs.backgroundColor}` : '';
        });
        if (badTile) fails.push(`[desktop-${ui}-music] .mx-tile.blue 前景与背景同色不可读：${badTile}`);
      }
    }
    await page.evaluate(() => { location.hash = 'home'; });
    await page.waitForTimeout(300);
  }
}

// X2 追番窗口缩放与 Dock 切换回归测试
step = 'X2 追番窗口缩放回归';
await page.evaluate(() => {
  if (typeof viState !== 'undefined') {
    window.__e2eOrigVi = viState.data;
    viState.data = {
      ok: true, updated: 'e2e-test',
      stats: { watching: 12, watched: 0, total: 12 },
      sources: {},
      items: Array.from({ length: 12 }, (_, i) => ({
        title: `测试番剧 ${i + 1}`, status: 'watching', epWatched: 3, epTotal: 12, score: 8.2, rate: 8, sources: ['bgm'],
      })),
    };
    if (window.HL_X2) window.HL_X2.paint();
  }
});
await page.locator('#x2w-anime .x2-l-g').click();
await page.waitForTimeout(500);
await page.locator('#x2w-anime .x2-l-g').click();
await page.waitForTimeout(550);
const shrinkCheck = await page.evaluate(() => {
  const w = document.getElementById('x2w-anime');
  const cards = [...document.querySelectorAll('#x2b-anime .x2-vi')];
  const tops = cards.map(c => Math.round(c.getBoundingClientRect().top));
  const widths = cards.map(c => Math.round(c.getBoundingClientRect().width));
  return {
    isMax: w ? w.classList.contains('is-max') : true,
    hasDetail: !!document.querySelector('#x2b-anime .x2-detail'),
    count: cards.length,
    rows: new Set(tops).size,
    maxW: widths.length ? Math.max(...widths) : 0,
  };
});
console.log('X2 追番缩小检查：', JSON.stringify(shrinkCheck));
if (shrinkCheck.isMax || shrinkCheck.hasDetail) fails.push(`[x2-anime] 缩小后未恢复总结视图：${JSON.stringify(shrinkCheck)}`);
if (shrinkCheck.count < 2 || shrinkCheck.rows !== 1) fails.push(`[x2-anime] 缩小后应保持单行展示：${JSON.stringify(shrinkCheck)}`);
if (shrinkCheck.maxW > 220) fails.push(`[x2-anime] 缩小后卡片过宽（变成大卡片）：${JSON.stringify(shrinkCheck)}`);

await page.locator('#x2w-anime .x2-l-g').click();
await page.waitForTimeout(500);
await page.locator('#x2Dock .x2-ditem[data-id="now"]').click();
await page.waitForTimeout(500);
await page.locator('#x2w-now .x2-l-g').click();
await page.waitForTimeout(550);
const dockSwitchHasDetail = await page.evaluate(() => !!document.querySelector('#x2b-anime .x2-detail'));
if (dockSwitchHasDetail) fails.push('[x2-anime] 全屏切 Dock 后追番小窗残留全屏详情 .x2-detail');
await page.evaluate(() => {
  if (typeof viState !== 'undefined' && '__e2eOrigVi' in window) {
    viState.data = window.__e2eOrigVi;
    delete window.__e2eOrigVi;
  }
});

// 切回默认 Apple HIG 遍历全量 7 路由
await page.evaluate(() => { if (window.HL_UI) window.HL_UI.setMode('apple'); });
await page.waitForTimeout(400);

for (const r of ROUTES) {
  step = `路由 #${r}`;
  await page.evaluate(id => { location.hash = id; }, r);
  await page.waitForTimeout(SETTLE_MS);
  const len = await viewNotEmpty(r);
  if (r === 'videos') {
    const txt = await page.evaluate(() => (document.getElementById('view')?.innerText || '').trim());
    if (txt === 'HTTP 200') fails.push('[videos] 未配置数据源时空态误显示了 HTTP 200');
  }
  await checkNoOverflow(`route-${r}`);
  await shot(r);
  console.log(`路由 #${r}：正文 ${len} 字`);
}

step = 'Apple 暗色切换';
await page.evaluate(() => { location.hash = 'home'; });
await page.waitForTimeout(300);
const themeBefore = await page.evaluate(() => document.documentElement.dataset.theme);
const thBtn = page.locator('[data-theme-toggle]:visible').first();
if (await thBtn.count()) {
  await thBtn.click();
  await page.waitForTimeout(200);
  const themeAfter = await page.evaluate(() => document.documentElement.dataset.theme);
  if (themeAfter === themeBefore) fails.push(`[apple] 切换暗色后 data-theme 未变化：${themeBefore}`);
  await thBtn.click();
  await page.waitForTimeout(150);
}

step = '图标字体';
const fonts = await page.evaluate(async () => {
  await document.fonts.ready;
  return [...document.fonts].filter(f => /tabler/i.test(f.family)).map(f => f.status);
});
console.log(`图标字体 tabler-icons：${fonts.join(',') || '没有声明'}`);
if (!fonts.includes('loaded')) fails.push(`[图标字体] tabler-icons 没加载成功：${fonts.join(',') || '没有声明'}`);

step = '切换语言';
await page.evaluate(() => { location.hash = 'home'; });
await page.waitForTimeout(800);
const before = await page.evaluate(() => document.documentElement.lang);
await page.locator('.lang-toggle:visible').first().click();
await page.waitForTimeout(SETTLE_MS);
const after = await page.evaluate(() => document.documentElement.lang);
if (before === after) fails.push(`[切换语言] <html lang> 没变：${before}`);
await viewNotEmpty(step);
await shot(`lang-${after}`);
console.log(`切换语言：${before} → ${after}`);

step = '切换语言后的音乐页';
await page.evaluate(() => { location.hash = 'music'; });
await page.waitForTimeout(SETTLE_MS);
await viewNotEmpty(step);
await shot(`music-${after}`);

// 手机宽度：验证 4 套移动端 UI 切换、底栏可见、零横向溢出
await page.close();
page = await browser.newPage({ viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true, locale: 'ja-JP' });
watch(page);
step = '手机：打开首页（默认 Apple HIG）';
await page.goto(`${BASE}/?lang=ja#home`, { waitUntil: 'load', timeout: 30000 });
await page.waitForTimeout(SETTLE_MS);
if (await page.locator('#hlGuideModal').isVisible().catch(() => false)) {
  step = '手机：首次部署新手引导弹窗';
  await shot('m-onboarding');
  await page.locator('#hlGuideModal [data-ob-later="1"]').click();
  await page.waitForTimeout(250);
}
for (const ui of MOBILE_UIS) {
  step = `手机 UI：${ui}`;
  await page.evaluate(m => { if (window.HL_UI) window.HL_UI.setMode(m); }, ui);
  await page.waitForTimeout(450);
  const actual = await page.evaluate(() => document.documentElement.dataset.ui);
  if (actual !== ui) fails.push(`[mobile-${ui}] 切换后 data-ui=${actual}`);
  await viewNotEmpty(`mobile-${ui}`);
  await checkNoOverflow(`mobile-${ui}`);
  const navOK = await page.locator('.bottom-nav').first().isVisible().catch(() => false);
  if (!navOK) fails.push(`[mobile-${ui}] 底部导航 .bottom-nav 不可见`);
  // 回归防线：移动端角落 UI 切换按钮必须可正常点击弹出 #hlUiPop（不被 .top-lang 遮挡）
  const trig = page.locator('[data-ui-trigger]:visible').first();
  await trig.click({ timeout: 3000 });
  await page.waitForTimeout(150);
  const popOK = await page.locator('#hlUiPop').isVisible().catch(() => false);
  if (!popOK) fails.push(`[mobile-${ui}] 点击 [data-ui-trigger] 后 #hlUiPop 未弹出（可能被遮挡）`);
  await page.keyboard.press('Escape');
  await page.waitForTimeout(100);
  await shot(`m-ui-${ui}`);
  console.log(`手机 ${ui}：底栏=${navOK} 切换器=${popOK}`);
}
for (const r of ['home', 'music', 'now', 'stats', 'account']) {
  step = `手机 ${r}`;
  await page.evaluate(id => { location.hash = id; }, r);
  await page.waitForTimeout(SETTLE_MS);
  const len = await viewNotEmpty(`m-${r}`);
  await checkNoOverflow(`m-${r}`);
  await shot(`m-${r}`);
  console.log(`手机 #${r}：正文 ${len} 字`);
}

await browser.close();

console.log(`\n截图：${OUT}（${n} 张）`);
const net = [...new Set(network)];
console.log(`\n网络问题（只列出，不算失败）：${net.length} 条`);
for (const x of net.slice(0, 40)) console.log('  ' + x);
console.log(`\nJS 报错（算失败）：${fails.length} 条`);
for (const x of fails) console.log('  ✗ ' + x);
console.log(fails.length ? '\nRESULT: FAIL' : '\nRESULT: PASS');
process.exit(fails.length ? 1 : 0);
