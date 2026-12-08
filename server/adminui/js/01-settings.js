'use strict';
/* 主设置表单 renderSettings（admin.html 按 00→03 顺序加载） */
function renderSettings(cfg, st) {
  $('#head').textContent = '设置';
  $('#logout').hidden = false;
  const gBtn = $('#guideBtn');
  if (gBtn) {
    gBtn.hidden = false;
    gBtn.onclick = () => openAdminGuide(cfg, st, 0);
  }
  for (const k of Object.keys(secrets)) delete secrets[k];
  const set = cfg.secrets_set || {};
  const v = {};                       // id -> input
  const f = (label, id, value, opts = {}) => { const [w, i] = field(label, { id, value, ...opts }); v[id] = i; return w; };
  const chk = (label, id, on) => { const i = h('input', { type: 'checkbox', checked: !!on }); v[id] = i; return h('label', { class: 'chk' }, i, label); };

  /* 站点与资料 */
  const avatarImg = h('img', { src: '/img/avatar.png?t=' + Date.now(), alt: '' });
  const avatarFile = h('input', { type: 'file', accept: 'image/png,image/jpeg,image/webp', hidden: true });
  avatarFile.addEventListener('change', async () => {
    const file = avatarFile.files[0];
    if (!file) return;
    if (file.size > 2 * 1024 * 1024) return toast('图片文件大小不能超过 2MB', true);
    try { await api('avatar', file); avatarImg.src = '/img/avatar.png?t=' + Date.now(); toast('头像已更新'); }
    catch (e) { toast(e.message, true); }
    avatarFile.value = '';
  });
  const links = h('div', { class: 'list' }, (cfg.profile.links || []).map(linkRow));
  const site = h('section', { class: 'win', 'data-sec': 'site' },
    h('h2', { text: '站点与个人资料' }),
    h('p', { class: 'hint', text: '配置首页、账户页、「此刻」页、日报标题及浏览器标题展示的基础信息。' }),
    h('div', { class: 'grid' },
      f('站点名称', 'site_title', cfg.site.title),
      f('站点域名（显示于名称旁）', 'site_domain', cfg.site.domain, { placeholder: 'example.com' }),
      f('站点简介（用于搜索引擎摘要）', 'site_desc', cfg.site.description, { full: true }),
      f('展示名称', 'p_name', cfg.profile.name, { hint: '用于首页及「此刻」页状态提示中的个人称呼' }),
      f('用户 ID（不含 @）', 'p_handle', cfg.profile.handle),
      f('联系邮箱（可选，留空则不在账户页显示）', 'p_email', cfg.profile.email, { type: 'email' }),
      f('时区', 'tz', cfg.timezone, { placeholder: 'Asia/Shanghai' }),
      h('div', { class: 'full' }, h('label', { text: '站点头像' }),
        h('div', { class: 'avatar' }, avatarImg, h('div', { class: 'row' },
          h('button', { class: 'small', text: '上传头像', onclick: () => avatarFile.click() }),
          st.custom_avatar ? h('button', { class: 'small danger', text: '恢复默认头像', onclick: async () => {
            try { await api('avatar', undefined, 'DELETE'); avatarImg.src = '/img/avatar.png?t=' + Date.now(); toast('已恢复默认头像'); }
            catch (e) { toast(e.message, true); }
          } }) : null, avatarFile)),
        h('div', { class: 'hint', text: '支持 PNG / JPEG / WebP 格式，文件大小不超过 2MB，推荐使用透明背景 PNG。' })),
      h('div', { class: 'full' }, h('label', { text: '账户页社交链接' }), links,
        h('div', { class: 'row', style: 'margin-top:8px' }, h('button', { class: 'small', text: '＋ 添加链接', onclick: () => links.append(linkRow()) }))),
    ));

  /* 网易云 */
  const ne = st.netease || {};
  const neStatus = h('div', { class: 'status' },
    ne.bound ? ['已绑定账号：', h('b', { text: `${ne.nickname || '?'}（${ne.uid || '?'}）` })] : h('span', { class: 'bad', text: '尚未绑定账号' }),
    h('br'),
    `本地快照 ${ne.entries || 0} 项 · 最近成功同步 ${fmtTime(ne.lastOk)} · 本轮更新 ${ne.refreshed || 0} 项、失败 ${ne.failed || 0} 项`,
    ne.note ? [h('br'), h('span', { class: 'bad', text: ne.note })] : null);
  const netease = h('section', { class: 'win', 'data-sec': 'netease' },
    h('h2', { text: '网易云音乐' }),
    h('p', { class: 'hint', text: '访客访问音乐页时仅读取服务端本地快照，不会直接请求网易云接口；同时用于为「正在听」补全封面与曲目链接。' }),
    neStatus,
    h('div', { class: 'grid' },
      f('API 地址（NeteaseCloudMusicApi）', 'ne_api', cfg.netease.api, { placeholder: 'https://…' }),
      f('歌单与收藏刷新间隔（小时）', 'ne_hours', cfg.netease.refresh_hours, { type: 'number', min: 1, max: 168, step: 1,
        hint: '最近播放固定每 1 小时刷新，听歌排行固定每 6 小时刷新' }),
      secretField('重新绑定口令 bind_key（可选）', 'netease.bind_key', set['netease.bind_key'], '已登录管理后台时无需填写；仅用于未登录状态下在首页临时换绑'),
      h('div', {}, h('label', { text: '账号管理' }), h('div', { class: 'row' },
        ne.bound
          ? h('button', { class: 'small danger', text: '解除绑定', onclick: async () => {
              if (!confirm('解除绑定后，音乐页将暂停展示歌单与收藏内容，直至重新扫码绑定。确认解除？')) return;
              try { await api('ne/unbind', {}); toast('已解除网易云账号绑定'); boot(); } catch (e) { toast(e.message, true); }
            } })
          : null,
        h('a', { href: '/#account', text: ne.bound ? '前往换绑（首页 → 账户）' : '前往扫码绑定（首页 → 账户）' }))),
      h('div', { class: 'full' }, chk('记录设备上报的「正在听」曲目（使用上述接口补全封面与链接）', 'mu_on', cfg.music && cfg.music.enabled))));

  /* 番剧 */
  const an = (st.anime && st.anime.sources) || {};
  const srcLine = (name, s, ready) => !ready ? h('span', { class: 'muted', text: `${name}：未配置` })
    : !s ? h('span', { text: `${name}：已配置（尚未同步）` })
    : s.ok ? h('span', { class: 'ok', text: `${name}：正常，共 ${s.count} 部` }) : h('span', { class: 'bad', text: `${name}：同步失败` });
  const anime = h('section', { class: 'win', 'data-sec': 'anime' },
    h('h2', { text: '番剧墙' }),
    h('p', { class: 'hint', text: '同时配置 Bangumi 与 Jellyfin 时将自动按条目合并去重。' }),
    h('div', { class: 'status' }, srcLine('Bangumi', an.bgm, st.anime && st.anime.bgmReady), ' · ',
      srcLine('Jellyfin', an.jellyfin, st.anime && st.anime.jfReady)),
    h('div', { class: 'grid' },
      f('Bangumi 用户名', 'bgm_user', cfg.bangumi.user, { hint: '个人主页地址 bgm.tv/user/ 后的用户名' }),
      secretField('Bangumi Access Token（可选）', 'bangumi.token', set['bangumi.token'], '如需展示私密收藏请填写：next.bgm.tv/demo/access-token'),
      f('Jellyfin 服务地址', 'jf_url', cfg.jellyfin.url, { placeholder: 'http://192.168.1.10:8096' }),
      secretField('Jellyfin API Key', 'jellyfin.key', set['jellyfin.key'], '获取路径：Jellyfin 控制台 → API 密钥'),
      f('Jellyfin 用户名', 'jf_user', cfg.jellyfin.user, { hint: '留空则默认使用首个用户' })));

  /* 服务状态（Uptime Kuma） */
  const upCfg = cfg.uptime || {};
  const upSt = st.uptime || {};
  const upSum = upSt.summary || null;
  const upLine = !upSt.ready ? h('span', { class: 'muted', text: '未配置' })
    : upSt.error ? h('span', { class: 'bad', text: '同步失败：' + upSt.error })
    : upSum ? h('span', { class: upSum.down > 0 ? 'bad' : 'ok', text: `正常，${upSum.up || 0}/${upSum.total || 0} 项在线` })
    : h('span', { text: '已配置（尚未同步）' });
  const uptime = h('section', { class: 'win', 'data-sec': 'uptime' },
    h('h2', { text: '服务状态（Uptime Kuma）' }),
    h('p', { class: 'hint', text: '若与本服务位于同一宿主机或 Docker 网络中，建议填写内网地址（如 http://uptime-kuma:3001），以避免经由外部防火墙拦截。' }),
    h('div', { class: 'status' }, 'Uptime Kuma：', upLine),
    h('div', { class: 'grid' },
      f('Uptime Kuma 服务地址', 'up_url', upCfg.url || '', { placeholder: 'http://uptime-kuma:3001' }),
      f('状态页 Slug', 'up_slug', upCfg.slug || '', { placeholder: 'web', hint: '/status/ 路径后的标识，留空默认使用 web' }),
      f('公开状态页链接（可选）', 'up_pub', upCfg.public_url || '', { placeholder: 'https://state.example.com/status/web', full: true, hint: '填写后前端状态页将展示「打开原状态页」入口按钮' })));

  /* 系统资源 */
  const disks = h('div', { class: 'list' }, (cfg.stats.disks || []).map(diskRow));
  const pcLine = st.pc && st.pc.last
    ? h('span', { class: st.pc.online ? 'ok' : 'bad', text: (st.pc.online ? '在线' : '离线') + ' · 最近上报 ' + fmtTime(st.pc.last) })
    : h('span', { class: 'muted', text: '尚未收到上报数据' });
  const stats = h('section', { class: 'win', 'data-sec': 'stats' },
    h('h2', { text: '系统资源' }),
    h('p', { class: 'hint', text: '配置系统状态页展示的两台主机：个人电脑（由客户端定时上报）与当前运行本服务的宿主机。' }),
    h('div', { class: 'status' }, 'PC 状态：', pcLine),
    h('div', { class: 'grid' },
      f('PC 显示名称', 'pc_name', cfg.stats.pc_name),
      f('服务器显示名称', 'server_name', cfg.stats.server_name),
      f('服务器 ID（URL 参数 host=）', 'server_id', cfg.stats.server_id, { hint: '修改后历史链接中的 host 参数将无法匹配' }),
      f('/proc 挂载路径（只读）', 'host_proc', cfg.stats.host_proc, { readonly: true }),
      h('div', { class: 'full' }, h('label', { text: '监控磁盘列表' }), disks,
        h('div', { class: 'row', style: 'margin-top:8px' }, h('button', { class: 'small', text: '＋ 添加磁盘', onclick: () => disks.append(diskRow()) })))));

  /* 日报、此刻与隐私、健康同步 */
  const act = buildActivitySections(cfg, st, v, f, chk);

  /* 安全 */
  const [fOld, pOld] = field('原密码', { type: 'password', autocomplete: 'current-password' });
  const [fNew, pNew] = field('新密码（不少于 8 位）', { type: 'password', autocomplete: 'new-password' });
  const [fNew2, pNew2] = field('确认新密码', { type: 'password', autocomplete: 'new-password' });
  const security = h('section', { class: 'win', 'data-sec': 'security' },
    h('h2', { text: '管理员密码' }),
    h('p', { class: 'hint', text: '修改密码后，其他设备已登录的管理员会话将全部失效。' }),
    h('div', { class: 'grid' }, fOld, h('div'), fNew, fNew2),
    h('div', { class: 'row', style: 'margin-top:10px' }, h('button', { text: '修改密码', onclick: async () => {
      if (pNew.value !== pNew2.value) return toast('两次输入的新密码不一致', true);
      try { await api('password', { old: pOld.value, new: pNew.value }); toast('管理员密码已更新'); pOld.value = pNew.value = pNew2.value = ''; }
      catch (e) { toast(e.message, true); }
    } })));

  /* 统一保存条 */
  const msg = h('span', { class: 'msg', text: '配置修改后需点击右侧按钮保存生效。' });
  const save = h('button', { class: 'primary', text: '保存配置' });
  save.addEventListener('click', async () => {
    const actBody = act.collect();
    if (!actBody) return;
    const body = {
      config: {
        site: { title: v.site_title.value, domain: v.site_domain.value, description: v.site_desc.value },
        profile: {
          name: v.p_name.value, handle: v.p_handle.value, email: v.p_email.value,
          links: [...links.children].map(r => r._get()),
        },
        timezone: v.tz.value,
        netease: { api: v.ne_api.value, refresh_hours: Number(v.ne_hours.value) || 0 },
        music: { enabled: v.mu_on.checked },
        bangumi: { user: v.bgm_user.value },
        jellyfin: { url: v.jf_url.value, user: v.jf_user.value },
        uptime: { url: v.up_url.value, slug: v.up_slug.value, public_url: v.up_pub.value },
        stats: { pc_name: v.pc_name.value, server_id: v.server_id.value, server_name: v.server_name.value,
          disks: [...disks.children].map(r => r._get()) },
        ...actBody,
      },
      secrets: {}, clear: [],
    };
    for (const [name, s] of Object.entries(secrets)) {
      if (s.clear && s.clear.checked) body.clear.push(name);
      else if (s.input.value.trim()) body.secrets[name] = s.input.value.trim();
    }
    save.disabled = true;
    try {
      const d = await api('config', body);
      toast('配置已保存并立即生效');
      renderSettings(d.config, d.status);
      window.scrollTo(0, 0);
    } catch (e) { toast(e.message, true); msg.textContent = '保存失败：' + e.message; msg.className = 'msg bad'; }
    finally { save.disabled = false; }
  });
  const bar = h('div', { class: 'savebar' }, h('div', { class: 'in' }, msg, save));
  const forms = h('div', {}, site, netease, anime, uptime, stats, ...act.sections);
  const markDirty = () => { msg.textContent = '存在未保存的更改'; msg.className = 'msg gold'; };
  forms.addEventListener('input', markDirty);
  forms.addEventListener('change', markDirty);
  const devBox = h('div', {}, h('p', { class: 'muted', text: '正在加载设备列表…' }));
  app.replaceChildren(devBox, forms, security, bar);
  loadDevices(devBox);
  if (typeof maybeShowAdminGuide === 'function') maybeShowAdminGuide(cfg, st);
}
