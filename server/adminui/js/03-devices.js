'use strict';
/* 设备：配对 / 停用 / 权限；加载设置、启动 */
const SCOPE_LABEL = { activity: '在用什么', music: '正在听', health: '健康数据', battery: '电量', stats: '系统资源', aw: '每日 ActivityWatch' };
const SVGNS = 'http://www.w3.org/2000/svg';

function qrSvg(rows) {
  const n = rows.length, q = 4;
  const svg = document.createElementNS(SVGNS, 'svg');
  svg.setAttribute('viewBox', `0 0 ${n + q * 2} ${n + q * 2}`);
  svg.setAttribute('width', '220'); svg.setAttribute('height', '220');
  svg.setAttribute('shape-rendering', 'crispEdges');
  const bg = document.createElementNS(SVGNS, 'rect');
  bg.setAttribute('width', '100%'); bg.setAttribute('height', '100%'); bg.setAttribute('fill', '#fff');
  let d = '';
  rows.forEach((r, y) => { for (let x = 0; x < r.length; x++) if (r[x] === '1') d += `M${x + q} ${y + q}h1v1h-1z`; });
  const path = document.createElementNS(SVGNS, 'path');
  path.setAttribute('d', d); path.setAttribute('fill', '#000');
  svg.append(bg, path);
  return svg;
}

