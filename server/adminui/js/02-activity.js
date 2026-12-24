'use strict';
/* 日报与定时任务、此刻与隐私规则、健康同步（纳入主表单统一保存） */
const lines = a => (a || []).join('\n');
const unlines = s => String(s || '').split('\n').map(x => x.trim()).filter(Boolean);

const WEEKDAYS = [
  ['Mon', '周一'], ['Tue', '周二'], ['Wed', '周三'], ['Thu', '周四'],
  ['Fri', '周五'], ['Sat', '周六'], ['Sun', '周日'],
];

function makeSelect(id, opts, val) {
  const s = h('select', { id }, opts.map(([k, label]) => h('option', { value: k, text: label })));
  s.value = val;
  return s;
}

function makeTimePicker(idPrefix, raw, def) {
  const m = String(raw || def || '00:10').trim().match(/^([01]\d|2[0-3]):([0-5]\d)$/);
  const hh = m ? m[1] : String(def || '00:10').slice(0, 2);
  const mm = m ? m[2] : String(def || '00:10').slice(3, 5);
  const hours = Array.from({ length: 24 }, (_, i) => {
    const k = String(i).padStart(2, '0');
    return [k, `${k} 时`];
  });
  const minsSet = new Set(Array.from({ length: 12 }, (_, i) => String(i * 5).padStart(2, '0')));
  minsSet.add(mm);
  const mins = [...minsSet].sort().map(k => [k, `${k} 分`]);
  const hSel = makeSelect(idPrefix + '_h', hours, hh);
  const mSel = makeSelect(idPrefix + '_m', mins, mm);
  return {
    el: h('div', { class: 'time-pick' }, hSel, mSel),
    value: () => `${hSel.value}:${mSel.value}`,
  };
}

function makeWeeklyPicker(idPrefix, raw) {
  const parts = String(raw || 'Mon 00:40').trim().split(/\s+/);
  const wd = WEEKDAYS.some(([k]) => k === parts[0]) ? parts[0] : 'Mon';
  const dSel = makeSelect(idPrefix + '_d', WEEKDAYS, wd);
  const tp = makeTimePicker(idPrefix, parts[1] || '00:40', '00:40');
  tp.el.prepend(dSel);
  return {
    el: tp.el,
    value: () => `${dSel.value} ${tp.value()}`,
  };
}

