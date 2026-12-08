'use strict';
/* 管理后台新手配置引导弹窗：首次初始化完成自动弹出，平时可通过顶栏「新手引导」随时打开 */
let adminGuideCtx = { cfg: null, st: null, devicesCount: 0 };

function jumpToAdminSec(secId) {
  closeAdminGuide();
  const target = document.querySelector(`section.win[data-sec="${secId}"]`);
  if (!target) return;
  target.scrollIntoView({ behavior: 'smooth', block: 'start' });
  target.classList.remove('hl-flash');
  void target.offsetWidth;
  target.classList.add('hl-flash');
  setTimeout(() => target.classList.remove('hl-flash'), 2200);
}

function closeAdminGuide() {
  const m = $('#adminGuideModal');
  if (m) m.remove();
  document.removeEventListener('keydown', onAdminGuideKey);
}

function onAdminGuideKey(e) {
  if (e.key === 'Escape') closeAdminGuide();
}

function adminGuideSteps(cfg, st, devCount) {
  const siteDone = Boolean(cfg && cfg.site && cfg.site.title && cfg.profile && cfg.profile.name);
  const neDone = Boolean(st && st.netease && st.netease.bound);
  const animeDone = Boolean((cfg && cfg.bangumi && cfg.bangumi.user) || (cfg && cfg.jellyfin && cfg.jellyfin.url));
  const upDone = Boolean(cfg && cfg.uptime && cfg.uptime.url);
  const set = (cfg && cfg.secrets_set) || {};
  const aiDone = Boolean(set['analysis.api_key'] || set['analysis.gemini_api_key']);
  const tgDone = Boolean(cfg && cfg.telegram && cfg.telegram.enabled && cfg.telegram.chat_id);
  const icuDone = Boolean(cfg && cfg.health && cfg.health.icu && cfg.health.icu.enabled);

  return [
    {
      tab: '1. 站点资料',
      title: '完善站点与基础资料（推荐先填）',
      lead: '这些信息会显示在首页、账户页、浏览器标题和「此刻」状态语中。改完任意区块后，记得点页面底部「保存配置」。',
      items: [
        {
          name: '站点名称、展示名、时区与头像',
          desc: '确认「时区」与你所在地区一致（默认 Asia/Shanghai），上传透明 PNG 头像并添加账户页社交链接。',
          done: siteDone,
          tag: siteDone ? '已填写' : '建议填写',
          sec: 'site',
        },
        {
          name: '系统资源名称与监控磁盘',
          desc: '修改 PC 与服务器显示名；如需监控宿主机其他挂载卷，可先在 compose.yml 挂载后在此添加。',
          done: Boolean(cfg && cfg.stats && cfg.stats.disks && cfg.stats.disks.length > 0),
          tag: '可选微调',
          sec: 'stats',
        },
      ],
      tip: '提示：管理后台支持统一编辑后点底部固定栏的「保存配置」一次生效，无需重启容器。',
    },
    {
      tab: '2. 配对设备',
      title: '配对电脑与手机（「此刻」实时状态）',
      lead: '在「设备 → 添加新设备」生成一次性配对码（10 分钟有效），即可实时展示你正在用的软件、正在听的歌与系统状态。',
      items: [
        {
          name: '生成配对码（当前已配对 ' + devCount + ' 台）',
          desc: '手机外网上报时请确认「设备连接地址」为公网 https:// 域名；每台设备拥有独立令牌，可随时停用。',
          done: devCount > 0,
          tag: devCount > 0 ? '已配对 ' + devCount + ' 台' : '待配对',
          sec: 'devices',
        },
        {
          name: '电脑端 hl-agent 与 ActivityWatch',
          desc: '从 GitHub Releases 下载 hl-agent 运行，托盘设置页粘贴配对链接并勾选开机自启；装上 ActivityWatch（5600 端口）即可自动上传日报原始数据。',
          done: false,
          tag: '客户端',
          sec: 'devices',
        },
        {
          name: '安卓端扫码配对与权限',
          desc: '安装 Releases 签名版 APK 后点「扫二维码配对」，并在系统设置中开启使用情况访问、通知使用权与电池优化白名单。',
          done: false,
          tag: '客户端',
          sec: 'devices',
        },
      ],
      tip: '提示：将编译好的 APK 放到服务端 data/downloads/hongtang-live.apk 后，手机可直接访问 /app/hongtang-live.apk 下载。',
    },
    {
      tab: '3. 影音监控',
      title: '音乐、番剧墙与服务状态（按需选配）',
      lead: '以下模块用不到可直接留空。所有容器内网互联请使用容器名或 host.docker.internal，切勿填 127.0.0.1。',
      items: [
        {
          name: '网易云音乐（api-enhanced）',
          desc: '推荐同机 Docker 内网部署 NeteaseCloudMusicApiEnhanced/api-enhanced（如 http://ncm-api:3000），保存后前往首页「账户」扫码绑定一次即可自动后台缓存快照。',
          done: neDone,
          tag: neDone ? '已绑定' : '选配',
          sec: 'netease',
        },
        {
          name: '番剧墙（Bangumi + Jellyfin）',
          desc: '填 Bangumi 用户名（私密收藏加 Access Token）和/或 Jellyfin 内网地址与 API Key，双源自动合并去重。',
          done: animeDone,
          tag: animeDone ? '已配置' : '选配',
          sec: 'anime',
        },
        {
          name: '服务状态（Uptime Kuma）',
          desc: '填写内网地址（如 http://uptime-kuma:3001）与状态页 Slug，在站点直接展示在线状态。',
          done: upDone,
          tag: upDone ? '已配置' : '选配',
          sec: 'uptime',
        },
      ],
      tip: '提示：如果不部署网易云 API，仅靠电脑/手机客户端上报一样可以展示「正在听」和本地听歌记录。',
    },
    {
      tab: '4. 日报隐私',
      title: 'AI 日报、Telegram 与隐私规则（按需选配）',
      lead: '支持 OpenAI 兼容（DeepSeek 等）与 Gemini 原生两套 AI 接口，并内置「测试生成日报」与「发送测试消息」方便立即验证。',
      items: [
        {
          name: 'AI 日报 / 周报与 Telegram 推送',
          desc: '选好接口类型、填入 API Key、按需修改生成时间与自定义人设提示词；保存后点「测试生成日报」预览效果（不入库不覆盖）。',
          done: aiDone,
          tag: aiDone ? (tgDone ? 'AI + TG 已配' : 'AI 已配') : '选配',
          sec: 'report',
        },
        {
          name: '此刻与隐私过滤规则',
          desc: '默认关闭公开窗口标题，内置密码管理器/网银/聊天软件过滤名单，可随时增删应用映射与分类正则。',
          done: true,
          tag: '默认已护航',
          sec: 'privacy',
        },
        {
          name: '健康同步（Intervals.icu）',
          desc: '填入 Athlete ID 与 API Key 即可定时同步睡眠、静息心率与 HRV 指标。',
          done: icuDone,
          tag: icuDone ? '已启用' : '选配',
          sec: 'health',
        },
      ],
      tip: '提示：以后随时可以点击页面顶部右侧的「新手引导」按钮再次打开本向导。',
    },
  ];
}

