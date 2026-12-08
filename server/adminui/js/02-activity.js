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
    try { const r = await api('report/log'); logBox.value = r.log || '（暂无日志记录）'; logBox.scrollTop = logBox.scrollHeight; }
    catch (e) { logBox.value = e.message; }
  };
  const run = (what, label) => h('button', { class: 'small', text: label, onclick: async () => {
    try { await api('report/run', { what }); toast('任务已在后台启动，请在下方日志中查看进度'); setTimeout(loadLog, 1500); setTimeout(loadLog, 8000); }
    catch (e) { toast(e.message, true); }
  } });

  const curProvider = g(cfg, 'analysis', 'provider') === 'gemini' ? 'gemini' : 'openai';
  const provSel = h('select', { id: 'an_provider' },
    h('option', { value: 'openai', text: 'OpenAI 兼容接口（OpenAI / DeepSeek 等）' }),
    h('option', { value: 'gemini', text: 'Gemini 原生接口（Google AI Studio / 代理）' }));
  provSel.value = curProvider;
  v.an_provider = provSel;

  const oaBase = f('OpenAI 接口地址', 'an_base', g(cfg, 'analysis', 'api_base'), {
    placeholder: 'https://api.deepseek.com', hint: '支持官方及兼容中转地址，例如 https://api.openai.com/v1 或 https://api.deepseek.com',
  });
  const oaModel = f('OpenAI 模型名称', 'an_model', g(cfg, 'analysis', 'model'), { placeholder: 'deepseek-chat' });
  const oaKey = secretField('OpenAI API Key', 'analysis.api_key', set['analysis.api_key'],
    '若服务端已配置环境变量 OPENAI_API_KEY 或 DEEPSEEK_API_KEY，将优先使用环境变量');

  const gemBase = f('Gemini 接口地址', 'an_gem_base', g(cfg, 'analysis', 'gemini_api_base'), {
    placeholder: 'https://generativelanguage.googleapis.com', hint: '支持官方及反向代理地址，请求时将自动拼接 /v1beta/models/{model}:generateContent',
  });
  const gemModel = f('Gemini 模型名称', 'an_gem_model', g(cfg, 'analysis', 'gemini_model'), { placeholder: 'gemini-2.5-flash' });
  const gemKey = secretField('Gemini API Key', 'analysis.gemini_api_key', set['analysis.gemini_api_key'],
    '若服务端已配置环境变量 GEMINI_API_KEY，将优先使用环境变量');

  const oaFields = [oaBase, oaModel, oaKey];
  const gemFields = [gemBase, gemModel, gemKey];
  const syncProvider = () => {
    const isGem = provSel.value === 'gemini';
    oaFields.forEach(el => { el.hidden = isGem; });
    gemFields.forEach(el => { el.hidden = !isGem; });
  };
  provSel.addEventListener('change', syncProvider);
  syncProvider();

  const report = h('section', { class: 'win' },
    h('h2', { text: '日报与定时任务' }),
    h('p', { class: 'hint', text: '每日定时汇总前一日 ActivityWatch 记录并调用 AI 生成日报，随后自动推送至 Telegram；支持在 OpenAI 兼容接口与 Gemini 原生接口之间切换。' }),
    h('div', { class: 'status' },
      '数据库：', st.db_ready ? h('span', { class: 'ok', text: '已连接' }) : h('span', { class: 'bad', text: '连接异常' }),
      ` · 待处理 inbox ${rp.inbox || 0} 天`,
      rp.failed ? h('span', { class: 'bad', text: ` · 处理失败 ${rp.failed} 项（.json.failed）` }) : null,
      rp.unsent_tg ? h('span', { class: 'bad', text: ` · 待补推 Telegram ${rp.unsent_tg} 篇` }) : null,
      ` · 最新日报 ${rp.last_report || '—'}`,
      rp.busy ? h('span', { class: 'gold', text: ' · 后台任务运行中' }) : null,
      rp.status_texts_error ? [h('br'), h('span', { class: 'bad', text: 'status-texts.json 解析失败：' + rp.status_texts_error })] : null),
    h('div', { class: 'row', style: 'margin-bottom:10px' },
      run('pending', '处理待生成队列'), run('weekly', '生成周报'), run('icu', '同步 Intervals.icu'),
      run('retry_tg', '补推未发日报'), run('test_tg', '发送测试消息'), h('button', { class: 'small', text: '刷新日志', onclick: loadLog })),
    h('div', { class: 'grid' },
      h('div', { class: 'full' }, chk('启用 AI 日报分析', 'an_on', g(cfg, 'analysis', 'enabled'))),
      h('div', { class: 'full' }, h('label', { for: 'an_provider', text: 'AI 接口类型' }), provSel,
        h('div', { class: 'hint', text: '两套接口配置独立保存，切换接口不会丢失另一套的密钥与参数。' })),
      ...oaFields, ...gemFields,
      f('最大输出 Token 数', 'an_tok', g(cfg, 'analysis', 'max_output_tokens'), { type: 'number', min: 500, max: 16000, step: 500 }),
      f('日报生成时间（每日）', 'an_daily', g(cfg, 'analysis', 'daily_time'), { placeholder: '00:10' }),
      f('周报生成时间', 'an_weekly', g(cfg, 'analysis', 'weekly_time'), { placeholder: 'Mon 00:40', hint: '星期请使用英文缩写：Mon Tue Wed Thu Fri Sat Sun' }),
      f('Temperature', 'an_temp', g(cfg, 'analysis', 'temperature'), { type: 'number', min: 0, max: 2, step: 0.05 }),
      h('div', { class: 'full' }, chk('启用 Telegram 推送', 'tg_on', g(cfg, 'telegram', 'enabled')), ' ',
        chk('推送日报', 'tg_daily', g(cfg, 'telegram', 'send_daily')), ' ', chk('推送周报', 'tg_weekly', g(cfg, 'telegram', 'send_weekly'))),
      secretField('Telegram Bot Token', 'telegram.bot_token', set['telegram.bot_token']),
      f('Telegram Chat ID', 'tg_chat', g(cfg, 'telegram', 'chat_id'), { placeholder: '数字 ID（群组为负数）或 @频道名' })),
    h('div', { style: 'margin-top:12px' }, h('label', { text: '运行日志（data/logs/app.log 末尾内容）' }), logBox));
  loadLog();

  /* 此刻与隐私规则 */
  const names = Object.entries(cfg.app_names || {}).map(([k, x]) => `${k} = ${x}`).join('\n');
  const privacy = h('section', { class: 'win' },
    h('h2', { text: '此刻与隐私规则' }),
    h('p', { class: 'hint', text: '配置「此刻」页与日报中的应用展示名称及隐私过滤规则。命中隐私规则的窗口不会记录标题。' }),
    h('div', { class: 'grid' },
      h('div', { class: 'full' }, chk('公开页面显示窗口标题（默认仅展示应用名称或网站域名）', 'show_title', g(cfg, 'live', 'public_show_title')), ' ',
        chk('公开页面显示健康数据卡片', 'health_pub', g(cfg, 'health', 'public'))),
      f('离线判定超时时间（秒）', 'stale', g(cfg, 'live', 'stale_sec'), { type: 'number', min: 30, max: 3600 }),
      f('「此刻」页面轮询间隔（秒）', 'poll', g(cfg, 'live', 'poll_sec'), { type: 'number', min: 5, max: 120 }),
      f('同应用片段合并间隔（秒）', 'gap', g(cfg, 'live', 'segment_gap_sec'), { type: 'number', min: 30, max: 900 }),
      h('div'),
      f('私密应用列表（每行一项：仅统计时长，公开展示为「私密应用」）', 'p_secret', lines(g(cfg, 'privacy', 'secret_apps')), { textarea: true }),
      f('隐藏标题应用列表（每行一项：仅记录应用名称）', 'p_hide', lines(g(cfg, 'privacy', 'hide_title_apps')), { textarea: true }),
      f('浏览器应用列表（每行一项：公开仅展示网站域名）', 'p_browser', lines(g(cfg, 'privacy', 'browser_apps')), { textarea: true }),
      f('应用显示名映射（每行一项，格式：进程名 = 显示名）', 'p_names', names, { textarea: true }),
      f('活动分类规则（JSON 格式）', 'p_cats', JSON.stringify(cfg.categories || [], null, 1), { textarea: true, full: true,
        hint: '示例：[{"name": "写代码", "patterns": ["(?i)vscode|cursor"]}]。按顺序匹配，以首个命中规则为准，支持正则表达式。' })));

  /* 健康同步 */
  const health = h('section', { class: 'win' },
    h('h2', { text: '健康同步（Intervals.icu）' }),
    h('div', { class: 'grid' },
      h('div', { class: 'full' }, chk('启用 Intervals.icu 健康数据同步（睡眠、静息心率、HRV）', 'icu_on', g(cfg, 'health', 'icu', 'enabled'))),
      f('Intervals.icu Athlete ID', 'icu_id', g(cfg, 'health', 'icu', 'athlete_id'), { placeholder: 'i123456' }),
      secretField('Intervals.icu API Key', 'health.icu.api_key', set['health.icu.api_key']),
      f('同步间隔（分钟）', 'icu_poll', g(cfg, 'health', 'icu', 'poll_min'), { type: 'number', min: 5, max: 1440 }),
      f('单次同步天数', 'icu_days', g(cfg, 'health', 'icu', 'days'), { type: 'number', min: 1, max: 90 })));

  const collect = () => {
    let cats;
    try { cats = JSON.parse(v.p_cats.value || '[]'); if (!Array.isArray(cats)) throw new Error('须为 JSON 数组格式'); }
    catch (e) { toast('分类规则 JSON 格式无效：' + e.message, true); return null; }
    const appNames = {};
    for (const ln of unlines(v.p_names.value)) {
      const i = ln.indexOf('=');
      if (i <= 0) { toast('应用显示名映射缺少分隔符「=」：' + ln, true); return null; }
      appNames[ln.slice(0, i).trim()] = ln.slice(i + 1).trim();
    }
    const num = id => Number(v[id].value) || 0;
    return {
      analysis: {
        enabled: v.an_on.checked, provider: v.an_provider.value,
        api_base: v.an_base.value, model: v.an_model.value,
        gemini_api_base: v.an_gem_base.value, gemini_model: v.an_gem_model.value,
        max_output_tokens: num('an_tok'), temperature: Number(v.an_temp.value),
        daily_time: v.an_daily.value.trim(), weekly_time: v.an_weekly.value.trim(),
      },
      telegram: { enabled: v.tg_on.checked, chat_id: v.tg_chat.value, send_daily: v.tg_daily.checked, send_weekly: v.tg_weekly.checked },
      live: { public_show_title: v.show_title.checked, stale_sec: num('stale'), poll_sec: num('poll'), segment_gap_sec: num('gap') },
      privacy: { secret_apps: unlines(v.p_secret.value), hide_title_apps: unlines(v.p_hide.value), browser_apps: unlines(v.p_browser.value) },
      health: { public: v.health_pub.checked, icu: { enabled: v.icu_on.checked, athlete_id: v.icu_id.value, poll_min: num('icu_poll'), days: num('icu_days') } },
      app_names: appNames, categories: cats, has_categories: true,
    };
  };

  return { sections: [report, privacy, health], collect };
}