function buildActivitySections(cfg, st, v, f, chk) {
  const set = cfg.secrets_set || {};
  const rp = st.report || {};
  const defP = rp.default_prompts || {};
  const presets = Array.isArray(rp.prompt_presets) && rp.prompt_presets.length ? rp.prompt_presets : [
    { id: 'whale', name: '鲸鱼娘·大肥鱼（傲娇嘴毒）', ...defP },
  ];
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

  /* 生成时间选项器 */
  const dailyPick = makeTimePicker('an_daily', g(cfg, 'analysis', 'daily_time'), '00:10');
  const weeklyPick = makeWeeklyPicker('an_weekly', g(cfg, 'analysis', 'weekly_time'));

  /* 日报与周报人设 / 提示词设置 */
  const curPersona = presets.some(p => p.id === g(cfg, 'analysis', 'persona')) ? g(cfg, 'analysis', 'persona') : presets[0].id;
  const personaSel = makeSelect('an_persona', presets.map(p => [p.id, p.name]), curPersona);
  v.an_persona = personaSel;
  const curPreset = () => presets.find(p => p.id === personaSel.value) || presets[0];

  const dpSys = f('日报系统提示词（人设与语气）', 'an_daily_sys', g(cfg, 'analysis', 'daily_system_prompt') || '', {
    textarea: true, full: true, placeholder: '留空则跟随上方所选内置人设预设',
    hint: '用于覆盖所选人设的角色与语气；请保留「只输出 JSON」的要求。',
  });
  const dpUsr = f('日报任务提示词（数据结构与写作要求）', 'an_daily_usr', g(cfg, 'analysis', 'daily_user_prompt') || '', {
    textarea: true, full: true, placeholder: '留空则跟随上方所选内置人设模板（支持 {date} 与 {payload} 占位符）',
    hint: '支持 {date}（日期）与 {payload}（活动 JSON 数据）占位符；若省略 {payload}，系统将自动附在末尾。',
  });
  const wpSys = f('周报系统提示词（人设与语气）', 'an_weekly_sys', g(cfg, 'analysis', 'weekly_system_prompt') || '', {
    textarea: true, full: true, placeholder: '留空则跟随上方所选内置人设预设',
  });
  const wpUsr = f('周报任务提示词（数据结构与写作要求）', 'an_weekly_usr', g(cfg, 'analysis', 'weekly_user_prompt') || '', {
    textarea: true, full: true, placeholder: '留空则跟随上方所选内置人设模板（支持 {payload} 占位符）',
    hint: '支持 {payload}（最近 7 天汇总 JSON）占位符；若省略 {payload}，系统将自动附在末尾。',
  });
  const hasCustomPrompt = ['daily_system_prompt', 'daily_user_prompt', 'weekly_system_prompt', 'weekly_user_prompt']
    .some(k => String(g(cfg, 'analysis', k) || '').trim() !== '');
  const setValAndDirty = (el, val) => {
    el.value = val;
    el.dispatchEvent(new Event('input', { bubbles: true }));
  };
  const promptFold = h('details', { class: 'fold full' },
    h('summary', { text: `自定义日报 / 周报提示词（${hasCustomPrompt ? '已自定义覆盖' : '跟随上方预设'}）` }),
    h('div', { class: 'grid' },
      h('div', { class: 'full row' },
        h('button', { type: 'button', class: 'small', text: '载入当前人设日报模板', onclick: () => {
          const p = curPreset();
          setValAndDirty(v.an_daily_sys, p.daily_system || '');
          setValAndDirty(v.an_daily_usr, p.daily_user || '');
          toast(`已载入「${p.name}」日报模板，修改后点击底部保存生效`);
        } }),
        h('button', { type: 'button', class: 'small', text: '恢复日报跟随预设', onclick: () => {
          setValAndDirty(v.an_daily_sys, '');
          setValAndDirty(v.an_daily_usr, '');
          toast('已清空日报自定义覆盖，保存后将跟随上方人设预设');
        } }),
        h('button', { type: 'button', class: 'small', text: '载入当前人设周报模板', onclick: () => {
          const p = curPreset();
          setValAndDirty(v.an_weekly_sys, p.weekly_system || '');
          setValAndDirty(v.an_weekly_usr, p.weekly_user || '');
          toast(`已载入「${p.name}」周报模板，修改后点击底部保存生效`);
        } }),
        h('button', { type: 'button', class: 'small', text: '恢复周报跟随预设', onclick: () => {
          setValAndDirty(v.an_weekly_sys, '');
          setValAndDirty(v.an_weekly_usr, '');
          toast('已清空周报自定义覆盖，保存后将跟随上方人设预设');
        } })),
      dpSys, dpUsr, wpSys, wpUsr));

  /* 测试生成日报 / 周报 */
  const testSendTg = h('input', { type: 'checkbox' });
  const testStatus = h('div', { class: 'status', style: 'margin:8px 0' });
  const testOut = h('textarea', { readonly: true, spellcheck: 'false', style: 'min-height:220px' });
  const testWrap = h('div', { style: 'margin-top:10px', hidden: true }, testStatus, testOut);
  const testBtns = [];
  const runTest = (kind, label) => {
    const btn = h('button', { type: 'button', class: 'small', text: label, onclick: async () => {
      testBtns.forEach(b => { b.disabled = true; });
      testWrap.hidden = false;
      testStatus.className = 'status gold';
      testStatus.textContent = `正在使用已保存配置测试生成${kind === 'daily' ? '日报' : '周报'}，请稍候…`;
      testOut.value = '';
      try {
        const r = await api('report/test', { kind, send_tg: testSendTg.checked });
        const sec = ((r.elapsed_ms || 0) / 1000).toFixed(1);
        const tgNote = testSendTg.checked ? (r.tg_sent ? ' · Telegram 已推送' : ' · Telegram 推送失败') : ' · 未推送 Telegram';
        testStatus.className = 'status ok';
        testStatus.textContent = `测试生成成功 · 接口：${r.provider}/${r.model} · 数据源：${r.source} · 耗时 ${sec}s${tgNote}`;
        testOut.value = r.markdown || JSON.stringify(r.analysis || {}, null, 2);
        toast(`${kind === 'daily' ? '日报' : '周报'}测试生成成功`);
      } catch (e) {
        testStatus.className = 'status bad';
        testStatus.textContent = `测试生成失败：${e.message}`;
        toast(e.message, true);
      } finally {
        testBtns.forEach(b => { b.disabled = false; });
        loadLog();
      }
    } });
    testBtns.push(btn);
    return btn;
  };
  const testBox = h('div', { style: 'margin-top:14px;border-top:2px dotted var(--track);padding-top:12px' },
    h('label', { text: '测试 AI 生成（不入库、不覆盖历史日报）' }),
    h('div', { class: 'row' },
      runTest('daily', '测试生成日报'),
      runTest('weekly', '测试生成周报'),
      h('label', { class: 'chk', style: 'margin-top:0' }, testSendTg, '同时推送测试结果到 Telegram')),
    h('div', { class: 'hint', style: 'margin-top:4px', text: '测试将使用当前已保存的 AI 接口、模型与提示词；若刚做过调整，请先点击页面底部「保存配置」。' }),
    testWrap);

  const report = h('section', { class: 'win', 'data-sec': 'report' },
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
      f('Temperature', 'an_temp', g(cfg, 'analysis', 'temperature'), { type: 'number', min: 0, max: 2, step: 0.05 }),
      h('div', {}, h('label', { text: '日报生成时间（每日）' }), dailyPick.el,
        h('div', { class: 'hint', text: '默认 00:10，等待零点后完整数据上传完成再生成' })),
      h('div', {}, h('label', { text: '周报生成时间（每周）' }), weeklyPick.el,
        h('div', { class: 'hint', text: '默认周一 00:40，汇总最近 7 天日报数据' })),
      h('div', { class: 'full' }, h('label', { for: 'an_persona', text: 'AI 人设预设' }), personaSel,
        h('div', { class: 'hint', text: '切换后自动使用对应内置日报与周报提示词；若下方填写了自定义提示词，将优先使用自定义内容。' })),
      promptFold,
      h('div', { class: 'full' }, chk('启用 Telegram 推送', 'tg_on', g(cfg, 'telegram', 'enabled')), ' ',
        chk('推送日报', 'tg_daily', g(cfg, 'telegram', 'send_daily')), ' ', chk('推送周报', 'tg_weekly', g(cfg, 'telegram', 'send_weekly'))),
      secretField('Telegram Bot Token', 'telegram.bot_token', set['telegram.bot_token']),
      f('Telegram Chat ID', 'tg_chat', g(cfg, 'telegram', 'chat_id'), { placeholder: '数字 ID（群组为负数）或 @频道名' })),
    testBox,
    h('div', { style: 'margin-top:12px' }, h('label', { text: '运行日志（data/logs/app.log 末尾内容）' }), logBox));
  loadLog();

  /* 此刻与隐私规则 */
  const names = Object.entries(cfg.app_names || {}).map(([k, x]) => `${k} = ${x}`).join('\n');
  const privacy = h('section', { class: 'win', 'data-sec': 'privacy' },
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
  const health = h('section', { class: 'win', 'data-sec': 'health' },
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
        enabled: v.an_on.checked, provider: v.an_provider.value, persona: v.an_persona.value,
        api_base: v.an_base.value, model: v.an_model.value,
        gemini_api_base: v.an_gem_base.value, gemini_model: v.an_gem_model.value,
        daily_system_prompt: v.an_daily_sys.value, daily_user_prompt: v.an_daily_usr.value,
        weekly_system_prompt: v.an_weekly_sys.value, weekly_user_prompt: v.an_weekly_usr.value,
        max_output_tokens: num('an_tok'), temperature: Number(v.an_temp.value),
        daily_time: dailyPick.value(), weekly_time: weeklyPick.value(),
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