let devPoll = null;
function renderDevices(box, D) {
  clearInterval(devPoll); devPoll = null;
  const kinds = D.kinds || {};
  const kindSel = (val) => h('select', {}, Object.entries(kinds).map(([k, label]) => {
    const o = h('option', { value: k, text: label }); if (k === val) o.selected = true; return o;
  }));
  const reload = async () => { try { renderDevices(box, await api('devices')); } catch (e) { toast(e.message, true); } };
  const act = (sub, body, okMsg) => async () => {
    try { renderDevices(box, await api('devices/' + sub, body)); if (okMsg) toast(okMsg); } catch (e) { toast(e.message, true); }
  };

  /* 已配对 */
  const list = h('div', { class: 'list' });
  if (!(D.devices || []).length) list.append(h('p', { class: 'muted', text: '暂未配对任何设备。' }));
  for (const d of D.devices || []) {
    const [fName, iName] = field('设备名称', { value: d.name });
    const [fHost, iHost] = field('设备标识（host）', { value: d.host, hint: '时间线按此标识区分设备；修改后历史记录仍保留原标识' });
    const scopes = {};
    const scopeRow = h('div', { class: 'row' }, (D.scopes || []).map(s => {
      const c = h('input', { type: 'checkbox', checked: (d.scopes || []).includes(s) }); scopes[s] = c;
      return h('label', { class: 'chk' }, c, SCOPE_LABEL[s] || s);
    }));
    const bat = d.battery ? ` · 电量 ${d.battery.level}%${d.battery.charging ? '（充电中）' : ''}` : '';
    const status = d.revoked ? h('span', { class: 'bad', text: '已停用' })
      : d.online ? h('span', { class: 'ok', text: '在线' }) : h('span', { class: 'muted', text: '离线' });
    list.append(h('div', { class: 'item', style: 'grid-template-columns:1fr' },
      h('div', { class: 'row' }, h('b', { text: d.name }), h('span', { class: 'muted', text: d.kind_label || d.kind }), status),
      h('div', { class: 'hint', text: `配对时间 ${fmtTime(d.created)} · 最近上报 ${fmtTime(d.last_seen)}${d.last_ip ? '（' + d.last_ip + '）' : ''}${d.app_version ? ' · ' + d.app_version : ''}${bat}` }),
      h('div', { class: 'grid' }, fName, fHost),
      h('div', {}, h('label', { text: '允许上报范围' }), scopeRow),
      h('div', { class: 'row' },
        h('button', { class: 'small', text: '保存', onclick: () => act('update', { id: d.id, name: iName.value, host: iHost.value,
          scopes: Object.keys(scopes).filter(k => scopes[k].checked) }, '设备配置已保存')() }),
        d.revoked
          ? h('button', { class: 'small', text: '恢复启用', onclick: act('restore', { id: d.id }, '设备已恢复启用') })
          : h('button', { class: 'small danger', text: '停用', onclick: () => confirm(`确认停用设备「${d.name}」？其访问令牌将立即失效，后续可随时恢复。`) && act('revoke', { id: d.id }, '设备已停用')() }),
        h('button', { class: 'small danger', text: '删除', onclick: () => confirm(`确认删除设备「${d.name}」？删除后如需继续使用，需重新完成配对。`) && act('delete', { id: d.id }, '设备已删除')() }))));
    // 每个输入框都要即时读：上面的闭包在点击时才取 value
  }

  /* 添加设备 */
  const [fNew, iNew] = field('设备名称（可选，留空则使用设备上报名称）', { placeholder: '例如：书房电脑 / 随身手机' });
  const kSel = kindSel('');
  kSel.prepend((() => { const o = h('option', { value: '', text: '自动识别（由客户端上报）' }); o.selected = true; return o; })());
  const [fBase, iBase] = field('设备连接地址', { value: location.origin,
    hint: '如需在外部网络使用，请填写公网域名（https://…）；仅限局域网使用时填写内网地址即可。' });
  const out = h('div');
  const add = h('button', { class: 'primary', text: '生成配对码', onclick: async () => {
    try {
      const r = await api('devices/pair', { name: iNew.value, kind: kSel.value, base: iBase.value });
      const left = h('span', { class: 'muted' });
      const tick = () => {
        const s = Math.min(600, Math.max(0, Math.round((new Date(r.expires) - Date.now()) / 1000)));   // 浏览器和服务器的钟可能差几秒
        left.textContent = s ? `剩余有效期 ${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}` : '已过期';
        return s;
      };
      tick();
      const linkIn = h('input', { type: 'text', readonly: true, value: r.link });
      out.replaceChildren(h('div', { class: 'once' },
        h('div', { class: 'row' }, '配对码：', h('b', { text: r.code, style: 'font-size:20px;letter-spacing:.1em' }), left,
          h('button', { class: 'small', text: '作废', onclick: act('cancel', { code: r.code }, '配对码已作废') })),
        h('div', { class: 'row', style: 'align-items:flex-start;margin-top:8px' },
          r.qr ? qrSvg(r.qr) : null,
          h('div', { style: 'flex:1;min-width:220px' },
            h('p', { class: 'hint', text: '移动端：打开 Android 客户端使用「扫二维码配对」扫描左侧二维码，或直接点击下方配对链接；桌面端：在托盘程序中粘贴配对链接，或分别填写服务器地址与配对码。' }),
            h('label', { text: '配对链接' }), linkIn,
            h('div', { style: 'margin-top:6px' }, h('a', { href: r.link, text: '▶ 在当前设备打开配对链接（移动端直接访问本页时点击）' })),
            h('div', { class: 'row', style: 'margin-top:6px' }, h('button', { class: 'small', text: '复制链接', onclick: () => {
              linkIn.select(); navigator.clipboard?.writeText(r.link).then(() => toast('配对链接已复制'), () => toast('复制失败，请手动选中链接复制', true));
            } })),
            h('p', { class: 'hint', text: `服务器地址：${r.base}　·　配对码 10 分钟内有效，仅限单次使用。` })))));
      const before = (D.devices || []).length;
      devPoll = setInterval(async () => {
        if (!tick()) { clearInterval(devPoll); return; }
        try {
          const n = await api('devices');
          if ((n.devices || []).length > before) { toast('设备配对成功：' + n.devices[n.devices.length - 1].name); renderDevices(box, n); }
        } catch (e) { /* 下一轮再试 */ }
      }, 3000);
    } catch (e) { toast(e.message, true); }
  } });

  if (typeof adminGuideCtx !== 'undefined') adminGuideCtx.devicesCount = (D.devices || []).length;
  box.replaceChildren(h('section', { class: 'win', 'data-sec': 'devices' },
    h('h2', { text: '设备' }),
    h('p', { class: 'hint', text: '桌面托盘程序与 Android 客户端均在此完成配对。每台设备分配独立访问令牌，停用或删除不会影响其他设备。' }),
    D.apk_ready
      ? h('p', { class: 'hint' }, 'Android 客户端安装包：', h('a', { href: '/app/hongtang-live.apk', text: location.origin + '/app/hongtang-live.apk' }), '（可在移动端浏览器直接下载安装）')
      : h('p', { class: 'hint', text: 'Android 客户端安装包：尚未部署（请将编译后的 APK 放置于 data/downloads/hongtang-live.apk，即可通过 /app/hongtang-live.apk 下载）' }),
    list,
    h('div', { style: 'margin-top:16px' }, h('label', { text: '添加新设备' }),
      h('div', { class: 'grid' }, fNew, h('div', {}, h('label', { text: '设备类型' }), kSel), h('div', { class: 'full' }, fBase)),
      h('div', { class: 'row', style: 'margin-top:8px' }, add, h('button', { class: 'small', text: '刷新列表', onclick: reload })), out),
    (D.pending || []).length ? h('p', { class: 'hint', text: `当前存在 ${D.pending.length} 个未使用的配对码：` + D.pending.map(p => p.code).join('、') }) : null));
}

async function loadDevices(box) {
  try { renderDevices(box, await api('devices')); }
  catch (e) { box.replaceChildren(h('section', { class: 'win' }, h('h2', { text: '设备' }), h('p', { class: 'bad', text: '加载设备列表失败：' + e.message }))); }
}

async function loadSettings() {
  try {
    const d = await api('config');
    renderSettings(d.config, d.status);
  } catch (e) {
    if (e.status === 401) return renderLogin();
    app.replaceChildren(h('p', { class: 'bad', text: '加载配置失败：' + e.message }));
  }
}

async function boot() {
  $('#logout').hidden = true;
  if ($('#guideBtn')) $('#guideBtn').hidden = true;
  if (typeof closeAdminGuide === 'function') closeAdminGuide();
  try {
    const s = await api('state');
    if (s.setup) return renderSetup();
    if (!s.logged) return renderLogin();
    loadSettings();
  } catch (e) {
    app.replaceChildren(h('p', { class: 'bad', text: '无法连接到服务器：' + e.message }));
  }
}

$('#logout').addEventListener('click', async () => {
  try { await api('logout', {}); } catch (e) { /* 无所谓 */ }
  boot();
});
boot();