function openAdminGuide(cfg, st, startIdx = 0) {
  if (cfg) adminGuideCtx.cfg = cfg;
  if (st) adminGuideCtx.st = st;
  closeAdminGuide();

  const steps = adminGuideSteps(adminGuideCtx.cfg, adminGuideCtx.st, adminGuideCtx.devicesCount);
  let idx = Math.max(0, Math.min(startIdx, steps.length - 1));

  const mask = h('div', { id: 'adminGuideModal', class: 'g-mask', onclick: closeAdminGuide });
  const render = () => {
    const s = steps[idx];
    const tabs = h('div', { class: 'g-tabs', role: 'tablist' }, steps.map((it, i) =>
      h('button', {
        type: 'button',
        class: 'g-tab' + (i === idx ? ' is-on' : ''),
        text: it.tab,
        onclick: () => { idx = i; render(); },
      })));

    const list = h('div', { class: 'list' }, s.items.map(it =>
      h('div', { class: 'g-item' },
        h('div', { class: 'g-item-top' },
          h('b', { text: it.name }),
          h('span', { class: 'g-badge ' + (it.done ? 'ok' : 'muted'), text: (it.done ? '✓ ' : '○ ') + it.tag }),
          h('button', { type: 'button', class: 'small', text: '定位到此项', onclick: () => jumpToAdminSec(it.sec) })),
        h('div', { class: 'hint', text: it.desc }))));

    const prev = h('button', {
      type: 'button',
      class: 'small',
      text: '上一步',
      disabled: idx === 0,
      onclick: () => { if (idx > 0) { idx--; render(); } },
    });
    const next = idx < steps.length - 1
      ? h('button', { type: 'button', class: 'primary small', text: '下一步', onclick: () => { idx++; render(); } })
      : h('button', { type: 'button', class: 'primary small', text: '开始配置', onclick: closeAdminGuide });

    const dlg = h('div', { class: 'g-dlg', role: 'dialog', 'aria-modal': 'true', onclick: e => e.stopPropagation() },
      h('div', { class: 'g-head' },
        h('b', { text: '新手配置引导' }),
        h('span', { class: 'sp' }),
        h('button', { type: 'button', class: 'small', text: '关闭 ×', onclick: closeAdminGuide })),
      tabs,
      h('div', { class: 'g-body' },
        h('div', { class: 'g-title', text: s.title }),
        h('p', { class: 'hint', style: 'margin:0 0 10px', text: s.lead }),
        list,
        h('div', { class: 'status', style: 'margin:12px 0 0', text: s.tip })),
      h('div', { class: 'g-foot' },
        h('button', { type: 'button', class: 'small', text: '跳过引导', onclick: closeAdminGuide }),
        h('div', { class: 'row' }, prev, next)));

    mask.replaceChildren(dlg);
  };

  render();
  document.body.appendChild(mask);
  document.addEventListener('keydown', onAdminGuideKey);
}

function maybeShowAdminGuide(cfg, st) {
  adminGuideCtx.cfg = cfg;
  adminGuideCtx.st = st;
  let shouldOpen = false;
  try {
    if (sessionStorage.getItem('hl_admin_guide') === '1') {
      sessionStorage.removeItem('hl_admin_guide');
      shouldOpen = true;
    }
  } catch (e) { /* ignore */ }
  if (shouldOpen) openAdminGuide(cfg, st, 0);
}
