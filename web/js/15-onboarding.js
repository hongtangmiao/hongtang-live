'use strict';
/* 首次部署新手引导弹窗：仅在服务端尚未初始化（SITE.needs_setup === true）或 URL 带 ?guide=1 时启用 */
(() => {
  const SESS_KEY = 'hl-ob-hide';
  const forceGuide = typeof q !== 'undefined' && q.get('guide') === '1';
  const needsSetup = Boolean(typeof SITE !== 'undefined' && SITE.needs_setup);
  if (!needsSetup && !forceGuide) return;

  const COPY = {
    zh: {
      modalTitle: '首次部署 · 新手配置引导',
      langBtn: '日本語',
      close: '关闭',
      fab: '▶ 新手配置引导',
      later: '稍后配置，先逛首页',
      prev: '上一步',
      next: '下一步',
      goAdmin: '前往 /admin 初始化 →',
      copy: '复制命令',
      copied: '已复制命令',
      copyFail: '请手动选中复制',
      steps: [
        {
          tab: '1. 初始化',
          title: '欢迎使用 hongtang-live',
          lead: '服务已成功运行！首次使用只需 2 分钟在管理后台设置管理员密码，填写站点与个人资料，完成后本引导会自动消失。',
          cmd: 'docker logs hongtang-live | grep 设置码',
          cards: [
            { t: '获取一次性设置码', d: '在服务器终端执行上方命令，日志中会打印 8 位一次性设置码（若已配置 HL_ADMIN_PASSWORD 环境变量则可直接登录）。', full: true },
            { t: '进入 /admin 完成初始化', d: '输入设置码与至少 8 位管理员密码，顺手填写站点名称、展示名、时区并上传头像。' },
            { t: '公网安全提醒', d: '如需公网访问或外网手机上报，务必通过 HTTPS 反向代理（Nginx / Caddy / Cloudflare Tunnel）暴露服务。' },
          ],
          note: '所有配置保存在 data/config.json，初始化完成后普通访客不会看到此引导弹窗。',
        },
        {
          tab: '2. 连设备',
          title: '连接电脑与手机（「此刻」状态）',
          lead: '登录 /admin 后，在顶部「设备 → 添加新设备」生成一次性配对码（10 分钟有效），即可实时展示你正在用的软件、音乐与系统状态。',
          cards: [
            { t: '电脑端（hl-agent）', d: '从 GitHub Releases 下载 Windows / Linux 托盘程序运行，打开托盘设置页粘贴配对链接，并勾选开机自启。' },
            { t: '安卓端（Android App）', d: '从 GitHub Releases 下载签名版 APK 安装，打开 App 点「扫二维码配对」，并授予使用情况访问、通知使用权与电池优化白名单。' },
            { t: 'ActivityWatch（用于 AI 日报）', d: '如需每日 AI 总结，在电脑安装开源工具 ActivityWatch（默认 5600 端口），hl-agent 会自动定时汇总上传。', full: true },
          ],
          note: '生成配对码时，若手机需在 4G/5G 外网上报，请确认「设备连接地址」为公网 https:// 域名。',
        },
        {
          tab: '3. 影音墙',
          title: '音乐页、番剧墙与服务状态（选配）',
          lead: '以下模块全部按需开启，用不到直接留空即可。所有密钥与连接都在 /admin 网页内完成，保存后立即生效。',
          cards: [
            { t: '网易云音乐（api-enhanced）', d: '推荐与本容器同机 Docker 内网部署 NeteaseCloudMusicApiEnhanced/api-enhanced（如 http://ncm-api:3000），在后台填好地址后到首页「账户」扫码绑定一次。' },
            { t: '不部署 API 也能记录听歌', d: '若只需「正在听」与本地听歌统计，仅靠电脑/手机客户端上报即可跨平台记录（QQ 音乐 / Spotify / 网易云等均支持）。' },
            { t: '番剧墙（Bangumi + Jellyfin）', d: '填入 Bangumi 用户名（私密收藏加 Access Token）和/或 Jellyfin 内网地址与 API Key，自动合并去重。' },
            { t: '服务状态（Uptime Kuma）', d: '填入 Uptime Kuma 内网地址与状态页 Slug（默认 web），即可在站点集成实时服务监控页。' },
          ],
          note: '容器内访问同机其他服务请用容器名或 http://host.docker.internal:<端口>，切勿填 127.0.0.1。',
        },
        {
          tab: '4. AI 日报',
          title: 'AI 日报、健康同步与隐私规则（选配）',
          lead: '配置好 AI 模型后，服务端每天定时总结 ActivityWatch 记录并可推送到 Telegram；随时可在后台一键测试生成。',
          cards: [
            { t: '双 AI 接口与自定义人设', d: '同时支持 OpenAI 兼容（如 DeepSeek）与 Gemini 原生接口，支持自定义日报/周报人设提示词，且内置「测试生成日报」预览按钮。' },
            { t: 'Telegram 推送 & Intervals.icu', d: '填好 Bot Token 与 Chat ID 即可定时推日报；连接 Intervals.icu 自动同步睡眠、静息心率与 HRV。' },
            { t: '默认隐私保护', d: '公开页面默认隐藏窗口标题，内置密码管理器、网银与聊天软件过滤规则，均可在 /admin「此刻与隐私规则」自定义。', full: true },
          ],
          note: '准备好了？点击右下角前往 /admin 完成初始化，初始化后后台还会提供一份可点击定位的配置清单。',
        },
      ],
    },
    ja: {
      modalTitle: '初回セットアップ · はじめてガイド',
      langBtn: '中文',
      close: '閉じる',
      fab: '▶ はじめてガイド',
      later: 'あとで設定する',
      prev: '前へ',
      next: '次へ',
      goAdmin: '/admin で初期設定 →',
      copy: 'コピー',
      copied: 'コピーしました',
      copyFail: '手動でコピーしてください',
      steps: [
        {
          tab: '1. 初期設定',
          title: 'hongtang-live へようこそ',
          lead: 'サーバーが正常に起動しました。まずは /admin で管理者パスワードとサイトの基本情報を設定してください。完了するとこのガイドは自動的に非表示になります。',
          cmd: 'docker logs hongtang-live | grep 设置码',
          cards: [
            { t: 'ワンタイム設定コードを確認', d: '上のコマンドをサーバーで実行し、ログに表示された 8 桁の設定コードを取得してください（HL_ADMIN_PASSWORD を設定済みの場合はそのままログインできます）。', full: true },
            { t: '/admin で管理者を作成', d: '設定コードと 8 文字以上のパスワードを登録し、サイト名・表示名・タイムゾーン・アバターを設定します。' },
            { t: 'HTTPS リバースプロキシ推奨', d: '外部公開する場合は Nginx / Caddy / Cloudflare Tunnel などで必ず HTTPS 化してください。' },
          ],
          note: '設定は data/config.json に保存され、初期化後は一般の訪問者には表示されません。',
        },
        {
          tab: '2. デバイス',
          title: 'PC・スマホを連携（「いま」表示）',
          lead: '/admin の「设备 → 添加新设备」で 10 分間有効なペアリングコードを発行し、使用中のアプリ・再生中の曲・システム統計をリアルタイム共有できます。',
          cards: [
            { t: 'PC 向け（hl-agent）', d: 'GitHub Releases から Windows / Linux 版をダウンロードして起動し、トレイ設定画面にペアリングリンクを貼り付けます。' },
            { t: 'Android アプリ（APK）', d: 'GitHub Releases から APK をインストールして QR コードを読み取り、使用状況アクセス・通知アクセス・バッテリー最適化除外を許可します。' },
            { t: 'ActivityWatch（AI 日報用）', d: 'AI 日報を使う場合は PC に ActivityWatch（ポート 5600）をインストールしておくと自動で日次アップロードされます。', full: true },
          ],
          note: '外出先のスマホから送信する場合は、ペアリング時の接続先 URL に公開 https:// ドメインを指定してください。',
        },
        {
          tab: '3. 連携機能',
          title: '音楽・アニメウォール・監視（任意）',
          lead: '以下の連携はすべて任意です。使わない項目は空欄のままで問題ありません。',
          cards: [
            { t: 'NetEase 音楽（api-enhanced）', d: '同一ホストの Docker 内部ネットワークで NeteaseCloudMusicApiEnhanced/api-enhanced（例：http://ncm-api:3000）を起動し、/#account で QR 連携します。' },
            { t: 'API なしでも再生履歴を記録', d: 'PC / Android クライアントからの送信だけでも「いま再生中」とローカル聴取統計を利用できます。' },
            { t: 'アニメウォール（Bangumi / Jellyfin）', d: 'Bangumi ユーザー名や Jellyfin の内部 URL・API キーを入力すると自動で統合されます。' },
            { t: 'サービス状態（Uptime Kuma）', d: 'Uptime Kuma の内部 URL とステータスページ Slug（既定 web）を設定できます。' },
          ],
          note: 'Docker コンテナ内から同一ホストの別サービスへ接続する際は 127.0.0.1 ではなくコンテナ名または host.docker.internal を使ってください。',
        },
        {
          tab: '4. AI 日報',
          title: 'AI 日報・ヘルスケア・プライバシー（任意）',
          lead: 'AI モデルを設定すると毎日の活動を自動で要約し、Telegram に通知できます。管理画面からテスト生成も可能です。',
          cards: [
            { t: 'OpenAI 互換 / Gemini 対応', d: 'DeepSeek 等の OpenAI 互換 API と Gemini ネイティブ API の両方に対応し、プロンプトのカスタマイズやテスト生成ができます。' },
            { t: 'Telegram 通知 & Intervals.icu', d: 'Bot Token と Chat ID で日報を配信。Intervals.icu 連携で睡眠・心拍・HRV を自動同期します。' },
            { t: 'プライバシー保護が既定で有効', d: '公開画面ではウィンドウタイトルを既定で非表示にし、パスワード管理やチャットアプリの除外ルールも /admin で調整できます。', full: true },
          ],
          note: '右下のボタンから /admin を開いて初期設定を始めましょう。完了後は設定画面内でもガイドを確認できます。',
        },
      ],
    },
  };

  function el(tag, attrs, ...kids) {
    const node = document.createElement(tag);
    for (const [k, v] of Object.entries(attrs || {})) {
      if (v == null || v === false) continue;
      if (k === 'class') node.className = v;
      else if (k === 'text') node.textContent = v;
      else if (k.startsWith('on')) node.addEventListener(k.slice(2), v);
      else node.setAttribute(k, v === true ? '' : v);
    }
    for (const c of kids.flat()) {
      if (c == null || c === false) continue;
      node.append(c instanceof Node ? c : document.createTextNode(String(c)));
    }
    return node;
  }

  function initialLang() {
    if (typeof q !== 'undefined' && (q.get('lang') === 'zh' || q.get('lang') === 'ja')) return q.get('lang');
    const saved = typeof store !== 'undefined' ? store.get('amk-lang') : null;
    if (saved === 'zh' || saved === 'ja') return saved;
    const nav = (navigator.language || '').toLowerCase();
    if (nav.startsWith('zh')) return 'zh';
    return typeof lang !== 'undefined' && COPY[lang] ? lang : 'zh';
  }

  let obLang = initialLang();
  let stepIdx = 0;
  let maskEl = null;
  let fabEl = null;

  function dismissSession() {
    try { sessionStorage.setItem(SESS_KEY, '1'); } catch (e) { /* ignore */ }
  }
  function isDismissed() {
    try { return sessionStorage.getItem(SESS_KEY) === '1'; } catch (e) { return false; }
  }

  function removeFab() {
    if (fabEl) { fabEl.remove(); fabEl = null; }
  }

  function ensureFab() {
    removeFab();
    const t0 = COPY[obLang] || COPY.zh;
    fabEl = el('button', {
      id: 'hlGuideFab',
      type: 'button',
      class: 'hl-ob-fab',
      text: t0.fab,
      onclick: () => openModal(stepIdx),
    });
    document.body.appendChild(fabEl);
  }

  function closeModal(remember = true) {
    if (maskEl) { maskEl.remove(); maskEl = null; }
    document.removeEventListener('keydown', onKey);
    if (remember) dismissSession();
    ensureFab();
  }

  function onKey(e) {
    if (e.key === 'Escape') closeModal(true);
  }

  function copyCmd(cmd, btn, t0) {
    const done = () => {
      if (typeof toast === 'function') toast(t0.copied);
      const old = btn.textContent;
      btn.textContent = t0.copied;
      setTimeout(() => { btn.textContent = old; }, 1600);
    };
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(cmd).then(done, () => {
        if (typeof toast === 'function') toast(t0.copyFail);
      });
    } else if (typeof toast === 'function') {
      toast(t0.copyFail);
    }
  }

  function renderModal() {
    if (!maskEl) return;
    const t0 = COPY[obLang] || COPY.zh;
    const st = t0.steps[stepIdx] || t0.steps[0];

    const tabs = el('div', { class: 'hl-ob-tabs', role: 'tablist' },
      t0.steps.map((s, i) => el('button', {
        type: 'button',
        role: 'tab',
        'aria-selected': i === stepIdx ? 'true' : 'false',
        class: 'hl-ob-tab' + (i === stepIdx ? ' is-on' : ''),
        text: s.tab,
        onclick: () => { stepIdx = i; renderModal(); },
      })));

    const bodyKids = [
      el('h3', { class: 'hl-ob-h3', text: st.title }),
      el('p', { class: 'hl-ob-lead', text: st.lead }),
    ];

    if (st.cmd) {
      const copyBtn = el('button', { type: 'button', class: 'hl-ob-mini-btn', text: t0.copy });
      copyBtn.addEventListener('click', () => copyCmd(st.cmd, copyBtn, t0));
      bodyKids.push(el('div', { class: 'hl-ob-cmd' }, el('code', { text: st.cmd }), copyBtn));
    }

    if (st.cards && st.cards.length) {
      bodyKids.push(el('div', { class: 'hl-ob-cards' },
        st.cards.map(c => el('div', { class: 'hl-ob-card' + (c.full ? ' is-full' : '') },
          el('div', { class: 'hl-ob-card-t', text: c.t }),
          el('p', { class: 'hl-ob-card-d', text: c.d })))));
    }

    if (st.note) {
      bodyKids.push(el('div', { class: 'hl-ob-note', text: st.note }));
    }

    const prevBtn = el('button', {
      type: 'button',
      class: 'hl-ob-btn',
      text: t0.prev,
      disabled: stepIdx === 0 ? true : false,
      onclick: () => { if (stepIdx > 0) { stepIdx--; renderModal(); } },
    });

    const nextOrAdmin = stepIdx < t0.steps.length - 1
      ? el('button', {
          type: 'button',
          class: 'hl-ob-btn is-primary',
          text: t0.next,
          onclick: () => { stepIdx++; renderModal(); },
        })
      : el('a', { class: 'hl-ob-btn is-primary', href: '/admin', text: t0.goAdmin });

    const quickAdmin = stepIdx < t0.steps.length - 1
      ? el('a', { class: 'hl-ob-btn', href: '/admin', text: t0.goAdmin })
      : null;

    const dialog = el('div', {
      class: 'hl-ob-dialog',
      role: 'dialog',
      'aria-modal': 'true',
      'aria-label': t0.modalTitle,
      onclick: e => e.stopPropagation(),
    },
      el('div', { class: 'hl-ob-head' },
        el('h2', { class: 'hl-ob-title', text: t0.modalTitle }),
        el('div', { class: 'hl-ob-head-act' },
          el('button', {
            type: 'button',
            class: 'hl-ob-mini-btn',
            text: t0.langBtn,
            onclick: () => { obLang = obLang === 'zh' ? 'ja' : 'zh'; renderModal(); },
          }),
          el('button', {
            type: 'button',
            class: 'hl-ob-mini-btn',
            'data-ob-close': '1',
            'aria-label': t0.close,
            text: '×',
            onclick: () => closeModal(true),
          }))),
      tabs,
      el('div', { class: 'hl-ob-body' }, bodyKids),
      el('div', { class: 'hl-ob-foot' },
        el('button', {
          type: 'button',
          class: 'hl-ob-mini-btn',
          'data-ob-later': '1',
          text: t0.later,
          onclick: () => closeModal(true),
        }),
        el('div', { class: 'hl-ob-foot-grp' }, prevBtn, quickAdmin, nextOrAdmin)));

    maskEl.replaceChildren(dialog);
  }

  function openModal(startStep = 0) {
    removeFab();
    stepIdx = Math.max(0, Math.min(startStep, 3));
    if (!maskEl) {
      maskEl = el('div', {
        id: 'hlGuideModal',
        class: 'hl-ob-mask',
        onclick: () => closeModal(true),
      });
      document.body.appendChild(maskEl);
      document.addEventListener('keydown', onKey);
    }
    renderModal();
  }

  window.HL_ONBOARD = { open: openModal, close: () => closeModal(true) };

  function init() {
    if (forceGuide || !isDismissed()) {
      openModal(0);
    } else {
      ensureFab();
    }
  }

  if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', init);
  else init();
})();
