'use strict';
/* 日报与定时任务、此刻与隐私规则、健康同步（纳入主表单统一保存） */
const lines = a => (a || []).join('\n');
const unlines = s => String(s || '').split('\n').map(x => x.trim()).filter(Boolean);

function buildActivitySections(cfg, st, v, f, chk) {
  const set = cfg.secrets_set || {};
  const rp = st.report || {};
  const g = (o, ...k) => k.reduce((x, y) => (x && x[y] != null ? x[y] : undefined), o);

  /* 日报与定时任务 */
  const logBox = h('textarea', { readonly: true, spellcheck: 'false', style: 'min-height:180px' });
  const loadLog = async () => {
    try { const r = await api('report/log'); logBox.value = r.log || '（还没有日志）'; logBox.scrollTop = logBox.scrollHeight; }
    catch (e) { logBox.value = e.message; }
  };
  const run = (what, label) => h('button', { class: 'small', text: label, onclick: async () => {
    try { await api('report/run', { what }); toast('已在后台开始，日志里看进度'); setTimeout(loadLog, 1500); setTimeout(loadLog, 8000); }
    catch (e) { toast(e.message, true); }
  } });
  const report = h('section', { class: 'win' },
    h('h2', { text: '日报与定时任务' }),
    h('p', { class: 'hint', text: '每天定时把前一天的 ActivityWatch 数据交给 DeepSeek 写日报，再推到 Telegram。' }),
    h('div', { class: 'status' },
      '数据库：', st.db_ready ? h('span', { class: 'ok', text: '已连接' }) : h('span', { class: 'bad', text: '打不开' }),
      ` · inbox 待处理 ${rp.inbox || 0} 天`, rp.failed ? h('span', { class: 'bad', text: ` · 处理失败 ${rp.failed} 个（.json.failed）` }) : null,
      ` · 最新日报 ${rp.last_report || '—'}`, rp.busy ? h('span', { class: 'gold', text: ' · 有任务正在跑' }) : null,
      rp.status_texts_error ? [h('br'), h('span', { class: 'bad', text: 'status-texts.json 解析失败：' + rp.status_texts_error })] : null),
    h('div', { class: 'row', style: 'margin-bottom:10px' },
      run('pending', '处理 inbox'), run('weekly', '生成周报'), run('icu', '同步 Intervals.icu'),
      run('test_tg', '发一条测试消息'), h('button', { class: 'small', text: '刷新日志', onclick: loadLog })),
    h('div', { class: 'grid' },
      h('div', { class: 'full' }, chk('生成 AI 分析', 'an_on', g(cfg, 'analysis', 'enabled'))),
      f('API 地址', 'an_base', g(cfg, 'analysis', 'api_base'), { placeholder: 'https://api.deepseek.com' }),
      f('模型', 'an_model', g(cfg, 'analysis', 'model'), { placeholder: 'deepseek-chat' }),
      secretField('DeepSeek API Key', 'analysis.api_key', set['analysis.api_key'], '服务器环境变量 DEEPSEEK_API_KEY 有值时优先用环境变量'),
      f('最大输出 token', 'an_tok', g(cfg, 'analysis', 'max_output_tokens'), { type: 'number', min: 500, max: 16000, step: 500 }),
      f('日报时间（每天）', 'an_daily', g(cfg, 'analysis', 'daily_time'), { placeholder: '00:10' }),
      f('周报时间', 'an_weekly', g(cfg, 'analysis', 'weekly_time'), { placeholder: 'Mon 00:40', hint: '星期用英文缩写：Mon Tue Wed Thu Fri Sat Sun' }),
      f('temperature', 'an_temp', g(cfg, 'analysis', 'temperature'), { type: 'number', min: 0, max: 2, step: 0.05 }),
      h('div', { class: 'full' }, chk('推送到 Telegram', 'tg_on', g(cfg, 'telegram', 'enabled')), ' ',
        chk('日报', 'tg_daily', g(cfg, 'telegram', 'send_daily')), ' ', chk('周报', 'tg_weekly', g(cfg, 'telegram', 'send_weekly'))),
      secretField('Telegram Bot Token', 'telegram.bot_token', set['telegram.bot_token']),
      f('Telegram chat id', 'tg_chat', g(cfg, 'telegram', 'chat_id'), { placeholder: '123456789 或 @频道名' })),
    h('div', { style: 'margin-top:12px' }, h('label', { text: '日志（data/logs/app.log 最后一段）' }), logBox));
  loadLog();

  /* 此刻与隐私规则 */
  const names = Object.entries(cfg.app_names || {}).map(([k, x]) => `${k} = ${x}`).join('\n');
  const privacy = h('section', { class: 'win' },
    h('h2', { text: '此刻与隐私规则' }),
    h('p', { class: 'hint', text: '「此刻」页和日报里怎么称呼你在用的东西。命中规则的窗口不会把标题写进库里。' }),
    h('div', { class: 'grid' },
      h('div', { class: 'full' }, chk('公开页显示窗口标题（默认只显示应用名 / 网站域名）', 'show_title', g(cfg, 'live', 'public_show_title')), ' ',
        chk('公开页显示健康卡片', 'health_pub', g(cfg, 'health', 'public'))),
      f('多久没上报算「不在电脑前」（秒）', 'stale', g(cfg, 'live', 'stale_sec'), { type: 'number', min: 30, max: 3600 }),
      f('「此刻」页刷新间隔（秒）', 'poll', g(cfg, 'live', 'poll_sec'), { type: 'number', min: 5, max: 120 }),
      f('同一应用间隔多久内算同一段（秒）', 'gap', g(cfg, 'live', 'segment_gap_sec'), { type: 'number', min: 30, max: 900 }),
      h('div'),
      f('私密应用（一行一个：只记时长，名字显示为「私密应用」）', 'p_secret', lines(g(cfg, 'privacy', 'secret_apps')), { textarea: true }),
      f('隐藏标题的应用（一行一个：只显示应用名）', 'p_hide', lines(g(cfg, 'privacy', 'hide_title_apps')), { textarea: true }),
      f('浏览器（一行一个：只显示域名）', 'p_browser', lines(g(cfg, 'privacy', 'browser_apps')), { textarea: true }),
      f('应用改名（一行一个：进程名 = 显示名）', 'p_names', names, { textarea: true }),
      f('分类规则（JSON）', 'p_cats', JSON.stringify(cfg.categories || [], null, 1), { textarea: true, full: true,
        hint: '[{"name": "写代码", "patterns": ["(?i)vscode|cursor"]}]，按顺序匹配，第一个命中的算数；规则是正则（Python 写法）' })));

  /* 健康同步 */
  const health = h('section', { class: 'win' },
    h('h2', { text: '健康同步（Intervals.icu）' }),
    h('div', { class: 'grid' },
      h('div', { class: 'full' }, chk('从 Intervals.icu 拉睡眠 / 静息心率 / HRV', 'icu_on', g(cfg, 'health', 'icu', 'enabled'))),
      f('Intervals.icu athlete id', 'icu_id', g(cfg, 'health', 'icu', 'athlete_id'), { placeholder: 'i123456' }),
      secretField('Intervals.icu API Key', 'health.icu.api_key', set['health.icu.api_key']),
      f('拉取间隔（分钟）', 'icu_poll', g(cfg, 'health', 'icu', 'poll_min'), { type: 'number', min: 5, max: 1440 }),
      f('每次拉最近几天', 'icu_days', g(cfg, 'health', 'icu', 'days'), { type: 'number', min: 1, max: 90 })));

  const collect = () => {
    let cats;
    try { cats = JSON.parse(v.p_cats.value || '[]'); if (!Array.isArray(cats)) throw new Error('要是一个列表'); }
    catch (e) { toast('分类规则不是有效的 JSON：' + e.message, true); return null; }
    const appNames = {};
    for (const ln of unlines(v.p_names.value)) {
      const i = ln.indexOf('=');
      if (i <= 0) { toast('应用改名这一行没有「=」：' + ln, true); return null; }
      appNames[ln.slice(0, i).trim()] = ln.slice(i + 1).trim();
    }
    const num = id => Number(v[id].value) || 0;
    return {
      analysis: { enabled: v.an_on.checked, api_base: v.an_base.value, model: v.an_model.value, max_output_tokens: num('an_tok'),
        temperature: Number(v.an_temp.value), daily_time: v.an_daily.value.trim(), weekly_time: v.an_weekly.value.trim() },
      telegram: { enabled: v.tg_on.checked, chat_id: v.tg_chat.value, send_daily: v.tg_daily.checked, send_weekly: v.tg_weekly.checked },
      live: { public_show_title: v.show_title.checked, stale_sec: num('stale'), poll_sec: num('poll'), segment_gap_sec: num('gap') },
      privacy: { secret_apps: unlines(v.p_secret.value), hide_title_apps: unlines(v.p_hide.value), browser_apps: unlines(v.p_browser.value) },
      health: { public: v.health_pub.checked, icu: { enabled: v.icu_on.checked, athlete_id: v.icu_id.value, poll_min: num('icu_poll'), days: num('icu_days') } },
      app_names: appNames, categories: cats, has_categories: true,
    };
  };

  return { sections: [report, privacy, health], collect };
}
