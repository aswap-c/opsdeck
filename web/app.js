(function () {
  'use strict';

  /* ============================== 基础工具 ============================== */

  const $ = (sel, root) => (root || document).querySelector(sel);
  const $$ = (sel, root) => Array.from((root || document).querySelectorAll(sel));

  function esc(v) {
    return String(v === null || v === undefined ? '' : v).replace(/[&<>"']/g, function (s) {
      return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[s];
    });
  }

  function pad2(n) { return String(n).padStart(2, '0'); }

  function fmtTime(iso) {
    if (!iso) return '—';
    const d = new Date(iso);
    if (isNaN(d.getTime())) return '—';
    return d.getFullYear() + '-' + pad2(d.getMonth() + 1) + '-' + pad2(d.getDate()) + ' ' + pad2(d.getHours()) + ':' + pad2(d.getMinutes()) + ':' + pad2(d.getSeconds());
  }

  function timeAgo(iso) {
    if (!iso) return '—';
    const t = new Date(iso).getTime();
    if (isNaN(t)) return '—';
    const diff = Date.now() - t;
    if (diff < 0) return fmtTime(iso);
    const s = Math.floor(diff / 1000);
    if (s < 60) return '刚刚';
    const m = Math.floor(s / 60);
    if (m < 60) return m + ' 分钟前';
    const h = Math.floor(m / 60);
    if (h < 24) return h + ' 小时前';
    const d = Math.floor(h / 24);
    if (d < 30) return d + ' 天前';
    return fmtTime(iso);
  }

  function debounce(fn, wait) {
    let timer = null;
    return function () {
      const args = arguments;
      clearTimeout(timer);
      timer = setTimeout(function () { fn.apply(null, args); }, wait);
    };
  }

  function fmtExecDuration(ex) {
    if (!ex || !ex.finished_at) return '—';
    const ms = new Date(ex.finished_at).getTime() - new Date(ex.started_at).getTime();
    if (!isFinite(ms) || ms < 0) return '—';
    if (ms < 1000) return ms + ' ms';
    return (ms / 1000).toFixed(1) + ' s';
  }

  /* ============================== 图标 ============================== */

  function svg(inner) {
    return '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">' + inner + '</svg>';
  }

  function brandSvg(d) {
    return '<svg viewBox="0 0 24 24" fill="currentColor" aria-hidden="true"><path d="' + d + '"/></svg>';
  }

  const I = {
    brandGlyph: svg('<path d="M5 7l5 5-5 5"/><path d="M12 17h7"/>'),
    dashboard: svg('<rect x="3" y="3" width="7" height="9" rx="1.5"/><rect x="14" y="3" width="7" height="5" rx="1.5"/><rect x="14" y="12" width="7" height="9" rx="1.5"/><rect x="3" y="16" width="7" height="5" rx="1.5"/>'),
    server: svg('<rect x="3" y="4" width="18" height="7" rx="2"/><rect x="3" y="13" width="18" height="7" rx="2"/><path d="M7 7.5h.01M7 16.5h.01M11 7.5h6M11 16.5h6"/>'),
    windows: brandSvg('M0,0H11.377V11.372H0ZM12.623,0H24V11.372H12.623ZM0,12.623H11.377V24H0Zm12.623,0H24V24H12.623'),
    centos: brandSvg('M12.076.066L8.883 3.28H3.348v5.434L0 12.01l3.349 3.298v5.39h5.374l3.285 3.236 3.285-3.236h5.43v-5.374L24 12.026l-3.232-3.252V3.321H15.31zm0 .749l2.49 2.506h-1.69v6.441l-.8.805-.81-.815V3.28H9.627zm-8.2 2.991h4.483L6.485 5.692l4.253 4.279v.654H9.94L5.674 6.423l-1.798 1.77zm5.227 0h1.635v5.415l-3.509-3.53zm4.302.043h1.687l1.83 1.842-3.517 3.539zm2.431 0h4.404v4.394l-1.83-1.842-4.241 4.267h-.764v-.69l4.261-4.287zm2.574 3.3l1.83 1.843v1.676h-5.327zm-12.735.013l3.515 3.462H3.876v-1.69zM3.348 9.454v1.697h6.377l.871.858-.782.77H3.35v1.786L.753 12.01zm17.42.068l2.488 2.503-2.533 2.55v-1.796h-6.41l-.75-.754.825-.83h6.38zm-9.502.978l.81.815.186-.188.614-.618v.686h.768l-.825.83.75.754h-.719v.808l-.842-.83-.741.73v-.707h-.7l.781-.77-.188-.186-.682-.672h.788zm-7.39 2.807h5.402l-3.603 3.55-1.798-1.772zm6.154 0h.708v.7l-4.404 4.338 1.852 1.824h-4.31v-4.342l1.798 1.77zm3.348 0h.715l4.317 4.343.186-.187 1.599-1.61v4.316h-4.366l1.853-1.825-.188-.185-4.116-4.054zm1.46 0h5.357v1.798l-1.785 1.796zm-2.83.191l.842.829v6.37h1.691l-2.532 2.495-2.533-2.495h1.79V14.23zm-1.27 1.251v5.42H8.939l-1.852-1.823zm2.64.097l3.552 3.499-1.853 1.825h-1.7z'),
    ubuntu: brandSvg('M17.61.455a3.41 3.41 0 0 0-3.41 3.41 3.41 3.41 0 0 0 3.41 3.41 3.41 3.41 0 0 0 3.41-3.41 3.41 3.41 0 0 0-3.41-3.41zM12.92.8C8.923.777 5.137 2.941 3.148 6.451a4.5 4.5 0 0 1 .26-.007 4.92 4.92 0 0 1 2.585.737A8.316 8.316 0 0 1 12.688 3.6 4.944 4.944 0 0 1 13.723.834 11.008 11.008 0 0 0 12.92.8zm9.226 4.994a4.915 4.915 0 0 1-1.918 2.246 8.36 8.36 0 0 1-.273 8.303 4.89 4.89 0 0 1 1.632 2.54 11.156 11.156 0 0 0 .559-13.089zM3.41 7.932A3.41 3.41 0 0 0 0 11.342a3.41 3.41 0 0 0 3.41 3.409 3.41 3.41 0 0 0 3.41-3.41 3.41 3.41 0 0 0-3.41-3.41zm2.027 7.866a4.908 4.908 0 0 1-2.915.358 11.1 11.1 0 0 0 7.991 6.698 11.234 11.234 0 0 0 2.422.249 4.879 4.879 0 0 1-.999-2.85 8.484 8.484 0 0 1-.836-.136 8.304 8.304 0 0 1-5.663-4.32zm11.405.928a3.41 3.41 0 0 0-3.41 3.41 3.41 3.41 0 0 0 3.41 3.41 3.41 3.41 0 0 0 3.41-3.41 3.41 3.41 0 0 0-3.41-3.41z'),
    linux: svg('<path d="M12 2.6c-2.9 0-5 2.3-5 5.3 0 1.7.6 2.7 1.5 3.8.9 1.1 1 2.2.2 3.6-.6 1-1.9 2.1-1.9 3.5 0 1.1 1.1 1.4 2.2.9 1-.4 2-.7 3-.7s2 .3 3 .7c1.1.5 2.2.2 2.2-.9 0-1.4-1.3-2.5-1.9-3.5-.8-1.4-.7-2.5.2-3.6.9-1.1 1.5-2.1 1.5-3.8 0-3-2.1-5.3-5-5.3z"/><path d="M9.8 8.6h.01M14.2 8.6h.01"/><path d="m10.3 10.6 1.7 2.1 1.7-2.1"/>'),
    terminal: svg('<rect x="2.5" y="4" width="19" height="16" rx="2"/><path d="m7 9 3 3-3 3M13 15h4"/>'),
    desktop: svg('<rect x="2.5" y="4" width="19" height="12.5" rx="2"/><path d="M8 20.5h8M12 16.5v4"/><path d="M7.5 8.5h9"/>'),
    puzzle: svg('<path d="M19.4 13.1a2.2 2.2 0 0 0 1.6-2.1 2.2 2.2 0 0 0-2.2-2.2h-1.4V7a2 2 0 0 0-2-2h-1.8v1.4a2.2 2.2 0 1 1-4.4 0V5H7.4a2 2 0 0 0-2 2v1.8h1.4a2.2 2.2 0 1 1 0 4.4H5.4v1.8a2 2 0 0 0 2 2h1.8v1.4a2.2 2.2 0 1 0 4.4 0V17h1.8a2 2 0 0 0 2-2v-1.9z"/>'),
    power: svg('<path d="M12 3v9"/><path d="M6.3 6.8a8 8 0 1 0 11.4 0"/>'),
    play: svg('<path d="M7 4.5v15l12-7.5z"/>'),
    clock: svg('<circle cx="12" cy="12" r="9"/><path d="M12 7v5l3.2 2"/>'),
    list: svg('<path d="M8 6h13M8 12h13M8 18h13"/><path d="M3.5 6h.01M3.5 12h.01M3.5 18h.01"/>'),
    users: svg('<path d="M16 21v-2a4 4 0 0 0-4-4H6a4 4 0 0 0-4 4v2"/><circle cx="9" cy="7" r="4"/><path d="M22 21v-2a4 4 0 0 0-3-3.87"/><path d="M16 3.13a4 4 0 0 1 0 7.75"/>'),
    plus: svg('<path d="M12 5v14M5 12h14"/>'),
    search: svg('<circle cx="11" cy="11" r="7"/><path d="m20 20-3.3-3.3"/>'),
    edit: svg('<path d="M12 20h9"/><path d="M16.5 3.5a2.12 2.12 0 0 1 3 3L7 19l-4 1 1-4Z"/>'),
    trash: svg('<path d="M3 6h18"/><path d="M8 6V4h8v2"/><path d="M19 6l-1 14H6L5 6"/><path d="M10 11v6M14 11v6"/>'),
    refresh: svg('<path d="M21 12a9 9 0 1 1-2.64-6.36"/><path d="M21 3v6h-6"/>'),
    logout: svg('<path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/><path d="m16 17 5-5-5-5"/><path d="M21 12H9"/>'),
    lock: svg('<rect x="4" y="11" width="16" height="10" rx="2"/><path d="M8 11V7a4 4 0 0 1 8 0v4"/>'),
    key: svg('<circle cx="8" cy="15" r="4"/><path d="m11 12 8-8"/><path d="m15 8 2.5 2.5"/><path d="m18 5 2 2"/>'),
    x: svg('<path d="M6 6l12 12M18 6 6 18"/>'),
    check: svg('<circle cx="12" cy="12" r="9"/><path d="m8.2 12.4 2.6 2.6 5-5.4"/>'),
    alert: svg('<circle cx="12" cy="12" r="9"/><path d="M12 8v5M12 16.5h.01"/>'),
    info: svg('<circle cx="12" cy="12" r="9"/><path d="M12 11v5M12 7.5h.01"/>'),
    activity: svg('<path d="M3 12h4l3 8 4-16 3 8h4"/>'),
    folder: svg('<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/>'),
    folderPlus: svg('<path d="M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z"/><path d="M12 11v5M9.5 13.5h5"/>'),
    file: svg('<path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6"/>'),
    upload: svg('<path d="M12 16V4"/><path d="m7 9 5-5 5 5"/><path d="M4 20h16"/>'),
    download: svg('<path d="M12 4v12"/><path d="m7 11 5 5 5-5"/><path d="M4 20h16"/>'),
    arrowUp: svg('<path d="M12 19V5"/><path d="m5 12 7-7 7 7"/>'),
    arrowDown: svg('<path d="M12 5v14"/><path d="m5 12 7 7 7-7"/>'),
    rocket: svg('<path d="M4.5 16.5c-1.5 1.26-2 5-2 5s3.74-.5 5-2c.71-.84.7-2.13-.09-2.91a2.18 2.18 0 0 0-2.91-.09z"/><path d="m12 15-3-3a22 22 0 0 1 2-3.95A12.88 12.88 0 0 1 22 2c0 2.72-.78 7.5-6 11a22.35 22.35 0 0 1-4 2z"/><path d="M9 12H4s.55-3.03 2-4c1.62-1.08 5 0 5 0"/><path d="M12 15v5s3.03-.55 4-2c1.08-1.62 0-5 0-5"/>'),
    chevronDown: svg('<path d="m6 9 6 6 6-6"/>'),
    route: svg('<circle cx="6" cy="6" r="2"/><circle cx="18" cy="18" r="2"/><path d="M8 6h5a3 3 0 0 1 3 3v4a3 3 0 0 1-3 3h-3"/>'),
    history: svg('<path d="M3 12a9 9 0 1 0 3-6.7"/><path d="M3 4v5h5"/><path d="M12 7v5l3.2 2"/>'),
    settings: svg('<circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06a1.65 1.65 0 0 0 .33-1.82 1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06a1.65 1.65 0 0 0 1.82.33H9a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06a1.65 1.65 0 0 0-.33 1.82V9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/>')
  };

  /* ============================== 状态与常量 ============================== */

  const LS_TOKEN = 'opsdeck_token';
  const LS_USER = 'opsdeck_user';

  const state = {
    token: localStorage.getItem(LS_TOKEN) || '',
    user: null
  };
  try {
    state.user = JSON.parse(localStorage.getItem(LS_USER) || 'null');
  } catch (e) { state.user = null; }

  const HOST_STATUS = { online: '在线', offline: '离线', unknown: '未知' };
  const EXEC_STATUS = { running: '运行中', success: '成功', partial: '部分成功', failed: '失败' };
  const ROLE_LABELS = { admin: '管理员', operator: '操作员', viewer: '只读成员' };

  function canWrite() {
    return !!state.user && (state.user.role === 'admin' || state.user.role === 'operator');
  }
  function isAdmin() { return !!state.user && state.user.role === 'admin'; }

  function hostPill(s) {
    s = s || 'unknown';
    return '<span class="pill ' + esc(s) + '">' + esc(HOST_STATUS[s] || s) + '</span>';
  }
  function execPill(s) {
    return '<span class="pill ' + esc(s) + '">' + esc(EXEC_STATUS[s] || s) + '</span>';
  }
  function emptyState(icon, title, sub) {
    return '<div class="empty">' + (I[icon] || I.info) + '<div class="empty-title">' + esc(title) + '</div>' + (sub ? '<div class="empty-sub">' + esc(sub) + '</div>' : '') + '</div>';
  }

  /* ============================== 弹层与提示 ============================== */

  function toast(message, type) {
    type = type || 'success';
    let wrap = $('.toast-wrap');
    if (!wrap) {
      wrap = document.createElement('div');
      wrap.className = 'toast-wrap';
      document.body.appendChild(wrap);
    }
    const el = document.createElement('div');
    el.className = 'toast ' + type;
    const icon = type === 'error' ? I.alert : type === 'warning' ? I.alert : type === 'info' ? I.info : I.check;
    el.innerHTML = '<span class="toast-icon">' + icon + '</span><span>' + esc(message) + '</span>';
    wrap.appendChild(el);
    const textLen = String(message || '').length;
    const ttl = type === 'error' ? Math.max(4500, Math.min(15000, textLen * 80)) : (type === 'warning' ? 6000 : 2800);
    setTimeout(function () {
      el.classList.add('out');
      setTimeout(function () { el.remove(); }, 220);
    }, ttl);
  }

  function openModal(opts) {
    const title = opts.title || '';
    const body = opts.body || '';
    const okText = opts.okText || '确定';
    const cancelText = opts.cancelText || '取消';
    const wide = !!opts.wide;
    const danger = !!opts.danger;
    const hideOk = !!opts.hideOk;
    const onOk = opts.onOk || null;
    const onClose = opts.onClose || null;
    const footExtra = opts.footExtra || '';
    const xwide = !!opts.xwide;

    const wrap = document.createElement('div');
    wrap.className = 'modal-backdrop';
    wrap.innerHTML =
      '<div class="modal' + (wide ? ' wide' : '') + (xwide ? ' xwide' : '') + '" role="dialog" aria-modal="true">' +
        '<div class="modal-head"><h3>' + esc(title) + '</h3><button type="button" class="icon-btn" data-modal-close title="关闭">' + I.x + '</button></div>' +
        '<div class="modal-body">' + body + '</div>' +
        '<div class="modal-foot">' +
          (footExtra ? '<div class="modal-foot-extra">' + footExtra + '</div>' : '') +
          '<div class="modal-foot-actions">' +
            '<button type="button" class="btn ghost" data-modal-close>' + esc(cancelText) + '</button>' +
            (hideOk ? '' : '<button type="button" class="btn ' + (danger ? 'danger' : 'primary') + '" data-modal-ok>' + esc(okText) + '</button>') +
          '</div>' +
        '</div>' +
      '</div>';
    document.body.appendChild(wrap);
    document.body.classList.add('modal-open');

    let closed = false;
    function onKey(e) {
      if (e.key === 'Escape') { e.preventDefault(); close(); }
    }
    function close() {
      if (closed) return;
      closed = true;
      wrap.remove();
      document.removeEventListener('keydown', onKey);
      if (!$('.modal-backdrop')) document.body.classList.remove('modal-open');
      if (onClose) onClose();
    }
    document.addEventListener('keydown', onKey);

    wrap.addEventListener('mousedown', function (e) { if (e.target === wrap) close(); });
    wrap.querySelectorAll('[data-modal-close]').forEach(function (b) { b.addEventListener('click', close); });

    const okBtn = wrap.querySelector('[data-modal-ok]');
    async function submit() {
      if (!onOk) { close(); return; }
      if (okBtn && okBtn.disabled) return;
      const original = okBtn ? okBtn.textContent : '';
      if (okBtn) {
        okBtn.disabled = true;
        okBtn.innerHTML = '<span class="spinner sm"></span>处理中…';
      }
      try {
        const ret = await onOk();
        if (ret === false) {
          if (okBtn) { okBtn.disabled = false; okBtn.textContent = original; }
          return;
        }
        close();
      } catch (err) {
        toast((err && err.message) || '操作失败', 'error');
        if (okBtn && !closed) { okBtn.disabled = false; okBtn.textContent = original; }
      }
    }
    if (okBtn) okBtn.addEventListener('click', submit);

    wrap.addEventListener('keydown', function (e) {
      // 忽略输入法候选确认产生的回车；普通回车不再提交弹窗，避免编辑中途误触校验提示。
      if (e.key !== 'Enter' || e.isComposing || e.keyCode === 229) return;
      if (e.metaKey || e.ctrlKey) {
        e.preventDefault();
        submit();
      }
    });
    wrap.addEventListener('submit', function (e) { e.preventDefault(); });

    setTimeout(function () {
      const first = wrap.querySelector('.modal-body input:not([disabled]):not([type=checkbox]), .modal-body select, .modal-body textarea');
      if (first) first.focus();
    }, 30);

    return { close: close, el: wrap };
  }

  function confirmDialog(opts) {
    return new Promise(function (resolve) {
      let confirmed = false;
      openModal({
        title: opts.title || '确认操作',
        body: '<div class="confirm-text">' + esc(opts.message || '') + '</div>',
        okText: opts.okText || '确认',
        danger: opts.danger !== false,
        onOk: async function () { confirmed = true; },
        onClose: function () { resolve(confirmed); }
      });
    });
  }

  function openPasswordModal() {
    const body =
      '<form id="password-form" class="form-grid" autocomplete="off">' +
        '<div class="field full"><label class="required">原密码</label><input class="input" type="password" name="old_password" autocomplete="current-password"></div>' +
        '<div class="field"><label class="required">新密码</label><input class="input" type="password" name="new_password" autocomplete="new-password"><div class="hint">至少 6 位</div></div>' +
        '<div class="field"><label class="required">确认新密码</label><input class="input" type="password" name="confirm_password" autocomplete="new-password"></div>' +
      '</form>';
    openModal({
      title: '修改密码',
      body: body,
      okText: '确认修改',
      onOk: async function () {
        const form = $('#password-form');
        const fd = new FormData(form);
        const oldPassword = String(fd.get('old_password') || '');
        const newPassword = String(fd.get('new_password') || '');
        const confirm = String(fd.get('confirm_password') || '');
        if (!oldPassword || !newPassword) { toast('请填写原密码和新密码', 'error'); return false; }
        if (newPassword.length < 6) { toast('新密码长度至少为 6 位', 'error'); return false; }
        if (newPassword !== confirm) { toast('两次输入的新密码不一致', 'error'); return false; }
        await api('/auth/password', { method: 'POST', body: { old_password: oldPassword, new_password: newPassword } });
        toast('密码修改成功');
      }
    });
  }

  /* ============================== API 与认证 ============================== */

  async function api(path, options) {
    options = options || {};
    const headers = Object.assign({}, options.headers || {});
    if (options.body !== undefined) headers['Content-Type'] = 'application/json';
    if (state.token) headers['Authorization'] = 'Bearer ' + state.token;

    let res;
    try {
      res = await fetch('/api' + path, {
        method: options.method || 'GET',
        headers: headers,
        body: options.body !== undefined ? JSON.stringify(options.body) : undefined
      });
    } catch (e) {
      throw new Error('网络请求失败，请确认服务已启动');
    }

    let data = {};
    const text = await res.text();
    if (text) {
      try { data = JSON.parse(text); } catch (e) { data = {}; }
    }

    if (res.status === 401 && path !== '/auth/login') {
      logout(false);
      toast((data && data.error) || '登录已过期，请重新登录', 'error');
      const err = new Error((data && data.error) || '未登录');
      err.silent = true;
      throw err;
    }
    if (!res.ok) {
      throw new Error((data && data.error) || ('请求失败（HTTP ' + res.status + '）'));
    }
    return data;
  }

  function saveAuth() {
    localStorage.setItem(LS_TOKEN, state.token);
    localStorage.setItem(LS_USER, JSON.stringify(state.user));
  }
  function clearAuth() {
    state.token = '';
    state.user = null;
    localStorage.removeItem(LS_TOKEN);
    localStorage.removeItem(LS_USER);
  }

  function logout(showTip) {
    cleanupPage();
    disposeRealtimeSessions();
    clearAuth();
    pluginNavPlugins = [];
    renderLogin();
    if (showTip) toast('已退出登录', 'info');
  }

  /* ============================== 登录与外壳 ============================== */

  function renderLogin() {
    cleanupPage();
    document.title = '登录 · OpsDeck 运维平台';
    $('#app').innerHTML =
      '<div class="login-page">' +
        '<div class="login-card">' +
          '<div class="login-brand"><div class="brand-mark">' + I.brandGlyph + '</div><div><div class="brand-name login-brand-name">OpsDeck</div><div class="brand-sub login-brand-sub">运维管理平台</div></div></div>' +
          '<h1>欢迎回来</h1>' +
          '<p class="sub">登录后管理主机资产、批量执行与定时任务</p>' +
          '<div class="login-error" id="login-error"></div>' +
          '<form id="login-form" autocomplete="off">' +
            '<div class="field"><label class="required" for="login-username">用户名</label><input class="input" id="login-username" name="username" placeholder="请输入用户名" autocomplete="username" required></div>' +
            '<div class="field"><label class="required" for="login-password">密码</label><input class="input" id="login-password" name="password" type="password" placeholder="请输入密码" autocomplete="current-password" required></div>' +
            '<button class="btn primary login-submit" type="submit" id="login-btn">登录</button>' +
          '</form>' +
          '<div class="login-foot">OpsDeck · 轻量级运维管理平台</div>' +
        '</div>' +
      '</div>';

    const form = $('#login-form');
    form.addEventListener('submit', async function (e) {
      e.preventDefault();
      const errEl = $('#login-error');
      errEl.style.display = 'none';
      const username = $('#login-username').value.trim();
      const password = $('#login-password').value;
      if (!username || !password) {
        errEl.textContent = '请输入用户名和密码';
        errEl.style.display = 'block';
        return;
      }
      const btn = $('#login-btn');
      btn.disabled = true;
      btn.textContent = '登录中…';
      try {
        const res = await api('/auth/login', { method: 'POST', body: { username: username, password: password } });
        state.token = res.token;
        state.user = res.user;
        saveAuth();
        if (!location.hash || location.hash === '#/login') location.hash = '#/dashboard';
        await loadPluginNavPlugins();
        renderShell();
        await onHash();
      } catch (err) {
        errEl.textContent = (err && err.message) || '登录失败';
        errEl.style.display = 'block';
        btn.disabled = false;
        btn.textContent = '登录';
      }
    });
    setTimeout(function () { const el = $('#login-username'); if (el) el.focus(); }, 0);
  }

  const NAV_GROUPS = [
    { label: '总览', items: [{ key: 'dashboard', label: '工作台', icon: 'dashboard' }] },
    { label: '资源', items: [
      { key: 'hosts', label: '主机资产', icon: 'server' },
      { key: 'accounts', label: '资产账号', icon: 'key' },
      { key: 'jumproutes', label: '跳板路由', icon: 'route' },
      { key: 'terminal', label: 'Web 终端', icon: 'terminal', writeOnly: true },
      { key: 'rdp', label: 'RDP 桌面', icon: 'desktop', writeOnly: true }
    ] },
    { label: '自动化', items: [
      { key: 'deploy', label: '一键部署', icon: 'rocket' },
      { key: 'exec', label: '批量执行', icon: 'play' },
      { key: 'cron', label: '定时任务', icon: 'clock' }
    ] },
    { label: '系统', items: [
      { key: 'plugins', label: '插件中心', icon: 'puzzle' },
      { key: 'records', label: '操作记录', icon: 'history' },
      { key: 'audits', label: '审计日志', icon: 'list' },
      { key: 'permissions', label: '权限管理', icon: 'lock', adminOnly: true },
      { key: 'users', label: '用户管理', icon: 'users', adminOnly: true },
      { key: 'settings', label: '系统设置', icon: 'settings', adminOnly: true }
    ] }
  ];

  let pluginNavPlugins = [];

  function pluginPagePath(plugin) {
    return 'plugin/' + plugin.key;
  }

  function pluginPageTitle(plugin) {
    return (plugin.ui && plugin.ui.title) || plugin.name;
  }

  function canUsePlugin(plugin) {
    if (!plugin || !plugin.enabled) return false;
    // 本地插件仅管理员可运行，非管理员不显示其功能页入口。
    if (plugin.type === 'local' && !isAdmin()) return false;
    return true;
  }

  function buildNavHtml() {
    const groups = NAV_GROUPS.map(function (group) {
      return { label: group.label, items: group.items.slice() };
    });
    const pluginGroups = pluginNavPlugins.filter(canUsePlugin).map(function (p) {
      const directoryLabel = p.name || pluginPageTitle(p) || p.key;
      let pageLabel = pluginPageTitle(p);
      if (!pageLabel || pageLabel === directoryLabel) pageLabel = '管理页面';
      return {
        label: directoryLabel,
        items: [{
          key: 'plugin:' + p.key,
          label: pageLabel,
          icon: (p.ui && p.ui.icon) || p.icon || 'puzzle',
          href: '#/' + pluginPagePath(p)
        }]
      };
    });
    const systemIndex = groups.findIndex(function (group) { return group.label === '系统'; });
    groups.splice(systemIndex < 0 ? groups.length : systemIndex, 0, ...pluginGroups);
    return groups.map(function (group) {
      const items = group.items.filter(function (it) {
        if (it.adminOnly && !isAdmin()) return false;
        if (it.writeOnly && !canWrite()) return false;
        return true;
      });
      if (!items.length) return '';
      return '<div class="nav-group"><div class="nav-label">' + esc(group.label) + '</div>' +
        items.map(function (it) {
          const badge = (it.key === 'terminal' || it.key === 'rdp')
            ? '<span class="nav-session-badge" data-nav-badge="' + it.key + '" hidden></span>'
            : '';
          const icon = I[it.icon] || I.puzzle;
          return '<a class="nav-item" data-nav="' + esc(it.key) + '" href="' + esc(it.href || ('#/' + it.key)) + '">' + icon + '<span>' + esc(it.label) + '</span>' + badge + '</a>';
        }).join('') + '</div>';
    }).join('');
  }

  function getPluginPageDefs() {
    const defs = {};
    pluginNavPlugins.filter(canUsePlugin).forEach(function (p) {
      const path = pluginPagePath(p);
      defs[path] = {
        title: pluginPageTitle(p),
        sub: p.description || '插件提供管理功能',
        nav: 'plugin:' + p.key,
        pluginKey: p.key,
        plugin: p,
        render: function (root, params) { return renderPluginPage(root, p); }
      };
    });
    return defs;
  }

  async function loadPluginNavPlugins() {
    try {
      const res = await api('/plugins');
      pluginNavPlugins = (res.items || []).filter(canUsePlugin);
    } catch (err) {
      pluginNavPlugins = [];
    }
  }

  function refreshPluginNavDom() {
    const nav = $('#shell .nav');
    if (!nav) return;
    nav.innerHTML = buildNavHtml();
    const parsed = parseHash();
    const page = PAGES[parsed.path] || getPluginPageDefs()[parsed.path];
    if (page) {
      $$('.nav-item').forEach(function (a) { a.classList.toggle('active', a.dataset.nav === page.nav); });
    }
    updateNavSessionBadges();
  }

  function renderShell() {
    const u = state.user;
    const displayName = u.display_name || u.username;
    const initial = String(displayName).trim().charAt(0).toUpperCase() || 'U';
    const navHtml = buildNavHtml();

    $('#app').innerHTML =
      '<div class="shell" id="shell">' +
        '<aside class="sidebar">' +
          '<div class="brand"><div class="brand-mark">' + I.brandGlyph + '</div><div><div class="brand-name">OpsDeck</div><div class="brand-sub">运维管理平台</div></div></div>' +
          '<nav class="nav">' + navHtml + '</nav>' +
          '<div class="sidebar-foot">' +
            '<div class="avatar">' + esc(initial) + '</div>' +
            '<div class="who"><div class="who-name">' + esc(displayName) + '</div><div class="who-role">' + esc(ROLE_LABELS[u.role] || u.role) + '</div></div>' +
            '<button class="icon-btn sidebar-icon" id="btn-logout" title="退出登录">' + I.logout + '</button>' +
          '</div>' +
        '</aside>' +
        '<div class="main">' +
          '<header class="topbar">' +
            '<div class="topbar-title"><h1 id="page-title"></h1><p id="page-sub"></p></div>' +
            '<div class="topbar-actions">' +
              '<button class="btn ghost sm" id="btn-password">' + I.lock + '修改密码</button>' +
              '<button class="btn ghost sm" id="btn-refresh">' + I.refresh + '刷新</button>' +
            '</div>' +
          '</header>' +
          '<main class="content" id="content"></main>' +
        '</div>' +
      '</div>';

    $('#btn-logout').addEventListener('click', function () { logout(true); });
    $('#btn-password').addEventListener('click', openPasswordModal);
    $('#btn-refresh').addEventListener('click', function () { refreshContent(); });
    updateNavSessionBadges();
  }

  /* ============================== 路由 ============================== */

  let pageCleanup = null;
  let currentPage = '';

  function parseHash() {
    const raw = (location.hash || '#/dashboard').replace(/^#\/?/, '');
    const idx = raw.indexOf('?');
    const path = (idx >= 0 ? raw.slice(0, idx) : raw).replace(/\/+$/, '') || 'dashboard';
    const params = new URLSearchParams(idx >= 0 ? raw.slice(idx + 1) : '');
    return { path: path, params: params };
  }

  function cleanupPage() {
    if (pageCleanup) {
      try { pageCleanup(); } catch (e) { /* ignore */ }
      pageCleanup = null;
    }
    // 切换界面只关闭挂在页面上的文件传输弹窗，终端与 RDP 连接继续在后台保持。
    if (currentPage === 'terminal' && typeof closeSftpModal === 'function') {
      try { closeSftpModal(); } catch (e) { /* ignore */ }
    }
    if (currentPage === 'rdp' && typeof closeRdpFilesModal === 'function') {
      try { closeRdpFilesModal(); } catch (e) { /* ignore */ }
    }
    if (typeof stopExecPoll === 'function') stopExecPoll();
    if (typeof stopDeployPoll === 'function') stopDeployPoll();
  }

  // 仅在退出登录 / 会话失效时调用，关闭全部终端与远程桌面连接。
  function disposeRealtimeSessions() {
    if (typeof disposeTerminal === 'function') {
      try { disposeTerminal(); } catch (e) { /* ignore */ }
    }
    if (typeof disposeRdp === 'function') {
      try { disposeRdp('退出登录'); } catch (e) { /* ignore */ }
    }
  }

  async function refreshContent() {
    await onHash();
  }

  async function onHash() {
    if (!state.token || !state.user) return;
    const parsed = parseHash();
    const path = parsed.path;
    const page = PAGES[path] || getPluginPageDefs()[path];
    if (!page) {
      location.hash = '#/dashboard';
      return;
    }
    if (page.adminOnly && !isAdmin()) {
      toast('仅管理员可访问该页面', 'error');
      location.hash = '#/dashboard';
      return;
    }
    if (page.writeOnly && !canWrite()) {
      toast('只读角色无法使用该功能', 'error');
      location.hash = '#/dashboard';
      return;
    }

    cleanupPage();
    currentPage = path;
    $$('.nav-item').forEach(function (a) { a.classList.toggle('active', a.dataset.nav === page.nav); });
    const titleEl = $('#page-title');
    const subEl = $('#page-sub');
    if (titleEl) titleEl.textContent = page.title;
    if (subEl) subEl.textContent = page.sub;
    document.title = page.title + ' · OpsDeck 运维平台';

    const content = $('#content');
    if (!content) return;
    content.scrollTop = 0;
    content.innerHTML = '<div class="loading"><span class="spinner"></span>加载中…</div>';
    try {
      await page.render(content, parsed.params);
    } catch (err) {
      if (err && err.silent) return;
      content.innerHTML = emptyState('alert', '页面加载失败', (err && err.message) || '未知错误');
    }
  }

  /* ============================== 页面：工作台 ============================== */

  async function renderDashboard(root) {
    const d = await api('/dashboard/summary');
    const onlineRate = d.host_total ? Math.round((d.host_online / d.host_total) * 100) : 0;

    const groupsHtml = d.groups.length ? d.groups.map(function (g) {
      const pct = g.total ? Math.round((g.online / g.total) * 100) : 0;
      return '<div class="bar-item">' +
        '<div class="bar-top"><span class="bar-name">' + esc(g.name || '未分组') + '</span><span class="bar-val">' + g.online + ' / ' + g.total + ' 在线</span></div>' +
        '<div class="bar-track"><span style="width:' + pct + '%"></span></div>' +
      '</div>';
    }).join('') : emptyState('server', '还没有主机资产', '前往「主机资产」添加第一台主机');

    const auditsHtml = d.recent_audits.length ? d.recent_audits.map(function (a) {
      return '<div class="audit-mini-row">' +
        '<span class="audit-dot"></span>' +
        '<div class="audit-main">' +
          '<div class="audit-line"><strong>' + esc(a.username || '系统') + '</strong> ' + esc(a.action) + ' <span class="muted">' + esc(a.target || '') + '</span></div>' +
          '<div class="audit-time">' + esc(timeAgo(a.created_at)) + '</div>' +
        '</div>' +
      '</div>';
    }).join('') : emptyState('list', '暂无操作记录', '');

    const execsHtml = d.recent_executions.length
      ? '<div class="table-wrap"><table>' +
          '<thead><tr><th>#</th><th>命令</th><th>状态</th><th>主机结果</th><th>操作人</th><th>时间</th><th class="right">操作</th></tr></thead>' +
          '<tbody>' + d.recent_executions.map(function (ex) {
            return '<tr>' +
              '<td class="mono">' + ex.id + '</td>' +
              '<td><div class="cmd-cell mono" title="' + esc(ex.command) + '">' + esc(ex.command) + '</div></td>' +
              '<td>' + execPill(ex.status) + '</td>' +
              '<td class="nowrap">' + (ex.total ? '<span class="ok-text">' + ex.success_count + '</span> / ' + ex.total : '—') + '</td>' +
              '<td>' + esc(ex.operator || '—') + '</td>' +
              '<td class="muted nowrap">' + esc(timeAgo(ex.created_at)) + '</td>' +
              '<td class="right"><a class="link" href="#/exec?exec=' + ex.id + '">查看</a></td>' +
            '</tr>';
          }).join('') + '</tbody>' +
        '</table></div>'
      : emptyState('play', '还没有执行记录', '前往「批量执行」执行第一条命令');

    root.innerHTML =
      '<div class="stat-grid">' +
        '<div class="stat-card"><div class="stat-top"><span class="stat-label">主机资产</span><span class="stat-icon indigo">' + I.server + '</span></div><div class="stat-value">' + d.host_total + '</div><div class="stat-sub">在线 ' + d.host_online + ' · 离线 ' + d.host_offline + ' · 未知 ' + d.host_unknown + '</div></div>' +
        '<div class="stat-card"><div class="stat-top"><span class="stat-label">在线率</span><span class="stat-icon green">' + I.activity + '</span></div><div class="stat-value">' + onlineRate + '%</div><div class="stat-sub">当前在线 ' + d.host_online + ' 台主机</div></div>' +
        '<div class="stat-card"><div class="stat-top"><span class="stat-label">今日执行</span><span class="stat-icon violet">' + I.play + '</span></div><div class="stat-value">' + d.exec_today + '</div><div class="stat-sub">累计 ' + d.exec_total + ' 次' + (d.exec_running ? ' · ' + d.exec_running + ' 个运行中' : '') + '</div></div>' +
        '<div class="stat-card"><div class="stat-top"><span class="stat-label">启用定时任务</span><span class="stat-icon amber">' + I.clock + '</span></div><div class="stat-value">' + d.cron_enabled + '</div><div class="stat-sub">共 ' + d.cron_total + ' 个任务</div></div>' +
      '</div>' +
      '<div class="grid-2">' +
        '<section class="card"><div class="card-head"><h3>主机分组</h3><span class="muted">' + d.groups.length + ' 个分组</span></div><div class="card-body">' + groupsHtml + '</div></section>' +
        '<section class="card"><div class="card-head"><h3>最近操作</h3><a class="link" href="#/audits">全部</a></div><div class="card-body">' + auditsHtml + '</div></section>' +
      '</div>' +
      '<section class="card" style="margin-top:18px"><div class="card-head"><h3>最近执行</h3><a class="link" href="#/exec">查看全部</a></div>' + execsHtml + '</section>';
  }

  /* ============================== 页面：跳板路由 ============================== */

  let jumpRouteCache = { routes: [], hosts: [], groups: [] };

  function jumpRouteTargetLabel(r) {
    if (r.target_type === 'host') {
      const h = (jumpRouteCache.hosts || []).find(function (x) { return String(x.id) === String(r.target_value); });
      return '<span class="tag tag-indigo">主机</span> ' + (h ? esc(h.name) + ' <span class="mono muted">' + esc(h.ip) + '</span>' : '<span class="muted">主机 #' + esc(r.target_value) + '（已删除）</span>');
    }
    if (r.target_type === 'group') {
      return '<span class="tag tag-green">分组</span> ' + esc(r.target_value) + ' <span class="muted">（含子分组）</span>';
    }
    return '<span class="tag tag-plain">网段</span> <span class="mono">' + esc(r.target_value) + '</span>';
  }

  function jumpHostOptionLabel(h) {
    return esc(h.name) + ' · ' + esc(h.ip) + (h.group_name ? '（' + esc(h.group_name) + '）' : '');
  }

  async function renderJumpRoutes(root) {
    const results = await Promise.all([api('/jump-routes'), api('/hosts'), api('/groups')]);
    jumpRouteCache = {
      routes: results[0].items || [],
      hosts: results[1].items || [],
      groups: results[2].items || []
    };
    const routes = jumpRouteCache.routes;
    const writable = canWrite();
    const flatGroups = flattenGroups(jumpRouteCache.groups);

    const tableHtml = routes.length
      ? '<div class="table-wrap"><table>' +
          '<thead><tr><th>路由</th><th>目标</th><th>跳板机</th><th>启用</th><th>备注</th><th class="right">操作</th></tr></thead>' +
          '<tbody>' + routes.map(function (r) {
            const jh = (jumpRouteCache.hosts || []).find(function (x) { return String(x.id) === String(r.jump_host_id); });
            return '<tr>' +
              '<td><div class="cell-strong">' + esc(r.name) + '</div></td>' +
              '<td>' + jumpRouteTargetLabel(r) + '</td>' +
              '<td>' + (jh ? '<span class="cell-strong">' + esc(jh.name) + '</span> <span class="mono muted">' + esc(jh.ip) + '</span>' : '<span class="tag tag-red">跳板机已删除</span>') + '</td>' +
              '<td><button class="switch' + (r.enabled ? ' on' : '') + '" data-toggle-jump-route="' + r.id + '"' + (writable ? '' : ' disabled') + ' title="' + (r.enabled ? '点击停用' : '点击启用') + '"></button></td>' +
              '<td><div class="detail-cell">' + (r.remark ? esc(r.remark) : '<span class="muted">—</span>') + '</div></td>' +
              '<td class="right nowrap"><div class="row-actions">' +
                (writable ? '<button class="icon-btn" data-edit-jump-route="' + r.id + '" title="编辑">' + I.edit + '</button>' : '') +
                (writable ? '<button class="icon-btn danger" data-del-jump-route="' + r.id + '" title="删除">' + I.trash + '</button>' : '') +
              '</div></td>' +
            '</tr>';
          }).join('') + '</tbody>' +
        '</table></div>'
      : emptyState('route', '还没有跳板路由', '点击右上角「新增路由」，按主机、分组或网段指定 SSH 跳板机');

    root.innerHTML =
      '<div class="toolbar">' +
        '<span class="muted">共 ' + routes.length + ' 条路由，启用 ' + routes.filter(function (r) { return r.enabled; }).length + ' 条</span>' +
        '<div class="spacer"></div>' +
        (writable ? '<button class="btn primary" id="btn-add-jump-route">' + I.plus + '新增路由</button>' : '<span class="readonly-hint">只读角色，仅可查看</span>') +
      '</div>' +
      '<div class="card">' + tableHtml +
        '<div class="card-foot-note">匹配优先级：主机路由 &gt; 分组路由（子分组优先，并继承父分组路由）&gt; 网段路由（最长前缀优先）。跳板机本身也按路由匹配，因此可形成多级跳板（最多 5 级）。</div>' +
      '</div>';

    const addBtn = $('#btn-add-jump-route');
    if (addBtn) addBtn.addEventListener('click', function () { openJumpRouteModal(null, flatGroups); });

    const card = root.querySelector('.card');
    if (card) {
      card.addEventListener('click', async function (e) {
        const toggle = e.target.closest('[data-toggle-jump-route]');
        if (toggle) {
          const id = Number(toggle.dataset.toggleJumpRoute);
          const route = jumpRouteCache.routes.find(function (r) { return r.id === id; });
          if (!route) return;
          try {
            await api('/jump-routes/' + id, { method: 'PUT', body: { enabled: !route.enabled } });
            toast(!route.enabled ? '路由已启用' : '路由已停用');
            refreshContent();
          } catch (err) { toast(err.message, 'error'); }
          return;
        }
        const edit = e.target.closest('[data-edit-jump-route]');
        if (edit) {
          const route = jumpRouteCache.routes.find(function (r) { return r.id === Number(edit.dataset.editJumpRoute); });
          if (route) openJumpRouteModal(route, flatGroups);
          return;
        }
        const del = e.target.closest('[data-del-jump-route]');
        if (del) {
          const id = Number(del.dataset.delJumpRoute);
          const route = jumpRouteCache.routes.find(function (r) { return r.id === id; });
          if (!route) return;
          const ok = await confirmDialog({ title: '删除跳板路由', message: '确定删除跳板路由「' + route.name + '」吗？命中该路由的主机将按剩余路由或直连方式连接。' });
          if (!ok) return;
          try {
            await api('/jump-routes/' + id, { method: 'DELETE' });
            toast('跳板路由已删除');
            refreshContent();
          } catch (err) { toast(err.message, 'error'); }
        }
      });
    }
  }

  function openJumpRouteModal(route, flatGroups) {
    const isEdit = !!route;
    const hosts = jumpRouteCache.hosts || [];
    const groups = flatGroups || flattenGroups(jumpRouteCache.groups || []);
    const targetType = route ? route.target_type : 'host';
    const selectedHost = route && route.target_type === 'host' ? String(route.target_value) : '';
    const selectedGroup = route && route.target_type === 'group' ? route.target_value : '';
    const cidrValue = route && route.target_type === 'cidr' ? route.target_value : '';
    const jumpOpts = '<option value="0">请选择跳板机</option>' + hosts.map(function (h) {
      const sel = route && Number(route.jump_host_id) === h.id ? ' selected' : '';
      return '<option value="' + h.id + '"' + sel + '>' + jumpHostOptionLabel(h) + '</option>';
    }).join('');
    const body =
      '<form id="jump-route-form" class="form-grid" autocomplete="off">' +
        '<div class="field"><label class="required">路由名称</label><input class="input" name="name" maxlength="128" value="' + esc(route ? route.name : '') + '" placeholder="例如：内网生产 via 堡垒机"></div>' +
        '<div class="field"><label class="required">目标类型</label><select class="input" name="target_type">' +
          '<option value="host"' + (targetType === 'host' ? ' selected' : '') + '>按主机</option>' +
          '<option value="group"' + (targetType === 'group' ? ' selected' : '') + '>按分组（含子分组）</option>' +
          '<option value="cidr"' + (targetType === 'cidr' ? ' selected' : '') + '>按 IP 网段</option>' +
        '</select></div>' +
        '<div class="field full" id="jump-route-target-host"' + (targetType === 'host' ? '' : ' style="display:none"') + '><label class="required">目标主机</label><select class="input" name="target_host"><option value="">请选择目标主机</option>' +
          hosts.map(function (h) { return '<option value="' + h.id + '"' + (String(h.id) === selectedHost ? ' selected' : '') + '>' + jumpHostOptionLabel(h) + '</option>'; }).join('') +
        '</select></div>' +
        '<div class="field full" id="jump-route-target-group"' + (targetType === 'group' ? '' : ' style="display:none"') + '><label class="required">目标分组</label><select class="input" name="target_group"><option value="">请选择目标分组</option>' +
          groups.map(function (g) { return '<option value="' + esc(g.name) + '"' + (g.name === selectedGroup ? ' selected' : '') + '>' + esc(groupOptionLabel(g)) + '</option>'; }).join('') +
        '</select><div class="hint">该分组及其所有子分组下的主机都会命中此路由（子分组若有自己的路由则优先）。</div></div>' +
        '<div class="field full" id="jump-route-target-cidr"' + (targetType === 'cidr' ? '' : ' style="display:none"') + '><label class="required">目标网段</label><input class="input mono" name="target_cidr" maxlength="64" value="' + esc(cidrValue) + '" placeholder="例如 10.0.0.0/24 或单个 IP 10.0.0.8"><div class="hint">按主机 IP 匹配，支持 CIDR 网段或单个 IP；多个网段命中时前缀更长（更具体）的优先。</div></div>' +
        '<div class="field full"><label class="required">跳板机</label><select class="input" name="jump_host_id">' + jumpOpts + '</select><div class="hint">跳板机本身也按路由规则解析，因此可以给跳板机再配置路由来形成多级跳板（最多 5 级）；不能指向目标主机或形成循环。</div></div>' +
        '<div class="field"><label>备注</label><input class="input" name="remark" maxlength="255" value="' + esc(route ? route.remark : '') + '" placeholder="可选"></div>' +
        '<div class="field"><label>状态</label><label class="check-line"><input type="checkbox" name="enabled"' + (!isEdit || route.enabled ? ' checked' : '') + '> 启用路由</label></div>' +
        '<div class="field full"><div class="hint">匹配优先级：主机路由 &gt; 分组路由（子分组优先，沿父分组向上继承）&gt; 网段路由（最长前缀优先）。</div></div>' +
      '</form>';

    openModal({
      title: isEdit ? '编辑跳板路由' : '新增跳板路由',
      body: body,
      okText: isEdit ? '保存修改' : '创建路由',
      wide: true,
      onOk: async function () {
        const form = $('#jump-route-form');
        const fd = new FormData(form);
        const name = String(fd.get('name') || '').trim();
        const tt = String(fd.get('target_type') || 'host');
        let tv = '';
        if (tt === 'host') tv = String(fd.get('target_host') || '');
        else if (tt === 'group') tv = String(fd.get('target_group') || '');
        else tv = String(fd.get('target_cidr') || '').trim();
        const jumpId = Number(fd.get('jump_host_id')) || 0;
        if (!name) { toast('请填写路由名称', 'error'); return false; }
        if (!tv) { toast(tt === 'host' ? '请选择目标主机' : tt === 'group' ? '请选择目标分组' : '请填写目标网段', 'error'); return false; }
        if (!jumpId) { toast('请选择跳板机', 'error'); return false; }
        const payload = {
          name: name, target_type: tt, target_value: tv, jump_host_id: jumpId,
          enabled: form.querySelector('[name=enabled]').checked,
          remark: String(fd.get('remark') || '').trim()
        };
        if (isEdit) await api('/jump-routes/' + route.id, { method: 'PUT', body: payload });
        else await api('/jump-routes', { method: 'POST', body: payload });
        toast(isEdit ? '跳板路由已更新' : '跳板路由已创建');
        refreshContent();
      }
    });

    const form = $('#jump-route-form');
    const typeSel = form.querySelector('[name=target_type]');
    function syncTarget() {
      const tt = typeSel.value;
      $('#jump-route-target-host').style.display = tt === 'host' ? '' : 'none';
      $('#jump-route-target-group').style.display = tt === 'group' ? '' : 'none';
      $('#jump-route-target-cidr').style.display = tt === 'cidr' ? '' : 'none';
    }
    typeSel.addEventListener('change', syncTarget);
    syncTarget();
  }

  /* ============================== 页面：主机资产 ============================== */

  const hostFilter = { search: '', group: '' };
  let hostCache = { hosts: [], groups: [], accounts: [] };
  const collapsedGroups = new Set();

  // 将 /api/groups 的扁平列表整理为按父子顺序展开的列表（含 depth 与 children）
  function flattenGroups(groups) {
    const list = groups || [];
    const byId = new Map();
    const nodes = list.map(function (g) {
      const n = Object.assign({}, g, { children: [], depth: 0 });
      byId.set(g.id, n);
      return n;
    });
    const roots = [];
    nodes.forEach(function (n) {
      const p = n.parent_id && n.parent_id > 0 ? byId.get(n.parent_id) : null;
      if (p) p.children.push(n); else roots.push(n);
    });
    const out = [];
    (function walk(arr, depth) {
      arr.forEach(function (n) {
        if (out.indexOf(n) >= 0) return;
        n.depth = depth;
        out.push(n);
        walk(n.children, depth + 1);
      });
    })(roots, 0);
    // 兜底：异常父子引用导致未访问到的节点按顶级处理
    nodes.forEach(function (n) {
      if (out.indexOf(n) < 0) { n.depth = 0; out.push(n); }
    });
    return out;
  }

  function groupOptionLabel(g) {
    const depth = g.depth || 0;
    return '　'.repeat(depth) + (depth > 0 ? '└ ' : '') + g.name;
  }

  function descendantGroupSet(groups, name) {
    const flat = flattenGroups(groups);
    const target = flat.find(function (g) { return g.name === name; });
    const set = new Set([name]);
    if (!target) return set;
    (function walk(n) {
      (n.children || []).forEach(function (c) { set.add(c.name); walk(c); });
    })(target);
    return set;
  }

  const HOST_OS_LABELS = { windows: 'Windows', centos: 'CentOS', ubuntu: 'Ubuntu', linux: 'Linux' };

  function hostOSMeta(h) {
    const os = String(h.os || '').trim();
    const text = os.toLowerCase() || String(h.name || '').toLowerCase();
    const isRdp = (h.protocol || 'ssh') === 'rdp';
    let key = 'linux';
    if (/centos/.test(text)) key = 'centos';
    else if (/ubuntu/.test(text)) key = 'ubuntu';
    else if (/linux|unix|bsd|debian|fedora|rocky|alma|red\s?hat|rhel|suse|oracle/.test(text)) key = 'linux';
    else if (/windows|\bwin\s*(?:7|8|10|11|server)\b/.test(text)) key = 'windows';
    else key = isRdp ? 'windows' : 'linux';
    return { key: key, label: os || HOST_OS_LABELS[key], icon: I[key] };
  }

  function hostRowHtml(h, writable) {
    const tags = h.tags ? h.tags.split(/[,，]/).map(function (t) { return t.trim(); }).filter(Boolean) : [];
    const isRdp = (h.protocol || 'ssh') === 'rdp';
    const port = h.port || (isRdp ? 3389 : 22);
    const osMeta = hostOSMeta(h);
    const protoLabel = isRdp ? 'RDP' : 'SSH';
    const protoClass = isRdp ? 'rdp' : 'ssh';
    return '<tr>' +
      '<td><div class="host-name-cell">' +
        '<span class="host-os-icon os-' + osMeta.key + '" title="' + esc(osMeta.label) + '">' + osMeta.icon + '</span>' +
        '<div class="host-name-main">' +
          '<div class="cell-strong host-name-line"><span>' + esc(h.name) + '</span><span class="tag host-proto-tag ' + protoClass + '">' + protoLabel + '</span></div>' +
          (h.jump_host_name ? '<div class="cell-sub"' + (h.jump_route_name ? ' title="路由：' + esc(h.jump_route_name) + '"' : '') + '>跳板：' + esc(h.jump_host_name) + '</div>' : '') +
          (h.remark ? '<div class="cell-sub">' + esc(h.remark) + '</div>' : '') +
        '</div>' +
      '</div></td>' +
      '<td><span class="mono">' + esc(h.ip) + ':' + port + '</span></td>' +
      '<td>' + esc(h.username) + (h.account_name ? '<div class="cell-sub">账号：' + esc(h.account_name) + '</div>' : '') + '</td>' +
      '<td>' + (isRdp ? '<span class="tag tag-plain">RDP 密码</span>' : '<span class="tag tag-plain">' + (h.auth_type === 'key' ? '私钥' : '密码') + '</span>') + (h.account_name ? ' <span class="tag tag-indigo">复用账号</span>' : '') + '</td>' +
      '<td>' + (tags.length ? tags.map(function (t) { return '<span class="tag">' + esc(t) + '</span>'; }).join(' ') : '<span class="muted">—</span>') + '</td>' +
      '<td>' + hostPill(h.status) + '</td>' +
      '<td class="right nowrap"><div class="row-actions">' +
        (writable ? '<button class="btn ghost sm" data-act="test" data-id="' + h.id + '">' + I.activity + '测试</button>' : '') +
        (writable ? (isRdp
          ? '<a class="btn ghost sm" href="#/rdp?host=' + h.id + '">' + I.desktop + '桌面</a>'
          : '<a class="btn ghost sm" href="#/terminal?host=' + h.id + '">' + I.terminal + '终端</a>') : '') +
        (writable ? '<button class="icon-btn" data-act="edit" data-id="' + h.id + '" title="编辑">' + I.edit + '</button>' : '') +
        (writable ? '<button class="icon-btn danger" data-act="del" data-id="' + h.id + '" title="删除">' + I.trash + '</button>' : '') +
      '</div></td>' +
    '</tr>';
  }

  async function renderHosts(root) {
    const [hostsRes, groupsRes, accountsRes] = await Promise.all([
      api('/hosts'),
      api('/groups'),
      api('/accounts')
    ]);
    const allHosts = hostsRes.items || [];
    const groups = groupsRes.items || [];
    const accounts = accountsRes.items || [];
    hostCache = { hosts: allHosts, groups: groups, accounts: accounts };
    const searchKw = hostFilter.search.trim().toLowerCase();
    const hosts = searchKw ? allHosts.filter(function (h) {
      return [h.name, h.ip, h.group_name, h.tags, h.os].some(function (v) {
        return String(v || '').toLowerCase().indexOf(searchKw) >= 0;
      });
    }) : allHosts;
    const writable = canWrite();
    const selectedGroup = hostFilter.group || '';
    const filtering = !!(hostFilter.search || selectedGroup);

    // 按分组归并（搜索已在服务端过滤）
    const hostsByGroup = new Map();
    hosts.forEach(function (h) {
      const g = h.group_name || '默认分组';
      if (!hostsByGroup.has(g)) hostsByGroup.set(g, []);
      hostsByGroup.get(g).push(h);
    });

    // 构建多级分组树
    const nodeById = new Map();
    const nodeByName = new Map();
    groups.forEach(function (g) {
      const node = {
        id: g.id,
        name: g.name,
        parentId: g.parent_id && g.parent_id > 0 ? g.parent_id : null,
        children: [],
        hosts: hostsByGroup.get(g.name) || []
      };
      nodeById.set(g.id, node);
      nodeByName.set(g.name, node);
    });
    const roots = [];
    nodeById.forEach(function (node) {
      const p = node.parentId ? nodeById.get(node.parentId) : null;
      if (p) p.children.push(node); else roots.push(node);
    });
    hostsByGroup.forEach(function (list, name) {
      if (nodeByName.has(name)) return;
      const node = { id: 0, name: name, parentId: null, children: [], hosts: list };
      nodeByName.set(name, node);
      roots.push(node);
    });

    // 过滤：按分组筛选时只看该分组及其子孙分组；搜索时只保留命中主机所在分支
    function prune(node, inSelectedScope) {
      const scope = inSelectedScope || (selectedGroup && node.name === selectedGroup);
      if (selectedGroup && !scope) return null;
      const isSelectedRoot = !!selectedGroup && node.name === selectedGroup;
      const children = [];
      node.children.forEach(function (child) {
        const pc = prune(child, scope);
        if (pc) children.push(pc);
      });
      if (hostFilter.search || selectedGroup) {
        const hasMatch = node.hosts.length > 0 || children.length > 0;
        if (!hasMatch && !isSelectedRoot) return null;
      }
      return { id: node.id, name: node.name, parentId: node.parentId, hosts: node.hosts, children: children };
    }
    const visibleRoots = [];
    roots.forEach(function (r) {
      const pr = prune(r, false);
      if (pr) visibleRoots.push(pr);
    });
    (function setDepth(list, depth) {
      list.forEach(function (n) { n.depth = depth; setDepth(n.children, depth + 1); });
    })(visibleRoots, 0);
    function calcStats(node) {
      let total = node.hosts.length;
      let online = node.hosts.filter(function (h) { return h.status === 'online'; }).length;
      node.children.forEach(function (c) {
        const st = calcStats(c);
        total += st.total;
        online += st.online;
      });
      node.subTotal = total;
      node.subOnline = online;
      return { total: total, online: online };
    }
    visibleRoots.forEach(calcStats);

    function renderGroupNode(node) {
      const collapsed = !filtering && collapsedGroups.has(node.name);
      const directHtml = node.hosts.length
        ? '<div class="table-wrap"><table class="host-table">' +
            '<thead><tr><th>主机</th><th>地址</th><th>登录用户</th><th>认证</th><th>标签</th><th>状态</th><th class="right">操作</th></tr></thead>' +
            '<tbody>' + node.hosts.map(function (h) { return hostRowHtml(h, writable); }).join('') + '</tbody>' +
          '</table></div>'
        : '';
      const childrenHtml = node.children.map(renderGroupNode).join('');
      const emptyHtml = (!node.hosts.length && !node.children.length)
        ? '<div class="group-empty">' + emptyState('server', '该分组下暂无主机', writable ? '点击标题栏「添加」新增主机或子分组' : '') + '</div>'
        : '';
      const nested = node.depth > 0;
      return '<section class="group-section' + (nested ? ' nested' : '') + (collapsed ? ' collapsed' : '') + '" data-group="' + esc(node.name) + '">' +
        '<div class="group-head">' +
          '<button type="button" class="group-toggle" data-group-toggle="' + esc(node.name) + '" title="' + (collapsed ? '展开分组' : '收起分组') + '" aria-expanded="' + (collapsed ? 'false' : 'true') + '">' +
            '<span class="group-chevron">' + I.chevronDown + '</span>' +
            '<span class="group-folder">' + I.folder + '</span>' +
          '</button>' +
          '<span class="group-name">' + esc(node.name) + '</span>' +
          (nested ? '<span class="group-parent-hint">子分组</span>' : '') +
          '<span class="group-count">' + node.subTotal + ' 台</span>' +
          (node.subTotal > 0
            ? '<span class="group-status"><span class="dot ' + (node.subOnline > 0 ? 'online' : 'unknown') + '"></span>在线 ' + node.subOnline + ' / ' + node.subTotal + '</span>'
            : '<span class="group-status">暂无主机</span>') +
          (node.children.length ? '<span class="group-status">含 ' + node.children.length + ' 个子分组</span>' : '') +
          '<div class="spacer"></div>' +
          (writable
            ? '<div class="group-actions">' +
                (node.id > 0
                  ? '<div class="dropdown">' +
                      '<button type="button" class="btn ghost sm" data-group-add-toggle aria-haspopup="true">' + I.plus + '添加' + I.chevronDown + '</button>' +
                      '<div class="dropdown-menu group-add-menu" hidden>' +
                        '<button type="button" class="dropdown-item" data-add-host-group="' + esc(node.name) + '">' + I.plus + '<div><strong>添加主机</strong><span>在当前分组下新增主机</span></div></button>' +
                        '<button type="button" class="dropdown-item" data-add-subgroup="' + esc(node.name) + '" data-group-id="' + node.id + '">' + I.folderPlus + '<div><strong>子分组</strong><span>在当前分组下创建子分组</span></div></button>' +
                      '</div>' +
                    '</div>'
                  : '<button type="button" class="btn ghost sm" data-add-host-group="' + esc(node.name) + '">' + I.plus + '添加主机</button>') +
                (node.id > 0 ? '<button type="button" class="icon-btn danger" data-del-group="' + node.id + '" data-group-name="' + esc(node.name) + '" title="删除分组">' + I.trash + '</button>' : '') +
              '</div>'
            : '') +
        '</div>' +
        '<div class="group-body">' + directHtml + childrenHtml + emptyHtml + '</div>' +
      '</section>';
    }

    const sectionsHtml = visibleRoots.map(renderGroupNode).join('');
    const flatForSelect = flattenGroups(groups);
    const listHtml = visibleRoots.length
      ? '<div class="card groups-card" id="groups-card">' + sectionsHtml + '</div>'
      : '<div class="card">' + (filtering
          ? emptyState('search', '没有符合条件的主机', '试试调整搜索关键字或分组筛选')
          : emptyState('server', '还没有主机资产', '点击右上角「新增分组/主机」开始添加主机或分组')) + '</div>';

    root.innerHTML =
      '<div class="toolbar">' +
        '<form id="host-search-form" class="toolbar-inline">' +
          '<div class="search-box">' + I.search + '<input class="input" id="host-search" placeholder="搜索名称、IP、分组、标签" value="' + esc(hostFilter.search) + '"></div>' +
          '<select class="input" id="host-group-filter" style="width:190px"><option value="">全部分组</option>' +
            flatForSelect.map(function (g) {
              return '<option value="' + esc(g.name) + '"' + (hostFilter.group === g.name ? ' selected' : '') + '>' + esc(groupOptionLabel(g)) + ' (' + g.total + ')</option>';
            }).join('') +
          '</select>' +
        '</form>' +
        '<div class="spacer"></div>' +
        (writable
          ? '<div class="dropdown" id="add-dropdown">' +
              '<button class="btn primary" id="btn-add-host" type="button">' + I.plus + '新增分组/主机' + I.chevronDown + '</button>' +
              '<div class="dropdown-menu" id="add-menu" hidden>' +
                '<button type="button" class="dropdown-item" data-add="host">' + I.server + '<div><strong>新增主机</strong><span>添加一台可被管理的主机</span></div></button>' +
                '<button type="button" class="dropdown-item" data-add="group">' + I.folder + '<div><strong>新增分组</strong><span>创建顶级或子分组，稍后再添加主机</span></div></button>' +
              '</div>' +
            '</div>'
          : '<span class="readonly-hint">只读角色，仅可查看</span>') +
      '</div>' +
      listHtml +
      '<div class="list-foot">共 ' + hosts.length + ' 台主机 · ' + groups.length + ' 个分组</div>';

    $('#host-search-form').addEventListener('submit', function (e) {
      e.preventDefault();
      hostFilter.search = $('#host-search').value.trim();
      refreshContent();
    });
    $('#host-group-filter').addEventListener('change', function (e) {
      hostFilter.group = e.target.value;
      refreshContent();
    });

    const addBtn = $('#btn-add-host');
    const addMenu = $('#add-menu');
    if (addBtn && addMenu) {
      addBtn.addEventListener('click', function () {
        addMenu.hidden = !addMenu.hidden;
      });
      addMenu.addEventListener('click', function (e) {
        const item = e.target.closest('[data-add]');
        if (!item) return;
        addMenu.hidden = true;
        if (item.dataset.add === 'host') openHostModal(null);
        else if (item.dataset.add === 'group') openGroupModal();
      });
    }

    const groupsCard = $('#groups-card');
    if (groupsCard) {
      groupsCard.addEventListener('click', async function (e) {
        const addToggle = e.target.closest('[data-group-add-toggle]');
        if (addToggle) {
          const menu = addToggle.parentElement && addToggle.parentElement.querySelector('.dropdown-menu');
          if (!menu) return;
          const willOpen = menu.hidden;
          $$('.dropdown-menu').forEach(function (m) { m.hidden = true; });
          menu.hidden = !willOpen;
          return;
        }
        const addHost = e.target.closest('[data-add-host-group]');
        if (addHost) {
          const menu = addHost.closest('.dropdown-menu');
          if (menu) menu.hidden = true;
          openHostModal(null, addHost.dataset.addHostGroup);
          return;
        }
        const addSub = e.target.closest('[data-add-subgroup]');
        if (addSub) {
          const menu = addSub.closest('.dropdown-menu');
          if (menu) menu.hidden = true;
          openGroupModal({ parentId: Number(addSub.dataset.groupId), parentName: addSub.dataset.addSubgroup });
          return;
        }
        const delGroup = e.target.closest('[data-del-group]');
        if (delGroup) {
          openDeleteGroupModal(Number(delGroup.dataset.delGroup), delGroup.dataset.groupName);
          return;
        }
        const toggle = e.target.closest('[data-group-toggle]');
        if (toggle) {
          const section = toggle.closest('.group-section');
          if (!section) return;
          const name = section.dataset.group;
          const collapsed = section.classList.toggle('collapsed');
          if (collapsed) collapsedGroups.add(name); else collapsedGroups.delete(name);
          toggle.setAttribute('aria-expanded', collapsed ? 'false' : 'true');
          toggle.title = collapsed ? '展开分组' : '收起分组';
          return;
        }
        const btn = e.target.closest('[data-act]');
        if (!btn) return;
        const id = Number(btn.dataset.id);
        const act = btn.dataset.act;
        const host = hostCache.hosts.find(function (x) { return x.id === id; });
        if (act === 'edit') { if (host) openHostModal(host); return; }
        if (act === 'del') {
          if (!host) return;
          const ok = await confirmDialog({
            title: '删除主机',
            message: '确定删除主机「' + host.name + '（' + host.ip + '）」吗？删除后无法恢复。'
          });
          if (!ok) return;
          try {
            await api('/hosts/' + id, { method: 'DELETE' });
            toast('主机已删除');
            refreshContent();
          } catch (err) { toast(err.message, 'error'); }
          return;
        }
        if (act === 'test') {
          const old = btn.innerHTML;
          btn.disabled = true;
          btn.innerHTML = '<span class="spinner sm"></span>测试中';
          try {
            const res = await api('/hosts/' + id + '/test', { method: 'POST' });
            if (res.ok) toast((res.message || '连接成功') + (res.os ? ' · 系统：' + res.os : '') + ' · 耗时 ' + res.latency_ms + ' ms');
            else toast(res.message || '连接失败', 'error');
          } catch (err) { toast(err.message, 'error'); }
          btn.disabled = false;
          btn.innerHTML = old;
          refreshContent();
        }
      });
    }

    const refreshHostsOnReturn = function () {
      if (document.visibilityState === 'visible') refreshContent();
    };
    window.addEventListener('focus', refreshHostsOnReturn);
    document.addEventListener('visibilitychange', refreshHostsOnReturn);
    pageCleanup = function () {
      window.removeEventListener('focus', refreshHostsOnReturn);
      document.removeEventListener('visibilitychange', refreshHostsOnReturn);
    };
  }

  function openGroupModal(opts) {
    opts = opts || {};
    const parentId = opts.parentId || null;
    const flat = flattenGroups(hostCache.groups || []);
    const parentOptions = '<option value="0">无（顶级分组）</option>' + flat.map(function (g) {
      return '<option value="' + g.id + '"' + (parentId && g.id === parentId ? ' selected' : '') + '>' + esc(groupOptionLabel(g)) + '</option>';
    }).join('');
    const body =
      '<form id="group-form" class="form-grid" autocomplete="off">' +
        '<div class="field full"><label class="required">分组名称</label><input class="input" name="name" maxlength="64" placeholder="' + (parentId ? '例如 Web 集群' : '例如 生产环境 / web 集群') + '"></div>' +
        '<div class="field full"><label>上级分组</label><select class="input" name="parent_id">' + parentOptions + '</select><div class="hint">' +
          (parentId ? '将在「' + esc(opts.parentName || '') + '」下创建子分组，也可在上方改选其他上级或顶级分组。' : '不选则创建顶级分组；选择已有分组则在其下面创建子分组。') +
        '</div></div>' +
      '</form>';
    openModal({
      title: parentId ? '新增子分组' : '新增分组',
      body: body,
      okText: '创建分组',
      onOk: async function () {
        const fd = new FormData($('#group-form'));
        const name = String(fd.get('name') || '').trim();
        const pid = Number(fd.get('parent_id') || 0);
        if (!name) { toast('请填写分组名称', 'error'); return false; }
        const payload = { name: name };
        if (pid > 0) payload.parent_id = pid;
        await api('/groups', { method: 'POST', body: payload });
        toast('分组已创建');
        refreshContent();
      }
    });
  }

  function openDeleteGroupModal(groupId, groupName) {
    const flat = flattenGroups(hostCache.groups || []);
    const node = flat.find(function (g) { return g.id === groupId; });
    if (!node) return;
    const directCount = node.total || 0;
    const childCount = (node.children || []).length;

    if (childCount > 0) {
      openModal({
        title: '无法删除分组',
        body: '<div class="confirm-text">分组「' + esc(groupName) + '」下还有 ' + childCount + ' 个子分组，请先删除子分组并处理其中的主机后，再删除本分组。</div>',
        hideOk: true,
        cancelText: '知道了'
      });
      return;
    }

    if (directCount === 0) {
      confirmDialog({
        title: '删除分组',
        message: '确定删除分组「' + groupName + '」吗？该分组下没有主机。'
      }).then(async function (ok) {
        if (!ok) return;
        try {
          await api('/groups/' + groupId, { method: 'DELETE' });
          if (hostFilter.group === groupName) hostFilter.group = '';
          toast('分组已删除');
          refreshContent();
        } catch (err) { toast(err.message, 'error'); }
      });
      return;
    }

    // 分组下还有主机：选择主机去向
    const seen = new Set(['默认分组']);
    const dests = [{ name: '默认分组', label: '默认分组' }];
    flat.forEach(function (g) {
      if (g.id === groupId || g.id === 0 || seen.has(g.name)) return;
      seen.add(g.name);
      dests.push({ name: g.name, label: groupOptionLabel(g) });
    });
    let defaultDest = '默认分组';
    if (node.parent_id) {
      const p = flat.find(function (g) { return g.id === node.parent_id; });
      if (p && p.name !== groupName) defaultDest = p.name;
    }
    if (!seen.has(defaultDest)) defaultDest = '默认分组';
    const body =
      '<div class="confirm-text" style="margin-bottom:14px">确定删除分组「' + esc(groupName) + '」吗？该分组下还有 <strong>' + directCount + '</strong> 台主机，请选择这些主机要移动到的分组：</div>' +
      '<div class="field"><label>移动到</label><select class="input" id="group-move-target">' +
        dests.map(function (d) {
          return '<option value="' + esc(d.name) + '"' + (d.name === defaultDest ? ' selected' : '') + '>' + esc(d.label) + '</option>';
        }).join('') +
      '</select></div>';
    openModal({
      title: '删除分组',
      body: body,
      okText: '删除并移动主机',
      danger: true,
      onOk: async function () {
        const target = String($('#group-move-target').value || '').trim();
        if (!target) { toast('请选择目标分组', 'error'); return false; }
        await api('/groups/' + groupId + '?move_to=' + encodeURIComponent(target), { method: 'DELETE' });
        if (hostFilter.group === groupName) hostFilter.group = '';
        toast('分组已删除，主机已移动到「' + target + '」');
        refreshContent();
      }
    });
  }

  function openHostModal(host, presetGroup) {
    const isEdit = !!host;
    const proto = host ? (host.protocol || 'ssh') : 'ssh';
    const authType = proto === 'rdp' ? 'password' : (host ? host.auth_type : 'password');
    const defaultPort = proto === 'rdp' ? 3389 : 22;
    const initialGroup = host ? (host.group_name || '默认分组') : (presetGroup || '默认分组');
    const accounts = hostCache.accounts || [];
    const selectedAccountId = host && host.account_id ? Number(host.account_id) : 0;
    const boundAccountIDs = {};
    (host && host.accounts || []).forEach(function (account) { boundAccountIDs[Number(account.account_id)] = true; });
    function chosenAccount() {
      const sel = $('#host-account-select');
      if (!sel) return null;
      const id = Number(sel.value) || 0;
      if (!id) return null;
      return accounts.find(function (a) { return Number(a.id) === id; }) || null;
    }
    const flatGroups = flattenGroups(hostCache.groups || []);
    const groupEntries = [{ name: '默认分组', label: '默认分组' }];
    const seenGroups = new Set(['默认分组']);
    flatGroups.forEach(function (g) {
      if (!g.name || seenGroups.has(g.name)) return;
      seenGroups.add(g.name);
      groupEntries.push({ name: g.name, label: groupOptionLabel(g) });
    });
    if (!seenGroups.has(initialGroup)) groupEntries.push({ name: initialGroup, label: initialGroup });
    const groupOptions = groupEntries.map(function (e) {
      return '<option value="' + esc(e.name) + '"' + (e.name === initialGroup ? ' selected' : '') + '>' + esc(e.label) + '</option>';
    }).join('') + '<option value="__new__">＋ 新建分组…</option>';
    const body =
      '<form id="host-form" class="form-grid" autocomplete="off">' +
        '<div class="field"><label class="required">主机名称</label><input class="input" name="name" value="' + esc(host ? host.name : '') + '" placeholder="例如 web-01"></div>' +
        '<div class="field"><label class="required">IP 地址</label><input class="input" name="ip" value="' + esc(host ? host.ip : '') + '" placeholder="10.0.0.12"></div>' +
        '<div class="field"><label id="host-port-label">' + (proto === 'rdp' ? 'RDP 端口' : 'SSH 端口') + '</label><input class="input" name="port" type="number" min="1" max="65535" value="' + (host ? (host.port || defaultPort) : defaultPort) + '"></div>' +
        '<div class="field" id="host-username-field"><label class="required">登录用户</label><input class="input" name="username" value="' + esc(host ? host.username : 'root') + '" placeholder="' + (proto === 'rdp' ? 'Administrator' : 'root') + '"></div>' +
        '<div class="field full"><label>默认资产账号（可复用）</label><select class="input" name="account_id" id="host-account-select">' +
          '<option value="0">不使用，手动填写登录用户与凭据</option>' +
          accounts.map(function (a) {
            return '<option value="' + a.id + '" data-auth="' + esc(a.auth_type) + '"' + (selectedAccountId === Number(a.id) ? ' selected' : '') + '>' +
              esc(a.name) + '（' + esc(a.username) + ' · ' + (a.auth_type === 'key' ? 'SSH 私钥' : '密码') + '）</option>';
          }).join('') +
        '</select><div class="hint" id="host-account-hint">选择已有资产账号后，主机登录用户与凭据由账号统一提供，可被多台主机复用；也可先到「资产账号」页面新增。</div></div>' +
        '<div class="field full" id="host-account-multi-field"><label>其他可用账号（可多选）</label><div id="host-account-multi" style="display:flex;gap:6px 18px;flex-wrap:wrap">' +
          (accounts.length ? accounts.map(function (a) {
            return '<label class="check-line"><input type="checkbox" name="account_ids_extra" value="' + a.id + '"' + (boundAccountIDs[Number(a.id)] ? ' checked' : '') + '> ' +
              esc(a.name) + '（' + esc(a.username) + ' · ' + (a.auth_type === 'key' ? 'SSH 私钥' : '密码') + '）</label>';
          }).join('') : '<span class="muted">暂无资产账号，可先到「资产账号」页面新增</span>') +
        '</div><div class="hint">勾选后同一台主机可绑定多个账号；某个账号是否可用最终由角色授权决定。</div></div>' +
        '<div class="field"><label>分组</label><select class="input" id="host-group-select">' + groupOptions + '</select><input class="input" id="host-group-new" maxlength="64" placeholder="输入新分组名称，例如 web-prod" style="display:none;margin-top:6px"></div>' +
        '<div class="field"><label>操作系统</label><input class="input" name="os" value="' + esc(host ? host.os : '') + '" placeholder="' + (proto === 'rdp' ? '例如 Windows Server 2022' : '例如 Ubuntu 22.04') + '"></div>' +
        '<div class="field"><label>连接协议</label><select class="input" name="protocol" id="host-protocol-select">' +
          '<option value="ssh"' + (proto !== 'rdp' ? ' selected' : '') + '>SSH（Linux / Unix 终端）</option>' +
          '<option value="rdp"' + (proto === 'rdp' ? ' selected' : '') + '>RDP（Windows 远程桌面）</option>' +
        '</select></div>' +
        '<div class="field" id="host-auth-field"><label>认证方式</label><select class="input" name="auth_type">' +
          '<option value="password"' + (authType !== 'key' ? ' selected' : '') + '>密码认证</option>' +
          '<option value="key"' + (authType === 'key' ? ' selected' : '') + (proto === 'rdp' ? ' disabled' : '') + '>SSH 私钥</option>' +
        '</select></div>' +
        '<div class="field full"><label>标签</label><input class="input" name="tags" value="' + esc(host ? host.tags : '') + '" placeholder="逗号分隔，如 web,prod"></div>' +
        '<div class="field full" id="cred-password"><label id="host-password-label"' + (isEdit ? '' : ' class="required"') + '>' + (proto === 'rdp' ? 'Windows 登录密码' : '登录密码') + '</label><input class="input" type="password" name="password" autocomplete="new-password" placeholder="' + (isEdit ? '留空表示保持原密码不变' : (proto === 'rdp' ? '请输入 Windows 登录密码' : '请输入登录密码')) + '"><div class="hint" id="rdp-cred-hint"' + (proto === 'rdp' ? '' : ' style="display:none"') + '>RDP 密码用于浏览器远程桌面登录与测试连接认证，使用 AES-GCM 加密保存，页面不会回显明文。</div></div>' +
        '<div class="field full" id="cred-key" style="display:none"><label' + (isEdit ? '' : ' class="required"') + '>SSH 私钥</label><textarea class="input mono" name="private_key" rows="5" placeholder="' + (isEdit ? '留空表示保持原私钥不变' : '-----BEGIN OPENSSH PRIVATE KEY-----\n...') + '"></textarea><div class="hint">密码与私钥会使用 AES-GCM 加密后保存，页面不会回显明文。暂不支持带口令的私钥。</div></div>' +
        '<div class="field full"><label>备注</label><input class="input" name="remark" value="' + esc(host ? host.remark : '') + '" placeholder="可选"></div>' +
      '</form>';

    openModal({
      title: isEdit ? '编辑主机' : '新增主机',
      body: body,
      okText: isEdit ? '保存修改' : '创建主机',
      wide: true,
      footExtra: '<button type="button" class="btn ghost" id="host-test-btn">' + I.activity + '测试连接</button>',
      onOk: async function () {
        const form = $('#host-form');
        const fd = new FormData(form);
        const protocol = String(fd.get('protocol') || 'ssh');
        let acc = chosenAccount();
        let accountIDs = acc ? [Number(acc.id)] : [];
        form.querySelectorAll('input[name="account_ids_extra"]:checked').forEach(function (checkbox) {
          const id = Number(checkbox.value);
          if (id && accountIDs.indexOf(id) < 0) accountIDs.push(id);
        });
        if (!acc && accountIDs.length) acc = accounts.find(function (item) { return Number(item.id) === accountIDs[0]; }) || null;
        const payload = {
          name: String(fd.get('name') || '').trim(),
          ip: String(fd.get('ip') || '').trim(),
          port: Number(fd.get('port')) || (protocol === 'rdp' ? 3389 : 22),
          username: acc ? acc.username : String(fd.get('username') || '').trim(),
          protocol: protocol,
          auth_type: protocol === 'rdp' ? 'password' : (acc ? acc.auth_type : String(fd.get('auth_type') || 'password')),
          account_id: acc ? Number(acc.id) : 0,
          account_ids: accountIDs,
          group_name: currentGroupName(),
          tags: String(fd.get('tags') || '').trim(),
          os: String(fd.get('os') || '').trim(),
          remark: String(fd.get('remark') || '').trim(),
          password: acc ? '' : String(fd.get('password') || ''),
          private_key: acc ? '' : String(fd.get('private_key') || '')
        };
        if (!payload.name || !payload.ip || !payload.username) {
          toast('请填写主机名称、IP 地址和登录用户', 'error');
          return false;
        }
        if (payload.port < 1 || payload.port > 65535) {
          toast('端口必须在 1-65535 之间', 'error');
          return false;
        }
        if (!payload.group_name) {
          toast('请输入新分组名称', 'error');
          return false;
        }
        if (!acc) {
          const hadAccount = !!(host && host.account_id);
          const needPassword = !isEdit || hadAccount || (host && host.auth_type !== 'password');
          const needKey = !isEdit || hadAccount || (host && host.auth_type !== 'key');
          if (payload.auth_type === 'password' && !payload.password && needPassword) { toast('请填写登录密码', 'error'); return false; }
          if (payload.auth_type === 'key' && !payload.private_key.trim() && needKey) { toast('请填写 SSH 私钥', 'error'); return false; }
        }
        if (isEdit) await api('/hosts/' + host.id, { method: 'PUT', body: payload });
        else await api('/hosts', { method: 'POST', body: payload });
        toast(isEdit ? '主机已更新' : '主机已创建');
        refreshContent();
      }
    });

    const form = $('#host-form');
    const authSelect = form.querySelector('[name=auth_type]');
    const protocolSelect = form.querySelector('[name=protocol]');
    const portInput = form.querySelector('[name=port]');
    const pwdInput = form.querySelector('[name=password]');
    const accountSelect = $('#host-account-select');
    const usernameInput = form.querySelector('[name=username]');
    const accountHint = $('#host-account-hint');
    const defaultAccountHint = accountHint ? accountHint.textContent : '';
    function syncCred() {
      const acc = chosenAccount();
      if (acc) {
        $('#cred-password').style.display = 'none';
        $('#cred-key').style.display = 'none';
        return;
      }
      const isKey = authSelect.value === 'key';
      $('#cred-password').style.display = isKey ? 'none' : '';
      $('#cred-key').style.display = isKey ? '' : 'none';
    }
    function syncAccount() {
      const acc = chosenAccount();
      const isRdp = protocolSelect.value === 'rdp';
      const userField = $('#host-username-field');
      const authField = $('#host-auth-field');
      if (acc) {
        if (usernameInput) { usernameInput.value = acc.username; usernameInput.readOnly = true; }
        authSelect.value = acc.auth_type;
        authSelect.disabled = true;
        if (userField) userField.style.display = 'none';
        if (authField) authField.style.display = 'none';
        if (accountHint) {
          accountHint.textContent = '当前使用账号「' + acc.name + '」：由账号提供登录用户 ' + acc.username + ' 与' + (acc.auth_type === 'key' ? ' SSH 私钥' : '密码') + '认证，无需填写登录用户和密码' +
            (acc.host_count ? '；已被 ' + acc.host_count + ' 台主机引用' : '') + '。修改账号会同步影响所有引用主机。';
        }
      } else {
        if (usernameInput) usernameInput.readOnly = false;
        authSelect.disabled = false;
        if (userField) userField.style.display = '';
        if (authField) authField.style.display = '';
        if (isRdp) authSelect.value = 'password';
        if (accountHint) accountHint.textContent = defaultAccountHint;
      }
      syncCred();
    }
    function syncProtocol() {
      const isRdp = protocolSelect.value === 'rdp';
      const keyOpt = authSelect.querySelector('option[value=key]');
      if (keyOpt) keyOpt.disabled = isRdp;
      if (accountSelect) {
        Array.prototype.forEach.call(accountSelect.options, function (o) {
          if (o.dataset && o.dataset.auth === 'key') o.disabled = isRdp;
        });
        const curOpt = accountSelect.options[accountSelect.selectedIndex];
        if (isRdp && curOpt && curOpt.dataset && curOpt.dataset.auth === 'key') accountSelect.value = '0';
      }
      if (isRdp && !chosenAccount()) authSelect.value = 'password';
      const portLabel = $('#host-port-label');
      if (portLabel) portLabel.textContent = isRdp ? 'RDP 端口' : 'SSH 端口';
      if (portInput && (portInput.value === '' || portInput.value === '22' || portInput.value === '3389')) {
        portInput.value = isRdp ? '3389' : '22';
      }
      const pwdLabel = $('#host-password-label');
      if (pwdLabel) pwdLabel.textContent = isRdp ? 'Windows 登录密码' : '登录密码';
      if (pwdInput) pwdInput.placeholder = isRdp ? (isEdit ? '留空表示保持原密码不变' : '请输入 Windows 登录密码') : (isEdit ? '留空表示保持原密码不变' : '请输入登录密码');
      const hint = $('#rdp-cred-hint');
      if (hint) hint.style.display = isRdp ? '' : 'none';
      if (usernameInput) usernameInput.placeholder = isRdp ? 'Administrator' : 'root';
      const osInput = form.querySelector('[name=os]');
      if (osInput) osInput.placeholder = isRdp ? '例如 Windows Server 2022' : '例如 Ubuntu 22.04';
      syncAccount();
    }
    authSelect.addEventListener('change', syncCred);
    if (accountSelect) accountSelect.addEventListener('change', syncAccount);
    protocolSelect.addEventListener('change', syncProtocol);
    syncProtocol();

    const groupSelect = $('#host-group-select');
    const groupNew = $('#host-group-new');
    function currentGroupName() {
      if (groupSelect && groupSelect.value === '__new__') return groupNew ? groupNew.value.trim() : '';
      return groupSelect ? groupSelect.value : '';
    }
    groupSelect.addEventListener('change', function () {
      const isNew = groupSelect.value === '__new__';
      groupNew.style.display = isNew ? '' : 'none';
      if (isNew) {
        groupNew.value = '';
        setTimeout(function () { groupNew.focus(); }, 0);
      }
    });

    const testBtn = $('#host-test-btn');
    if (testBtn) {
      testBtn.addEventListener('click', async function () {
        const fd = new FormData($('#host-form'));
        const protocol = String(fd.get('protocol') || 'ssh');
        const acc = chosenAccount();
        const payload = {
          ip: String(fd.get('ip') || '').trim(),
          port: Number(fd.get('port')) || (protocol === 'rdp' ? 3389 : 22),
          username: acc ? acc.username : String(fd.get('username') || '').trim(),
          protocol: protocol,
          auth_type: protocol === 'rdp' ? 'password' : (acc ? acc.auth_type : String(fd.get('auth_type') || 'password')),
          account_id: acc ? Number(acc.id) : 0,
          group_name: currentGroupName(),
          password: acc ? '' : String(fd.get('password') || ''),
          private_key: acc ? '' : String(fd.get('private_key') || '')
        };
        if (isEdit) payload.host_id = host.id;
        if (!payload.ip || !payload.username) { toast('请先填写 IP 地址和登录用户', 'error'); return; }
        if (payload.port < 1 || payload.port > 65535) { toast('端口必须在 1-65535 之间', 'error'); return; }
        if (protocol !== 'rdp' && !acc) {
          const hadAccount = !!(host && host.account_id);
          const needPassword = !isEdit || hadAccount || (host && host.auth_type !== 'password');
          const needKey = !isEdit || hadAccount || (host && host.auth_type !== 'key');
          if (payload.auth_type === 'password' && !payload.password && needPassword) { toast('请先填写登录密码', 'error'); return; }
          if (payload.auth_type === 'key' && !payload.private_key.trim() && needKey) { toast('请先填写 SSH 私钥', 'error'); return; }
        }
        const original = testBtn.innerHTML;
        testBtn.disabled = true;
        testBtn.innerHTML = '<span class="spinner sm"></span>' + (protocol === 'rdp' ? '验证中…' : '测试中…');
        try {
          const res = await api('/host-check', { method: 'POST', body: payload });
          if (res.ok) {
            if (res.os) {
              const osInput = form.querySelector('[name=os]');
              if (osInput && !osInput.value.trim()) osInput.value = res.os;
            }
            toast((res.message || '连接成功') + (res.os ? ' · 系统：' + res.os : '') + ' · 耗时 ' + res.latency_ms + ' ms', 'success');
          } else {
            toast(res.message || '连接失败', 'error');
          }
        } catch (err) {
          toast((err && err.message) || '测试失败', 'error');
        }
        testBtn.disabled = false;
        testBtn.innerHTML = original;
      });
    }
  }

  /* ============================== 页面：资产账号 ============================== */

  let accountCache = [];
  const accountFilter = { search: '' };

  async function renderAccounts(root) {
    const q = accountFilter.search ? '?search=' + encodeURIComponent(accountFilter.search) : '';
    const res = await api('/accounts' + q);
    const accounts = res.items || [];
    accountCache = accounts;
    const writable = canWrite();
    const rows = accounts.map(function (a) {
      return '<tr>' +
        '<td><div class="cell-strong">' + esc(a.name) + '</div>' + (a.remark ? '<div class="cell-sub">' + esc(a.remark) + '</div>' : '') + '</td>' +
        '<td>' + esc(a.username) + '</td>' +
        '<td><span class="tag ' + (a.auth_type === 'key' ? 'tag-indigo' : 'tag-plain') + '">' + (a.auth_type === 'key' ? 'SSH 私钥' : '密码') + '</span></td>' +
        '<td>' + (a.host_count ? '<span class="tag tag-green">' + a.host_count + ' 台主机</span>' : '<span class="muted">未使用</span>') + '</td>' +
        '<td class="muted nowrap">' + esc(fmtTime(a.updated_at)) + '</td>' +
        '<td class="right nowrap"><div class="row-actions">' +
          (writable ? '<button class="icon-btn" data-edit-account="' + a.id + '" title="编辑">' + I.edit + '</button>' : '') +
          (writable ? '<button class="icon-btn danger" data-del-account="' + a.id + '" title="删除">' + I.trash + '</button>' : '') +
        '</div></td>' +
      '</tr>';
    }).join('');

    root.innerHTML =
      '<div class="toolbar">' +
        '<form id="account-search-form" class="toolbar-inline">' +
          '<div class="search-box">' + I.search + '<input class="input" id="account-search" placeholder="搜索账号名称、登录用户、备注" value="' + esc(accountFilter.search) + '"></div>' +
        '</form>' +
        '<div class="spacer"></div>' +
        (writable ? '<button class="btn primary" id="btn-add-account">' + I.plus + '新增账号</button>' : '<span class="readonly-hint">只读角色，仅可查看</span>') +
      '</div>' +
      '<div class="card">' +
        (accounts.length
          ? '<div class="table-wrap"><table><thead><tr><th>账号名称</th><th>登录用户</th><th>认证方式</th><th>引用主机</th><th>更新时间</th><th class="right">操作</th></tr></thead><tbody>' + rows + '</tbody></table></div>'
          : (accountFilter.search
            ? emptyState('search', '没有符合条件的资产账号', '试试调整搜索关键字')
            : emptyState('key', '还没有资产账号', '添加可复用的登录账号，在新增或编辑主机时直接选择使用'))) +
        '<div class="card-foot-note">资产账号集中保存登录用户与凭据（AES-GCM 加密），可被多台主机复用；修改或更换凭据后，所有引用该账号的主机自动使用最新凭据。被主机引用的账号需先解除绑定才能删除。</div>' +
      '</div>' +
      '<div class="list-foot">共 ' + accounts.length + ' 个账号</div>';

    $('#account-search-form').addEventListener('submit', function (e) {
      e.preventDefault();
      accountFilter.search = $('#account-search').value.trim();
      refreshContent();
    });
    const addBtn = $('#btn-add-account');
    if (addBtn) addBtn.addEventListener('click', function () { openAccountModal(null); });

    const card = root.querySelector('.card');
    if (card) {
      card.addEventListener('click', async function (e) {
        const edit = e.target.closest('[data-edit-account]');
        if (edit) {
          const acc = accountCache.find(function (a) { return a.id === Number(edit.dataset.editAccount); });
          if (acc) openAccountModal(acc);
          return;
        }
        const del = e.target.closest('[data-del-account]');
        if (del) {
          const id = Number(del.dataset.delAccount);
          const acc = accountCache.find(function (a) { return a.id === id; });
          if (!acc) return;
          const ok = await confirmDialog({
            title: '删除资产账号',
            message: '确定删除资产账号「' + acc.name + '」吗？' + (acc.host_count ? '该账号正被 ' + acc.host_count + ' 台主机引用，需先解除绑定才能删除。' : '删除后无法恢复。')
          });
          if (!ok) return;
          try {
            await api('/accounts/' + id, { method: 'DELETE' });
            toast('资产账号已删除');
            refreshContent();
          } catch (err) { toast(err.message, 'error'); }
        }
      });
    }
  }

  function openAccountModal(acc) {
    const isEdit = !!acc;
    const auth = acc ? (acc.auth_type || 'password') : 'password';
    const body =
      '<form id="account-form" class="form-grid" autocomplete="off">' +
        '<div class="field"><label class="required">账号名称</label><input class="input" name="name" maxlength="128" value="' + esc(acc ? acc.name : '') + '" placeholder="例如 生产环境 root"></div>' +
        '<div class="field"><label class="required">登录用户</label><input class="input" name="username" maxlength="64" value="' + esc(acc ? acc.username : '') + '" placeholder="例如 root"></div>' +
        '<div class="field"><label>认证方式</label><select class="input" name="auth_type">' +
          '<option value="password"' + (auth !== 'key' ? ' selected' : '') + '>密码认证</option>' +
          '<option value="key"' + (auth === 'key' ? ' selected' : '') + '>SSH 私钥</option>' +
        '</select><div class="hint">RDP 主机仅支持密码认证的账号。</div></div>' +
        '<div class="field"><label>备注</label><input class="input" name="remark" maxlength="255" value="' + esc(acc ? acc.remark : '') + '" placeholder="可选，例如 用途说明"></div>' +
        '<div class="field full" id="account-cred-password"><label' + (isEdit ? '' : ' class="required"') + '>登录密码</label><input class="input" type="password" name="password" autocomplete="new-password" placeholder="' + (isEdit ? '留空表示保持原密码不变' : '请输入登录密码') + '"><div class="hint">使用 AES-GCM 加密保存，页面不会回显明文。</div></div>' +
        '<div class="field full" id="account-cred-key" style="display:none"><label' + (isEdit ? '' : ' class="required"') + '>SSH 私钥</label><textarea class="input mono" name="private_key" rows="5" placeholder="' + (isEdit ? '留空表示保持原私钥不变' : '-----BEGIN OPENSSH PRIVATE KEY-----\n...') + '"></textarea><div class="hint">使用 AES-GCM 加密保存；暂不支持带口令的私钥；仅可用于 SSH 主机。</div></div>' +
      '</form>';

    openModal({
      title: isEdit ? '编辑资产账号' : '新增资产账号',
      body: body,
      okText: isEdit ? '保存修改' : '创建账号',
      wide: true,
      onOk: async function () {
        const form = $('#account-form');
        const fd = new FormData(form);
        const name = String(fd.get('name') || '').trim();
        const username = String(fd.get('username') || '').trim();
        const authType = String(fd.get('auth_type') || 'password');
        const password = String(fd.get('password') || '');
        const privateKey = String(fd.get('private_key') || '');
        const remark = String(fd.get('remark') || '').trim();
        if (!name || !username) { toast('请填写账号名称和登录用户', 'error'); return false; }
        if (!isEdit) {
          if (authType === 'password' && !password) { toast('请填写登录密码', 'error'); return false; }
          if (authType === 'key' && !privateKey.trim()) { toast('请填写 SSH 私钥', 'error'); return false; }
        } else {
          if (authType === 'password' && acc.auth_type !== 'password' && !password) { toast('切换为密码认证需填写登录密码', 'error'); return false; }
          if (authType === 'key' && acc.auth_type !== 'key' && !privateKey.trim()) { toast('切换为 SSH 私钥认证需填写登录私钥', 'error'); return false; }
        }
        const payload = {
          name: name,
          username: username,
          auth_type: authType,
          remark: remark,
          password: authType === 'password' ? password : '',
          private_key: authType === 'key' ? privateKey : ''
        };
        if (isEdit) await api('/accounts/' + acc.id, { method: 'PUT', body: payload });
        else await api('/accounts', { method: 'POST', body: payload });
        toast(isEdit ? '资产账号已更新' : '资产账号已创建');
        refreshContent();
      }
    });

    const form = $('#account-form');
    const authSelect = form.querySelector('[name=auth_type]');
    function syncCred() {
      const isKey = authSelect.value === 'key';
      $('#account-cred-password').style.display = isKey ? 'none' : '';
      $('#account-cred-key').style.display = isKey ? '' : 'none';
    }
    authSelect.addEventListener('change', syncCred);
    syncCred();
  }

  /* ============================== 页面：批量执行 ============================== */

  const execState = {
    selected: new Set(),
    groupFilter: '',
    command: '',
    page: 1,
    detail: null,
    poll: null,
    hosts: [],
    groups: []
  };

  function stopExecPoll() {
    if (execState.poll) {
      clearTimeout(execState.poll);
      execState.poll = null;
    }
  }

  function execPageHtml() {
    const writable = canWrite();
    return (
      '<div class="exec-grid">' +
        '<section class="card">' +
          '<div class="card-head"><h3>目标主机</h3>' +
            '<select class="input input-sm" id="exec-group-filter" style="width:150px"><option value="">全部分组</option>' +
              flattenGroups(execState.groups).map(function (g) {
                return '<option value="' + esc(g.name) + '"' + (execState.groupFilter === g.name ? ' selected' : '') + '>' + esc(groupOptionLabel(g)) + ' (' + g.total + ')</option>';
              }).join('') +
            '</select>' +
          '</div>' +
          '<div class="card-body">' +
            '<div class="pick-toolbar"><span class="muted" id="exec-selected-count">已选 0 台</span><div class="spacer"></div>' +
              '<button class="btn ghost sm" id="exec-select-all"' + (writable ? '' : ' disabled') + '>全选当前</button>' +
              '<button class="btn ghost sm" id="exec-clear"' + (writable ? '' : ' disabled') + '>清空</button>' +
            '</div>' +
            '<div class="pick-list" id="exec-pick-list"></div>' +
          '</div>' +
        '</section>' +
        '<section class="card">' +
          '<div class="card-head"><h3>执行命令</h3>' +
            '<div class="chips">' +
              '<button type="button" class="chip" data-cmd="uname -a">系统信息</button>' +
              '<button type="button" class="chip" data-cmd="uptime">运行时间</button>' +
              '<button type="button" class="chip" data-cmd="df -h">磁盘占用</button>' +
              '<button type="button" class="chip" data-cmd="free -m">内存使用</button>' +
            '</div>' +
          '</div>' +
          '<div class="card-body">' +
            '<textarea class="input mono" id="exec-command" rows="5" placeholder="输入要在目标主机上执行的 Shell 命令，例如：uname -a">' + esc(execState.command) + '</textarea>' +
            '<div class="exec-actions">' +
              '<span class="hint-inline">以主机的登录用户身份并发执行，单条命令超时 60 秒</span>' +
              '<div class="spacer"></div>' +
              (writable ? '<button class="btn primary" id="exec-run">' + I.play + '开始执行</button>' : '<span class="readonly-hint">只读角色无法执行命令</span>') +
            '</div>' +
          '</div>' +
        '</section>' +
      '</div>' +
      '<section class="card" id="exec-detail-card" style="margin-top:18px;display:none">' +
        '<div class="card-head"><h3>执行结果</h3><span id="exec-detail-meta" class="muted"></span></div>' +
        '<div class="card-body" id="exec-detail"></div>' +
      '</section>' +
      '<section class="card" style="margin-top:18px">' +
        '<div class="card-head"><h3>执行历史</h3><span class="muted" id="exec-history-total"></span></div>' +
        '<div id="exec-history"></div>' +
      '</section>'
    );
  }

  function renderPickList() {
    const el = $('#exec-pick-list');
    if (!el) return;
    const writable = canWrite();
    const filterSet = execState.groupFilter ? descendantGroupSet(execState.groups, execState.groupFilter) : null;
    const list = execState.hosts.filter(function (h) { return !filterSet || filterSet.has(h.group_name || '默认分组'); });
    if (!list.length) {
      el.innerHTML = emptyState('server', '没有可用的主机', '请先到「主机资产」添加主机');
    } else {
      el.innerHTML = list.map(function (h) {
        return '<label class="pick-row">' +
          '<input type="checkbox" data-host-id="' + h.id + '"' + (execState.selected.has(h.id) ? ' checked' : '') + (writable ? '' : ' disabled') + '>' +
          '<span class="dot ' + esc(h.status || 'unknown') + '"></span>' +
          '<span class="pick-name">' + esc(h.name) + '</span>' +
          '<span class="mono muted pick-ip">' + esc(h.ip) + ':' + (h.port || 22) + '</span>' +
          '<span class="tag">' + esc(h.group_name || '未分组') + '</span>' +
        '</label>';
      }).join('');
    }
    updateExecSelectedCount();
  }

  function updateExecSelectedCount() {
    const el = $('#exec-selected-count');
    if (el) el.textContent = '已选 ' + execState.selected.size + ' 台';
  }

  function bindExecEvents() {
    const pick = $('#exec-pick-list');
    if (pick) {
      pick.addEventListener('change', function (e) {
        const cb = e.target.closest('input[data-host-id]');
        if (!cb) return;
        const id = Number(cb.dataset.hostId);
        if (cb.checked) execState.selected.add(id);
        else execState.selected.delete(id);
        updateExecSelectedCount();
      });
    }
    const groupSel = $('#exec-group-filter');
    if (groupSel) {
      groupSel.addEventListener('change', function (e) {
        execState.groupFilter = e.target.value;
        renderPickList();
      });
    }
    const selectAll = $('#exec-select-all');
    if (selectAll) {
      selectAll.addEventListener('click', function () {
        const filterSet = execState.groupFilter ? descendantGroupSet(execState.groups, execState.groupFilter) : null;
        execState.hosts.forEach(function (h) {
          if (!filterSet || filterSet.has(h.group_name || '默认分组')) execState.selected.add(h.id);
        });
        renderPickList();
      });
    }
    const clearBtn = $('#exec-clear');
    if (clearBtn) {
      clearBtn.addEventListener('click', function () {
        execState.selected.clear();
        renderPickList();
      });
    }
    const cmdInput = $('#exec-command');
    if (cmdInput) {
      cmdInput.addEventListener('input', function (e) { execState.command = e.target.value; });
    }
    $$('.chips .chip').forEach(function (btn) {
      btn.addEventListener('click', function () {
        const ta = $('#exec-command');
        if (!ta) return;
        ta.value = btn.dataset.cmd || '';
        execState.command = ta.value;
        ta.focus();
      });
    });
    const runBtn = $('#exec-run');
    if (runBtn) runBtn.addEventListener('click', runExecCommand);

    const history = $('#exec-history');
    if (history) {
      history.addEventListener('click', async function (e) {
        const view = e.target.closest('[data-exec-view]');
        if (view) {
          showExecDetail(Number(view.dataset.execView), true);
          return;
        }
        const del = e.target.closest('[data-exec-del]');
        if (del) {
          const id = Number(del.dataset.execDel);
          const ok = await confirmDialog({ title: '删除执行记录', message: '确定删除执行记录 #' + id + ' 吗？删除后不可恢复。' });
          if (!ok) return;
          try {
            await api('/executions/' + id, { method: 'DELETE' });
            toast('执行记录已删除');
            if (execState.detail && execState.detail.id === id) {
              execState.detail = null;
              const card = $('#exec-detail-card');
              if (card) card.style.display = 'none';
              if (location.hash.indexOf('exec=') >= 0) history.replaceState(null, '', '#/exec');
            }
            loadExecHistory();
          } catch (err) { toast(err.message, 'error'); }
          return;
        }
        if (e.target.closest('#exec-prev')) {
          if (execState.page > 1) { execState.page--; loadExecHistory(); }
          return;
        }
        if (e.target.closest('#exec-next')) {
          execState.page++;
          loadExecHistory();
        }
      });
    }
  }

  async function runExecCommand() {
    const cmd = ($('#exec-command') ? $('#exec-command').value : '').trim();
    const ids = Array.from(execState.selected);
    if (!cmd) { toast('请输入要执行的命令', 'error'); return; }
    if (!ids.length) { toast('请至少选择一台目标主机', 'error'); return; }
    const btn = $('#exec-run');
    if (btn) { btn.disabled = true; btn.innerHTML = '<span class="spinner sm"></span>提交中…'; }
    try {
      const ex = await api('/exec', { method: 'POST', body: { command: cmd, host_ids: ids } });
      toast('执行任务已提交 #' + ex.id);
      execState.page = 1;
      await loadExecHistory();
      await showExecDetail(ex.id, true);
    } catch (err) {
      toast(err.message, 'error');
    }
    if (btn && document.body.contains(btn)) {
      btn.disabled = false;
      btn.innerHTML = I.play + '开始执行';
    }
  }

  async function showExecDetail(id, updateHash) {
    stopExecPoll();
    try {
      const ex = await api('/executions/' + id);
      execState.detail = ex;
      if (updateHash) {
        try { history.replaceState(null, '', '#/exec?exec=' + id); } catch (e) { /* ignore */ }
      }
      renderExecDetail();
      if (ex.status === 'running') scheduleExecPoll(id);
    } catch (err) {
      toast(err.message, 'error');
    }
  }

  function scheduleExecPoll(id) {
    stopExecPoll();
    execState.poll = setTimeout(async function () {
      execState.poll = null;
      if (!document.body.contains($('#exec-detail-card'))) return;
      try {
        const ex = await api('/executions/' + id);
        if (!execState.detail || execState.detail.id !== id) return;
        execState.detail = ex;
        renderExecDetail();
        if (ex.status === 'running') scheduleExecPoll(id);
        else loadExecHistory();
      } catch (err) {
        /* 停止轮询 */
      }
    }, 900);
  }

  function renderResultItem(r) {
    const hasOutput = r.output !== undefined && r.output !== null && r.output !== '';
    return '<div class="result-item ' + (r.success ? 'ok' : 'fail') + '">' +
      '<div class="result-head">' +
        '<div class="result-host"><span class="dot ' + (r.success ? 'online' : 'offline') + '"></span><strong>' + esc(r.host_name || ('主机 #' + r.host_id)) + '</strong><span class="mono muted">' + esc(r.ip || '') + '</span></div>' +
        '<div class="result-meta"><span class="code-pill' + (r.success ? '' : ' bad') + '">exit ' + esc(r.exit_code) + '</span><span class="muted">' + esc(r.duration_ms) + ' ms</span></div>' +
      '</div>' +
      (r.error ? '<div class="result-error">' + esc(r.error) + '</div>' : '') +
      (hasOutput ? '<pre class="term-out">' + esc(r.output) + '</pre>' : (r.error ? '' : '<div class="result-none muted">（无输出）</div>')) +
    '</div>';
  }

  function renderExecDetail() {
    const card = $('#exec-detail-card');
    if (!card) return;
    const ex = execState.detail;
    if (!ex) { card.style.display = 'none'; return; }
    card.style.display = '';
    const meta = $('#exec-detail-meta');
    if (meta) {
      meta.textContent = '#' + ex.id + ' · ' + fmtTime(ex.started_at) + ' · 操作人 ' + (ex.operator || '—') + ' · ' + (ex.source === 'schedule' ? '定时调度' : '手动执行');
    }
    const box = $('#exec-detail');
    if (!box) return;
    if (ex.status === 'running') {
      box.innerHTML = '<div class="exec-running"><span class="spinner"></span><div><strong>正在执行中…</strong><div class="muted">共 ' + ex.total + ' 台主机，命令：<span class="mono">' + esc(ex.command) + '</span></div></div></div>';
      return;
    }
    const results = ex.results || [];
    box.innerHTML =
      '<div class="exec-summary">' +
        '<div class="exec-cmd-line"><span class="exec-label">命令</span><code class="code-block">' + esc(ex.command) + '</code></div>' +
        '<div class="exec-counts">' + execPill(ex.status) +
          '<span class="muted">成功 <strong class="ok-text">' + ex.success_count + '</strong> · 失败 <strong class="bad-text">' + ex.fail_count + '</strong> · 共 ' + ex.total + ' 台 · 耗时 ' + esc(fmtExecDuration(ex)) + '</span>' +
        '</div>' +
      '</div>' +
      (results.length ? '<div class="results">' + results.map(renderResultItem).join('') + '</div>' : '<div class="muted">没有主机结果</div>');
  }

  async function loadExecHistory() {
    const container = $('#exec-history');
    if (!container) return;
    const pageSize = 8;
    let res;
    try {
      res = await api('/executions?page=' + execState.page + '&page_size=' + pageSize);
    } catch (err) {
      container.innerHTML = emptyState('alert', '加载执行历史失败', err.message);
      return;
    }
    const total = res.total || 0;
    const totalPages = Math.max(1, Math.ceil(total / pageSize));
    if (execState.page > totalPages) {
      execState.page = totalPages;
      return loadExecHistory();
    }
    const items = res.items || [];
    const totalEl = $('#exec-history-total');
    if (totalEl) totalEl.textContent = '共 ' + total + ' 条';
    if (!items.length) {
      container.innerHTML = emptyState('play', '暂无执行记录', '提交一条命令后，执行结果会出现在这里');
      return;
    }
    const writable = canWrite();
    container.innerHTML =
      '<div class="table-wrap"><table>' +
        '<thead><tr><th>#</th><th>命令</th><th>状态</th><th>结果</th><th>操作人</th><th>来源</th><th>时间</th><th class="right">操作</th></tr></thead>' +
        '<tbody>' + items.map(function (ex) {
          const active = execState.detail && execState.detail.id === ex.id;
          return '<tr' + (active ? ' class="row-active"' : '') + '>' +
            '<td class="mono">' + ex.id + '</td>' +
            '<td><div class="cmd-cell mono" title="' + esc(ex.command) + '">' + esc(ex.command) + '</div></td>' +
            '<td>' + execPill(ex.status) + '</td>' +
            '<td class="nowrap">' + (ex.total ? '<span class="ok-text">' + ex.success_count + '</span> / ' + ex.total : '—') + '</td>' +
            '<td>' + esc(ex.operator || '—') + '</td>' +
            '<td><span class="tag tag-plain">' + (ex.source === 'schedule' ? '定时' : '手动') + '</span></td>' +
            '<td class="muted nowrap">' + esc(fmtTime(ex.started_at)) + '</td>' +
            '<td class="right nowrap"><div class="row-actions">' +
              '<button class="btn ghost sm" data-exec-view="' + ex.id + '">查看</button>' +
              (writable && ex.status !== 'running' ? '<button class="icon-btn danger" data-exec-del="' + ex.id + '" title="删除">' + I.trash + '</button>' : '') +
            '</div></td>' +
          '</tr>';
        }).join('') + '</tbody>' +
      '</table></div>' +
      '<div class="pager"><span class="muted">第 ' + execState.page + ' / ' + totalPages + ' 页</span><div class="pager-btns">' +
        '<button class="btn ghost sm" id="exec-prev"' + (execState.page <= 1 ? ' disabled' : '') + '>上一页</button>' +
        '<button class="btn ghost sm" id="exec-next"' + (execState.page >= totalPages ? ' disabled' : '') + '>下一页</button>' +
      '</div></div>';
  }

  async function renderExec(root, params) {
    stopExecPoll();
    pageCleanup = function () { stopExecPoll(); };

    const [hostsRes, groupsRes] = await Promise.all([api('/hosts'), api('/groups')]);
    execState.hosts = (hostsRes.items || []).filter(function (h) { return (h.protocol || 'ssh') !== 'rdp'; });
    execState.groups = groupsRes.items || [];
    const valid = new Set(execState.hosts.map(function (h) { return h.id; }));
    Array.from(execState.selected).forEach(function (id) { if (!valid.has(id)) execState.selected.delete(id); });
    if (execState.groupFilter && !execState.groups.some(function (g) { return g.name === execState.groupFilter; })) execState.groupFilter = '';
    if (execState.page < 1) execState.page = 1;

    const rawExec = params ? params.get('exec') : null;
    const execId = rawExec && /^\d+$/.test(rawExec) ? Number(rawExec) : null;

    root.innerHTML = execPageHtml();
    bindExecEvents();
    renderPickList();
    await loadExecHistory();
    if (execId) await showExecDetail(execId, false);
  }

  /* ============================== 页面：Web 终端 ============================== */

  const termState = { hosts: [], groups: [], sessions: [], activeId: null, seq: 0, resizeHandler: null, selectedHostId: '', collapsedGroups: new Set(), treeSearch: '', viewEl: null, openTimer: null };

  function termEl(sel) {
    return termState.viewEl ? termState.viewEl.querySelector(sel) : null;
  }

  function getActiveTermSession() {
    return termState.sessions.find(function (s) { return s.id === termState.activeId; }) || null;
  }

  function termStatusMeta(sess) {
    if (!sess) return { cls: '', text: '未连接' };
    switch (sess.status) {
      case 'connecting': return { cls: 'connecting', text: '连接中…' };
      case 'connected': return { cls: 'connected', text: '已连接' };
      case 'error': return { cls: 'error', text: '连接失败' };
      case 'closed': return { cls: '', text: '已断开' };
      default: return { cls: '', text: '未连接' };
    }
  }

  function setTermStatus(kind, text) {
    const el = termEl('#term-status');
    if (el) el.className = 'term-status' + (kind && kind !== 'idle' ? ' ' + kind : '');
    const t = termEl('#term-status-text');
    if (t) {
      t.textContent = text;
      if (kind === 'connected') t.className = 'ok-text';
      else if (kind === 'error') t.className = 'bad-text';
      else t.className = '';
    }
  }

  function sendTermResizeFor(sess) {
    if (sess && sess.ws && sess.ws.readyState === WebSocket.OPEN && sess.term) {
      try {
        sess.ws.send(JSON.stringify({ type: 'resize', cols: sess.term.cols, rows: sess.term.rows }));
      } catch (e) { /* ignore */ }
    }
  }

  function fitTermSession(sess) {
    if (!sess || !sess.fit || !sess.term || !sess.pane || !sess.pane.isConnected) return;
    try { sess.fit.fit(); } catch (e) { /* ignore */ }
  }

  function renderTermTabs() {
    updateNavSessionBadges();
    const bar = termEl('#term-tabs');
    if (!bar) return;
    if (!termState.sessions.length) {
      bar.style.display = 'none';
      bar.innerHTML = '';
      return;
    }
    bar.style.display = '';
    bar.innerHTML = termState.sessions.map(function (s) {
      const active = s.id === termState.activeId;
      const meta = termStatusMeta(s);
      return '<div class="term-tab' + (active ? ' active' : '') + '" data-term-tab="' + s.id + '" title="' + esc(s.hostName + ' · ' + s.hostIp + ':' + s.hostPort) + '">' +
        '<span class="term-tab-dot ' + meta.cls + '"></span>' +
        '<span class="term-tab-name">' + esc(s.hostName) + '</span>' +
        '<button type="button" class="term-tab-close" data-term-close="' + s.id + '" title="关闭会话">' + I.x + '</button>' +
      '</div>';
    }).join('');
  }

  function updateTermChrome() {
    const active = getActiveTermSession();
    const meta = termStatusMeta(active);
    setTermStatus(meta.cls, meta.text);
    const empty = termEl('#term-empty');
    if (empty) empty.style.display = termState.sessions.length ? 'none' : '';
  }

  function disposeTermSession(sess) {
    if (!sess) return;
    if (sess.ws) {
      const ws = sess.ws;
      sess.ws = null;
      ws.onclose = null;
      ws.onmessage = null;
      ws.onerror = null;
      try { ws.close(); } catch (e) { /* ignore */ }
    }
    if (sess.term) {
      try { sess.term.dispose(); } catch (e) { /* ignore */ }
      sess.term = null;
      sess.fit = null;
    }
    if (sess.pane && sess.pane.parentNode) {
      sess.pane.parentNode.removeChild(sess.pane);
    }
  }

  function disposeTerminal() {
    termState.sessions.slice().forEach(disposeTermSession);
    termState.sessions = [];
    termState.activeId = null;
    closeSftpModal();
    if (termState.resizeHandler) {
      window.removeEventListener('resize', termState.resizeHandler);
      termState.resizeHandler = null;
    }
    if (termState.openTimer) {
      clearTimeout(termState.openTimer);
      termState.openTimer = null;
    }
    if (termState.viewEl && termState.viewEl.parentNode) {
      termState.viewEl.parentNode.removeChild(termState.viewEl);
    }
    termState.viewEl = null;
    termState.hosts = [];
    termState.groups = [];
    termState.selectedHostId = '';
    termState.collapsedGroups = new Set();
    termState.treeSearch = '';
    termState.seq = 0;
    updateNavSessionBadges();
  }

  function activateTermTab(id) {
    const sess = termState.sessions.find(function (s) { return s.id === id; });
    if (!sess) return;
    termState.activeId = id;
    termState.sessions.forEach(function (s) {
      if (s.pane) s.pane.classList.toggle('active', s.id === id);
    });
    renderTermTabs();
    updateTermChrome();
    termState.selectedHostId = String(sess.hostId);
    updateTermTreeSelection();
    requestAnimationFrame(function () {
      if (currentPage !== 'terminal') return;
      fitTermSession(sess);
      sendTermResizeFor(sess);
      if (sess.term && sess.status !== 'closed' && sess.status !== 'error') {
        sess.term.focus();
      }
    });
  }

  function closeTermTab(id) {
    const idx = termState.sessions.findIndex(function (s) { return s.id === id; });
    if (idx < 0) return;
    const sess = termState.sessions[idx];
    disposeTermSession(sess);
    termState.sessions.splice(idx, 1);
    if (termState.activeId === id) {
      termState.activeId = null;
      const next = termState.sessions[idx] || termState.sessions[idx - 1] || null;
      if (next) {
        activateTermTab(next.id);
      } else {
        renderTermTabs();
        updateTermChrome();
      }
    } else {
      renderTermTabs();
      updateTermChrome();
    }
  }

  function updateTermTreeSelection() {
    const sel = String(termState.selectedHostId || '');
    const tree = termEl('#term-tree');
    if (!tree) return;
    Array.from(tree.querySelectorAll('[data-term-pick]')).forEach(function (btn) {
      btn.classList.toggle('active', btn.dataset.termPick === sel);
    });
  }

  async function reloadTermHosts() {
    const results = await Promise.all([api('/hosts'), api('/groups')]);
    termState.hosts = (results[0].items || []).filter(function (h) { return (h.protocol || 'ssh') !== 'rdp'; });
    termState.groups = results[1].items || [];
  }

  function renderTermHostTree() {
    const tree = termEl('#term-tree');
    if (!tree) return;
    const kw = String(termState.treeSearch || '').trim().toLowerCase();
    const hosts = termState.hosts || [];
    if (!hosts.length) {
      tree.innerHTML = '<div class="term-tree-empty">还没有主机资产<br>请先在「主机资产」中添加主机</div>';
      return;
    }
    const hostRow = function (h, showGroup) {
      const sel = String(h.id) === String(termState.selectedHostId);
      const osMeta = hostOSMeta(h);
      const sub = esc(h.ip) + ':' + (h.port || 22) + (showGroup && h.group_name ? ' · ' + esc(h.group_name) : '');
      return '<button type="button" class="term-tree-host' + (sel ? ' active' : '') + '" data-term-pick="' + h.id + '" title="' + esc(h.name + ' · ' + h.ip + ':' + (h.port || 22)) + '">' +
        '<span class="host-os-icon term-tree-os-icon os-' + osMeta.key + '" title="' + esc(osMeta.label) + '">' + osMeta.icon + '</span>' +
        '<span class="term-tree-hostmain">' +
          '<span class="term-tree-hostname">' + esc(h.name) + '</span>' +
          '<span class="term-tree-hostip">' + sub + '</span>' +
        '</span>' +
        '<span class="dot ' + esc(h.status || 'unknown') + '"></span>' +
      '</button>';
    };
    if (kw) {
      const matched = hosts.filter(function (h) {
        return [h.name, h.ip, h.group_name, h.tags, h.os].some(function (v) {
          return String(v || '').toLowerCase().indexOf(kw) >= 0;
        });
      });
      tree.innerHTML = matched.length
        ? matched.map(function (h) { return '<div class="term-tree-hostrow">' + hostRow(h, true) + '</div>'; }).join('')
        : '<div class="term-tree-empty">没有匹配的主机</div>';
      return;
    }

    const byGroup = new Map();
    hosts.forEach(function (h) {
      const g = h.group_name || '默认分组';
      if (!byGroup.has(g)) byGroup.set(g, []);
      byGroup.get(g).push(h);
    });
    const flatGroups = flattenGroups(termState.groups || []);
    const nodeByName = new Map();
    const nodeById = new Map();
    flatGroups.forEach(function (g) {
      const node = { id: g.id, name: g.name, parentId: g.parent_id && g.parent_id > 0 ? g.parent_id : null, children: [], hosts: byGroup.get(g.name) || [] };
      nodeByName.set(g.name, node);
      if (node.id > 0) nodeById.set(node.id, node);
    });
    const roots = [];
    nodeByName.forEach(function (node) {
      const p = node.parentId ? nodeById.get(node.parentId) : null;
      if (p) p.children.push(node); else roots.push(node);
    });
    byGroup.forEach(function (list, name) {
      if (nodeByName.has(name)) return;
      const node = { id: 0, name: name, parentId: null, children: [], hosts: list };
      nodeByName.set(name, node);
      roots.push(node);
    });
    function countSubtree(node) {
      let total = node.hosts.length;
      node.children.forEach(function (c) { total += countSubtree(c); });
      node.total = total;
      return total;
    }
    function renderNode(node, depth) {
      countSubtree(node);
      if (node.total === 0) return '';
      const collapsed = termState.collapsedGroups.has(node.name);
      let body = '';
      if (!collapsed) {
        body = '<div class="term-tree-groupbody">' +
          node.children.map(function (c) { return renderNode(c, depth + 1); }).join('') +
          node.hosts.map(function (h) {
            return '<div class="term-tree-hostrow" style="padding-left:' + (18 + depth * 14) + 'px">' + hostRow(h, false) + '</div>';
          }).join('') +
        '</div>';
      }
      return '<div class="term-tree-node">' +
        '<div class="term-tree-group" data-term-group="' + esc(node.name) + '" style="padding-left:' + (6 + depth * 14) + 'px">' +
          '<span class="term-tree-chevron' + (collapsed ? ' collapsed' : '') + '">' + I.chevronDown + '</span>' +
          '<span class="term-tree-folder">' + I.folder + '</span>' +
          '<span class="term-tree-groupname">' + esc(node.name) + '</span>' +
          '<span class="term-tree-count">' + node.total + '</span>' +
        '</div>' + body +
      '</div>';
    }
    tree.innerHTML = roots.map(function (n) { return renderNode(n, 0); }).join('') || '<div class="term-tree-empty">暂无可用主机</div>';
  }

  function chooseTerminalAccount(host, actionLabel) {
    return new Promise(function (resolve) {
      const accounts = host.accounts || [];
      let settled = false;
      const done = function (value) { if (!settled) { settled = true; resolve(value); } };
      const body = '<div class="form-grid"><div class="field full"><label>登录账号</label><div style="display:flex;flex-direction:column;gap:9px">' +
        accounts.map(function (account) {
          return '<label class="check-line"><input type="radio" name="term-login-account" value="' + account.account_id + '"' + (account.is_default ? ' checked' : '') + '> ' +
            esc(account.name) + '（' + esc(account.username) + ' · ' + (account.auth_type === 'key' ? 'SSH 私钥' : '密码') + '）' + (account.is_default ? ' · 默认' : '') + '</label>';
        }).join('') +
        '</div><div class="hint">管理员可以使用主机绑定的任意账号；操作员仅使用默认账号。</div></div></div>';
      openModal({
        title: '选择登录账号 · ' + host.name,
        body: body,
        okText: actionLabel || '打开终端',
        onOk: async function () {
          const checked = document.querySelector('input[name="term-login-account"]:checked');
          if (!checked) { toast('请选择登录账号', 'error'); return false; }
          done(Number(checked.value));
          return true;
        },
        onClose: function () { done(0); }
      });
    });
  }

  function openTermSession(hostId, accountId) {
    hostId = String(hostId || '');
    if (!hostId) { toast('请先选择目标主机', 'error'); return; }
    const host = (termState.hosts || []).find(function (h) { return String(h.id) === hostId; });
    if (!host) { toast('主机不存在', 'error'); return; }
    if (!window.Terminal || !window.FitAddon || !window.FitAddon.FitAddon) {
      toast('终端组件加载失败', 'error');
      return;
    }
    const accounts = host.accounts || [];
    const requestedAccountID = Number(accountId) || 0;
    if (!requestedAccountID && accounts.length > 1 && state.user && state.user.role === 'admin') {
      chooseTerminalAccount(host).then(function (picked) {
        if (picked) openTermSession(hostId, picked);
      });
      return;
    }
    const sessionAccountID = requestedAccountID || Number(host.account_id) || 0;

    // 同一主机已有进行中的会话则直接切换；已结束的旧会话关闭后重新打开
    const existing = termState.sessions.find(function (s) { return String(s.hostId) === hostId && Number(s.accountId || 0) === sessionAccountID; });
    if (existing) {
      const alive = existing.ws && existing.ws.readyState !== WebSocket.CLOSING && existing.ws.readyState !== WebSocket.CLOSED && existing.status !== 'closed' && existing.status !== 'error';
      if (alive) {
        activateTermTab(existing.id);
        return;
      }
      closeTermTab(existing.id);
    }

    const panes = termEl('#term-panes');
    if (!panes) return;
    const sessId = 't' + (++termState.seq);
    const pane = document.createElement('div');
    pane.className = 'term-pane active';
    pane.dataset.termPane = sessId;
    panes.appendChild(pane);

    const term = new Terminal({
      cursorBlink: true,
      fontSize: 13.5,
      fontFamily: 'Menlo, Monaco, Consolas, "Liberation Mono", monospace',
      scrollback: 5000,
      theme: {
        background: '#0b1220',
        foreground: '#dbe4f3',
        cursor: '#8ea2ff',
        cursorAccent: '#0b1220',
        selectionBackground: 'rgba(79,110,247,0.40)'
      }
    });
    const fit = new FitAddon.FitAddon();
    term.loadAddon(fit);
    term.open(pane);
    try { fit.fit(); } catch (e) { /* ignore */ }

    const sess = {
      id: sessId,
      hostId: hostId,
      hostName: host.name,
      hostIp: host.ip,
      hostPort: host.port || 22,
      accountId: sessionAccountID,
      term: term,
      fit: fit,
      ws: null,
      pane: pane,
      status: 'connecting'
    };
    termState.sessions.push(sess);
    termState.activeId = sessId;
    termState.sessions.forEach(function (s) {
      if (s.id !== sessId && s.pane) s.pane.classList.remove('active');
    });
    termState.selectedHostId = hostId;
    updateTermTreeSelection();

    term.onData(function (data) {
      if (sess.ws && sess.ws.readyState === WebSocket.OPEN) {
        sess.ws.send(JSON.stringify({ type: 'input', data: data }));
      }
    });

    const proto = location.protocol === 'https:' ? 'wss' : 'ws';
    const qs = new URLSearchParams({
      host_id: hostId,
      token: state.token,
      cols: String(term.cols),
      rows: String(term.rows)
    });
    if (sessionAccountID) qs.set('account_id', String(sessionAccountID));
    let ws;
    try {
      ws = new WebSocket(proto + '://' + location.host + '/api/terminal?' + qs.toString());
    } catch (err) {
      term.writeln('\r\n\x1b[31m无法创建 WebSocket 连接\x1b[0m');
      sess.status = 'error';
      renderTermTabs();
      updateTermChrome();
      return;
    }
    sess.ws = ws;
    renderTermTabs();
    updateTermChrome();
    requestAnimationFrame(function () {
      fitTermSession(sess);
      sendTermResizeFor(sess);
      term.focus();
    });

    ws.onmessage = function (ev) {
      let msg;
      try { msg = JSON.parse(ev.data); } catch (e) { return; }
      if (msg.type === 'output') {
        term.write(msg.data || '');
      } else if (msg.type === 'ready') {
        sess.status = 'connected';
        renderTermTabs();
        updateTermChrome();
        if (termState.activeId === sess.id) {
          term.focus();
          sendTermResizeFor(sess);
        }
      } else if (msg.type === 'error') {
        term.writeln('\r\n\x1b[31m' + (msg.msg || '连接失败') + '\x1b[0m');
        sess.status = 'error';
        renderTermTabs();
        updateTermChrome();
        toast(msg.msg || '终端连接失败', 'error');
      } else if (msg.type === 'exit') {
        if (msg.msg) term.writeln('\r\n\x1b[33m' + msg.msg + '\x1b[0m');
        term.writeln('\r\n\x1b[90m[会话已结束，退出码 ' + (msg.code || 0) + ']\x1b[0m');
        sess.status = 'closed';
        renderTermTabs();
        updateTermChrome();
      }
    };
    ws.onerror = function () {
      if (sess.ws === ws && sess.status === 'connecting') {
        sess.status = 'error';
        renderTermTabs();
        updateTermChrome();
      }
    };
    ws.onclose = function () {
      if (sess.ws !== ws) return;
      sess.ws = null;
      if (sess.status === 'connecting') sess.status = 'error';
      else if (sess.status === 'connected') sess.status = 'closed';
      renderTermTabs();
      updateTermChrome();
    };
  }

  /* ============================== SFTP 文件传输 ============================== */

  const sftpState = { hostId: null, hostName: '', accountId: 0, path: '', entries: [], modal: null, uploading: false };

  function sftpFmtSize(n) {
    n = Number(n) || 0;
    if (n < 1024) return n + ' B';
    const units = ['KB', 'MB', 'GB', 'TB'];
    let v = n;
    let i = -1;
    do { v /= 1024; i++; } while (v >= 1024 && i < units.length - 1);
    return (v >= 100 ? v.toFixed(0) : v >= 10 ? v.toFixed(1) : v.toFixed(2)) + ' ' + units[i];
  }

  function sftpParentPath(p) {
    if (!p || p === '/') return '/';
    const trimmed = p.length > 1 ? p.replace(/\/+$/, '') : p;
    const idx = trimmed.lastIndexOf('/');
    return idx <= 0 ? '/' : trimmed.slice(0, idx);
  }

  function sftpRowsHtml(entries) {
    if (!entries.length) return '<div class="sftp-empty">' + I.folder + '<span>当前目录为空</span></div>';
    return '<div class="sftp-row sftp-row-head"><span>名称</span><span>大小</span><span>修改时间</span><span></span></div>' +
      entries.map(function (e) {
        const nameHtml = e.is_dir
          ? '<button type="button" class="sftp-name sftp-dir" data-sftp-dir="' + esc(e.path) + '">' + I.folder + '<span>' + esc(e.name) + '</span></button>'
          : '<span class="sftp-name">' + I.file + '<span>' + esc(e.name) + '</span></span>';
        const actionHtml = e.is_dir
          ? ''
          : '<button type="button" class="btn ghost sm" data-sftp-download="' + esc(e.path) + '">' + I.download + '下载</button>';
        return '<div class="sftp-row">' +
          nameHtml +
          '<span class="sftp-size">' + (e.is_dir ? '—' : sftpFmtSize(e.size)) + '</span>' +
          '<span class="sftp-time">' + fmtTime(e.mod_time) + '</span>' +
          '<span class="sftp-actions">' + actionHtml + '</span>' +
        '</div>';
      }).join('');
  }

  function sftpModalEl() {
    return sftpState.modal ? sftpState.modal.el : null;
  }

  function setSftpListHtml(html) {
    const el = sftpModalEl();
    const list = el && el.querySelector('#sftp-list');
    if (list) list.innerHTML = html;
  }

  async function loadSftpDir(p) {
    if (!sftpState.hostId) return;
    const el = sftpModalEl();
    if (!el) return;
    const list = el.querySelector('#sftp-list');
    if (list) list.innerHTML = '<div class="sftp-empty"><span class="spinner sm"></span><span>加载中…</span></div>';
    const qs = new URLSearchParams({ host_id: sftpState.hostId, path: p || '' });
    if (sftpState.accountId) qs.set('account_id', String(sftpState.accountId));
    try {
      const res = await api('/sftp/list?' + qs.toString());
      if (sftpModalEl() !== el) return;
      sftpState.path = res.path || '/';
      sftpState.entries = res.entries || [];
      const input = el.querySelector('#sftp-path');
      if (input) input.value = sftpState.path;
      setSftpListHtml(sftpRowsHtml(sftpState.entries));
      const count = el.querySelector('#sftp-count');
      if (count) count.textContent = sftpState.entries.length + ' 项';
    } catch (err) {
      if (sftpModalEl() !== el) return;
      setSftpListHtml('<div class="sftp-empty sftp-error">' + I.alert + '<span>' + esc((err && err.message) || '读取目录失败') + '</span></div>');
    }
  }

  async function downloadSftpFile(remotePath, btn) {
    if (!sftpState.hostId) return;
    const original = btn ? btn.innerHTML : '';
    if (btn) {
      btn.disabled = true;
      btn.innerHTML = '<span class="spinner sm"></span>下载中';
    }
    try {
      const qs = new URLSearchParams({ host_id: sftpState.hostId, path: remotePath });
      if (sftpState.accountId) qs.set('account_id', String(sftpState.accountId));
      const res = await fetch('/api/sftp/download?' + qs.toString(), {
        headers: { Authorization: 'Bearer ' + state.token }
      });
      if (!res.ok) {
        let msg = '下载失败（HTTP ' + res.status + '）';
        try {
          const data = await res.json();
          if (data && data.error) msg = data.error;
        } catch (e) { /* ignore */ }
        if (res.status === 401) logout(false);
        throw new Error(msg);
      }
      const blob = await res.blob();
      let name = String(remotePath || '').split('/').pop() || 'download';
      const cd = res.headers.get('Content-Disposition') || '';
      const star = /filename\*=([^;]+)/i.exec(cd);
      const plain = /filename="([^"]+)"/i.exec(cd);
      if (star) {
        const v = star[1].trim().replace(/^UTF-8''/i, '').replace(/^"|"$/g, '');
        try { name = decodeURIComponent(v); } catch (e) { /* ignore */ }
      } else if (plain) {
        name = plain[1];
      }
      const url = URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      a.download = name;
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(function () { URL.revokeObjectURL(url); }, 1500);
      toast('已开始下载：' + name);
    } catch (err) {
      toast((err && err.message) || '下载失败', 'error');
    } finally {
      if (btn && document.body.contains(btn)) {
        btn.disabled = false;
        btn.innerHTML = original;
      }
    }
  }

  async function uploadSftpFiles(files) {
    if (!sftpState.hostId || !files || !files.length || sftpState.uploading) return;
    const el = sftpModalEl();
    if (!el) return;
    const status = el.querySelector('#sftp-upload-status');
    const hostId = sftpState.hostId;
    const dir = sftpState.path || '/';
    const total = files.length;
    let okCount = 0;
    sftpState.uploading = true;
    try {
      for (let i = 0; i < total; i++) {
        const file = files[i];
        if (status) status.textContent = '上传中 ' + (i + 1) + '/' + total + '：' + file.name;
        const fd = new FormData();
        fd.append('host_id', hostId);
        if (sftpState.accountId) fd.append('account_id', String(sftpState.accountId));
        fd.append('path', dir);
        fd.append('file', file, file.name);
        let res;
        try {
          res = await fetch('/api/sftp/upload', {
            method: 'POST',
            headers: { Authorization: 'Bearer ' + state.token },
            body: fd
          });
        } catch (e) {
          throw new Error('网络请求失败，请确认服务已启动');
        }
        let data = {};
        try { data = await res.json(); } catch (e) { data = {}; }
        if (!res.ok) {
          if (res.status === 401) logout(false);
          throw new Error((data && data.error) || ('上传失败（HTTP ' + res.status + '）'));
        }
        okCount++;
      }
      toast('已上传 ' + okCount + ' 个文件');
    } catch (err) {
      if (okCount) toast('已完成 ' + okCount + '/' + total + ' 个文件', 'info');
      toast((err && err.message) || '上传失败', 'error');
    } finally {
      sftpState.uploading = false;
      if (status) status.textContent = '';
      const cur = sftpModalEl();
      if (cur && cur === el && sftpState.hostId === hostId) loadSftpDir(sftpState.path || dir);
    }
  }

  function closeSftpModal() {
    if (sftpState.modal) {
      try { sftpState.modal.close(); } catch (e) { /* ignore */ }
    }
    sftpState.modal = null;
    sftpState.hostId = null;
    sftpState.accountId = 0;
    sftpState.uploading = false;
  }

  function openSftpModal() {
    const active = getActiveTermSession();
    const hostId = termState.selectedHostId || (active ? active.hostId : '');
    if (!hostId) { toast('请先选择目标主机', 'error'); return; }
    const host = (termState.hosts || []).find(function (h) { return String(h.id) === String(hostId); });
    const hostName = host ? host.name : ('#' + hostId);
    if (sftpState.modal) closeSftpModal();
    sftpState.hostId = hostId;
    sftpState.hostName = hostName;
    sftpState.accountId = active && String(active.hostId) === String(hostId) ? Number(active.accountId) || 0 : (host ? Number(host.account_id) || 0 : 0);
    sftpState.path = '';
    sftpState.entries = [];

    const body =
      '<div class="sftp-panel">' +
        '<div class="sftp-toolbar">' +
          '<div class="sftp-path-box">' +
            '<button type="button" class="btn ghost sm" id="sftp-up" title="返回上级目录">' + I.arrowUp + '</button>' +
            '<input class="input" id="sftp-path" placeholder="远程目录，例如 /var/log" autocomplete="off" spellcheck="false">' +
            '<button type="button" class="btn ghost sm" id="sftp-go">前往</button>' +
          '</div>' +
          '<div class="sftp-toolbar-actions">' +
            '<button type="button" class="btn ghost sm" id="sftp-refresh">' + I.refresh + '刷新</button>' +
            '<label class="btn primary sm sftp-upload-btn" for="sftp-file-input">' + I.upload + '上传文件</label>' +
            '<input type="file" id="sftp-file-input" multiple hidden>' +
          '</div>' +
        '</div>' +
        '<div class="sftp-meta"><span class="muted">通过 SSH 以 SFTP 浏览远程文件，点击文件夹进入目录</span><span id="sftp-count"></span><span id="sftp-upload-status"></span></div>' +
        '<div class="sftp-list" id="sftp-list"></div>' +
      '</div>';

    sftpState.modal = openModal({
      title: 'SFTP 文件传输 · ' + hostName,
      body: body,
      hideOk: true,
      cancelText: '关闭',
      wide: true,
      onClose: function () {
        sftpState.modal = null;
        sftpState.hostId = null;
        sftpState.uploading = false;
      }
    });
    const el = sftpModalEl();
    if (!el) return;
    const pathInput = el.querySelector('#sftp-path');
    const go = function () { loadSftpDir(pathInput ? pathInput.value.trim() : sftpState.path); };
    const goBtn = el.querySelector('#sftp-go');
    if (goBtn) goBtn.addEventListener('click', go);
    if (pathInput) {
      pathInput.addEventListener('keydown', function (e) {
        if (e.key === 'Enter') {
          e.preventDefault();
          e.stopPropagation();
          go();
        }
      });
    }
    const upBtn = el.querySelector('#sftp-up');
    if (upBtn) upBtn.addEventListener('click', function () { loadSftpDir(sftpParentPath(sftpState.path)); });
    const refreshBtn = el.querySelector('#sftp-refresh');
    if (refreshBtn) refreshBtn.addEventListener('click', function () { loadSftpDir(sftpState.path); });
    const fileInput = el.querySelector('#sftp-file-input');
    if (fileInput) {
      fileInput.addEventListener('change', function () {
        const files = Array.from(fileInput.files || []);
        fileInput.value = '';
        uploadSftpFiles(files);
      });
    }
    const list = el.querySelector('#sftp-list');
    if (list) {
      list.addEventListener('click', function (e) {
        const dirBtn = e.target.closest('[data-sftp-dir]');
        if (dirBtn) { loadSftpDir(dirBtn.dataset.sftpDir); return; }
        const dlBtn = e.target.closest('[data-sftp-download]');
        if (dlBtn) downloadSftpFile(dlBtn.dataset.sftpDownload, dlBtn);
      });
    }
    loadSftpDir('');
  }

  async function renderTerminal(root, params) {
    const preset = params ? params.get('host') : null;
    if (termState.openTimer) {
      clearTimeout(termState.openTimer);
      termState.openTimer = null;
    }

    // 首次进入构建页面；之后切换返回时复用同一个 DOM，保留 xterm 实例与终端会话。
    if (!termState.viewEl) {
      root.innerHTML =
        '<div class="card terminal-card">' +
          '<div class="terminal-layout">' +
            '<aside class="term-sidebar">' +
              '<div class="term-sidebar-head">' +
                '<div class="term-sidebar-title">' + I.folder + '<span>主机目录</span></div>' +
                '<button type="button" class="icon-btn" id="term-tree-refresh" title="刷新主机目录">' + I.refresh + '</button>' +
              '</div>' +
              '<div class="term-sidebar-search">' + I.search + '<input class="input input-sm" id="term-tree-search" placeholder="搜索主机 / IP / 分组" autocomplete="off"></div>' +
              '<div class="term-tree" id="term-tree"></div>' +
            '</aside>' +
            '<div class="term-main">' +
              '<div class="terminal-bar">' +
                '<div class="terminal-target">' +
                  '<button class="btn ghost" id="term-sftp" type="button" title="通过 SFTP 上传或下载文件">' + I.folder + '文件传输</button>' +
                  '<span class="term-bar-hint">在左侧目录中点击主机即可打开终端会话，可同时打开多台</span>' +
                '</div>' +
                '<div class="term-status" id="term-status"><span class="dot"></span><span id="term-status-text">未连接</span></div>' +
              '</div>' +
              '<div class="terminal-tabs" id="term-tabs" style="display:none"></div>' +
              '<div class="terminal-stage">' +
                '<div class="terminal-empty" id="term-empty">' + I.terminal + '<div>点击左侧目录中的主机，即可打开交互式 SSH 终端</div><div class="muted">支持同时连接多台主机，每个会话显示在独立标签页中；切换页面不会断开，仅在手动关闭或空闲超时后断开；窗口大小自动同步，支持 vim、top 等全屏程序</div></div>' +
                '<div class="term-panes" id="term-panes"></div>' +
              '</div>' +
            '</div>' +
          '</div>' +
        '</div>';
      termState.viewEl = root.firstElementChild;
      const view = termState.viewEl;

      view.querySelector('#term-tree-search').addEventListener('input', function (e) {
        termState.treeSearch = e.target.value;
        renderTermHostTree();
      });
      view.querySelector('#term-tree-refresh').addEventListener('click', async function () {
        try {
          await reloadTermHosts();
          renderTermHostTree();
          renderTermTabs();
          updateTermChrome();
          toast('主机目录已刷新', 'info');
        } catch (err) {
          toast(err.message, 'error');
        }
      });
      view.querySelector('#term-tree').addEventListener('click', function (e) {
        const groupEl = e.target.closest('[data-term-group]');
        if (groupEl) {
          const name = groupEl.dataset.termGroup;
          if (termState.collapsedGroups.has(name)) termState.collapsedGroups.delete(name);
          else termState.collapsedGroups.add(name);
          renderTermHostTree();
          return;
        }
        const hostEl = e.target.closest('[data-term-pick]');
        if (hostEl) {
          openTermSession(String(hostEl.dataset.termPick));
        }
      });
      view.querySelector('#term-sftp').addEventListener('click', openSftpModal);
      view.querySelector('#term-tabs').addEventListener('click', function (e) {
        const closeBtn = e.target.closest('[data-term-close]');
        if (closeBtn) {
          e.stopPropagation();
          closeTermTab(closeBtn.dataset.termClose);
          return;
        }
        const tab = e.target.closest('[data-term-tab]');
        if (tab) activateTermTab(tab.dataset.termTab);
      });
      termState.resizeHandler = debounce(function () {
        if (currentPage !== 'terminal') return;
        const active = getActiveTermSession();
        if (!active) return;
        fitTermSession(active);
        sendTermResizeFor(active);
      }, 150);
      window.addEventListener('resize', termState.resizeHandler);
    } else {
      root.innerHTML = '';
      root.appendChild(termState.viewEl);
    }

    try {
      await reloadTermHosts();
    } catch (err) {
      throw err;
    }

    const hostExists = function (id) {
      return (termState.hosts || []).some(function (h) { return String(h.id) === String(id); });
    };
    const active = getActiveTermSession();
    let selected = String(termState.selectedHostId || '');
    if (!hostExists(selected) && active && hostExists(active.hostId)) selected = String(active.hostId);
    if (!hostExists(selected)) selected = '';
    termState.selectedHostId = selected;

    const searchInput = termEl('#term-tree-search');
    if (searchInput) searchInput.value = termState.treeSearch || '';

    const validPreset = preset && hostExists(preset);
    if (validPreset) {
      termState.selectedHostId = String(preset);
    }
    renderTermHostTree();
    renderTermTabs();
    updateTermChrome();
    updateTermTreeSelection();

    if (validPreset) {
      termState.openTimer = setTimeout(function () {
        termState.openTimer = null;
        if (currentPage !== 'terminal') return;
        openTermSession(String(preset));
      }, 40);
    } else if (active) {
      requestAnimationFrame(function () {
        if (currentPage !== 'terminal') return;
        fitTermSession(active);
        sendTermResizeFor(active);
      });
    }
  }

  /* ============================== 页面：定时任务 ============================== */

  let cronCache = { tasks: [], hosts: [], groups: [] };

  function cronTargetLabel(t) {
    if (t.target_type === 'hosts') {
      const n = String(t.target_value || '').split(',').filter(Boolean).length;
      return '<span class="tag">' + n + ' 台主机</span>';
    }
    return '<span class="tag">分组 · ' + esc(t.target_value) + '</span>';
  }

  function cronLastRun(t) {
    if (!t.last_run_at) return '<span class="muted">尚未运行</span>';
    return '<span class="muted nowrap" title="' + esc(fmtTime(t.last_run_at)) + '">' + esc(timeAgo(t.last_run_at)) + '</span> ' + (t.last_status ? execPill(t.last_status) : '');
  }

  async function renderCron(root) {
    const results = await Promise.all([api('/cron'), api('/hosts'), api('/groups')]);
    cronCache = {
      tasks: results[0].items || [],
      hosts: (results[1].items || []).filter(function (h) { return (h.protocol || 'ssh') !== 'rdp'; }),
      groups: results[2].items || []
    };
    const tasks = cronCache.tasks;
    const writable = canWrite();

    const tableHtml = tasks.length
      ? '<div class="table-wrap"><table>' +
          '<thead><tr><th>任务</th><th>Cron 表达式</th><th>执行命令</th><th>目标</th><th>启用</th><th>上次运行</th><th class="right">操作</th></tr></thead>' +
          '<tbody>' + tasks.map(function (t) {
            return '<tr>' +
              '<td><div class="cell-strong">' + esc(t.name) + '</div></td>' +
              '<td><code class="inline-code">' + esc(t.cron_expr) + '</code></td>' +
              '<td><div class="cmd-cell mono" title="' + esc(t.command) + '">' + esc(t.command) + '</div></td>' +
              '<td>' + cronTargetLabel(t) + '</td>' +
              '<td><button class="switch' + (t.enabled ? ' on' : '') + '" data-toggle-cron="' + t.id + '"' + (writable ? '' : ' disabled') + ' title="' + (t.enabled ? '点击停用' : '点击启用') + '"></button></td>' +
              '<td>' + cronLastRun(t) + '</td>' +
              '<td class="right nowrap"><div class="row-actions">' +
                (writable ? '<button class="btn ghost sm" data-run-cron="' + t.id + '">' + I.play + '执行</button>' : '') +
                (writable ? '<button class="icon-btn" data-edit-cron="' + t.id + '" title="编辑">' + I.edit + '</button>' : '') +
                (writable ? '<button class="icon-btn danger" data-del-cron="' + t.id + '" title="删除">' + I.trash + '</button>' : '') +
              '</div></td>' +
            '</tr>';
          }).join('') + '</tbody>' +
        '</table></div>'
      : emptyState('clock', '还没有定时任务', '创建任务后，平台会按 Cron 表达式自动在目标主机上执行命令');

    root.innerHTML =
      '<div class="toolbar">' +
        '<span class="muted">共 ' + tasks.length + ' 个任务，启用 ' + tasks.filter(function (t) { return t.enabled; }).length + ' 个</span>' +
        '<div class="spacer"></div>' +
        (writable
          ? '<button class="btn primary" id="btn-add-cron">' + I.plus + '新建定时任务</button>'
          : '<span class="readonly-hint">只读角色，仅可查看</span>') +
      '</div>' +
      '<div class="card">' + tableHtml + '</div>';

    const addBtn = $('#btn-add-cron');
    if (addBtn) addBtn.addEventListener('click', function () { openCronModal(null); });

    const card = root.querySelector('.card');
    if (card) {
      card.addEventListener('click', async function (e) {
        const toggle = e.target.closest('[data-toggle-cron]');
        if (toggle) {
          const id = Number(toggle.dataset.toggleCron);
          const task = cronCache.tasks.find(function (t) { return t.id === id; });
          if (!task) return;
          try {
            await api('/cron/' + id, { method: 'PUT', body: { enabled: !task.enabled } });
            toast(!task.enabled ? '任务已启用' : '任务已停用');
            refreshContent();
          } catch (err) { toast(err.message, 'error'); }
          return;
        }
        const run = e.target.closest('[data-run-cron]');
        if (run) {
          const id = Number(run.dataset.runCron);
          const old = run.innerHTML;
          run.disabled = true;
          run.innerHTML = '<span class="spinner sm"></span>执行中';
          try {
            const ex = await api('/cron/' + id + '/run', { method: 'POST' });
            toast('已触发执行 #' + ex.id);
            location.hash = '#/exec?exec=' + ex.id;
          } catch (err) {
            toast(err.message, 'error');
            run.disabled = false;
            run.innerHTML = old;
          }
          return;
        }
        const edit = e.target.closest('[data-edit-cron]');
        if (edit) {
          const task = cronCache.tasks.find(function (t) { return t.id === Number(edit.dataset.editCron); });
          if (task) openCronModal(task);
          return;
        }
        const del = e.target.closest('[data-del-cron]');
        if (del) {
          const id = Number(del.dataset.delCron);
          const task = cronCache.tasks.find(function (t) { return t.id === id; });
          if (!task) return;
          const ok = await confirmDialog({ title: '删除定时任务', message: '确定删除定时任务「' + task.name + '」吗？' });
          if (!ok) return;
          try {
            await api('/cron/' + id, { method: 'DELETE' });
            toast('定时任务已删除');
            refreshContent();
          } catch (err) { toast(err.message, 'error'); }
        }
      });
    }
  }

  function openCronModal(task) {
    const isEdit = !!task;
    const targetType = task ? task.target_type : 'group';
    const cronGroupList = flattenGroups(cronCache.groups).filter(function (g) { return g.total > 0; });
    const selectedGroup = task && task.target_type === 'group' ? task.target_value : (cronGroupList[0] ? cronGroupList[0].name : '');
    const selectedHosts = task && task.target_type === 'hosts' ? new Set(String(task.target_value).split(',').filter(Boolean)) : new Set();

    const groupOptions = cronGroupList.length
      ? cronGroupList.map(function (g) {
          return '<option value="' + esc(g.name) + '"' + (g.name === selectedGroup ? ' selected' : '') + '>' + esc(groupOptionLabel(g)) + '（' + g.total + ' 台）</option>';
        }).join('')
      : '<option value="">暂无分组，请先添加主机</option>';

    const hostRows = cronCache.hosts.length
      ? cronCache.hosts.map(function (h) {
          return '<label class="pick-row">' +
            '<input type="checkbox" name="cron-hosts" value="' + h.id + '"' + (selectedHosts.has(String(h.id)) ? ' checked' : '') + '>' +
            '<span class="dot ' + esc(h.status || 'unknown') + '"></span>' +
            '<span class="pick-name">' + esc(h.name) + '</span>' +
            '<span class="mono muted pick-ip">' + esc(h.ip) + '</span>' +
            '<span class="tag">' + esc(h.group_name || '未分组') + '</span>' +
          '</label>';
        }).join('')
      : '<div class="empty">暂无可选主机</div>';

    const body =
      '<form id="cron-form" class="form-grid" autocomplete="off">' +
        '<div class="field full"><label class="required">任务名称</label><input class="input" name="name" value="' + esc(task ? task.name : '') + '" placeholder="例如：每日凌晨清理临时文件"></div>' +
        '<div class="field"><label class="required">Cron 表达式</label><input class="input mono" name="cron_expr" value="' + esc(task ? task.cron_expr : '') + '" placeholder="*/5 * * * *"><div class="hint">标准 5 段：分 时 日 月 周<br>例：<code>*/5 * * * *</code> 每 5 分钟 · <code>0 2 * * *</code> 每天 02:00</div></div>' +
        '<div class="field"><label>目标类型</label><select class="input" name="target_type">' +
          '<option value="group"' + (targetType === 'group' ? ' selected' : '') + '>按分组</option>' +
          '<option value="hosts"' + (targetType === 'hosts' ? ' selected' : '') + '>按主机</option>' +
        '</select></div>' +
        '<div class="field full" id="cron-target-group"><label class="required">目标分组</label><select class="input" name="target_group">' + groupOptions + '</select><div class="hint">任务触发时会对该分组下的全部主机执行命令（包括之后新加入的主机）</div></div>' +
        '<div class="field full" id="cron-target-hosts" style="display:none"><label class="required">目标主机</label><div class="pick-list compact">' + hostRows + '</div></div>' +
        '<div class="field full"><label class="required">执行命令</label><textarea class="input mono" name="command" rows="4" placeholder="例如：find /tmp -type f -mtime +7 -delete">' + esc(task ? task.command : '') + '</textarea></div>' +
        '<div class="field full"><label class="check-line"><input type="checkbox" name="enabled"' + (!isEdit || task.enabled ? ' checked' : '') + '> 启用调度（保存后按表达式自动触发）</label></div>' +
      '</form>';

    openModal({
      title: isEdit ? '编辑定时任务' : '新建定时任务',
      body: body,
      okText: isEdit ? '保存修改' : '创建任务',
      wide: true,
      onOk: async function () {
        const form = $('#cron-form');
        const fd = new FormData(form);
        const tt = String(fd.get('target_type') || 'group');
        let tv = '';
        if (tt === 'group') {
          tv = String(fd.get('target_group') || '');
        } else {
          tv = Array.from(form.querySelectorAll('input[name=cron-hosts]:checked')).map(function (i) { return i.value; }).join(',');
        }
        const payload = {
          name: String(fd.get('name') || '').trim(),
          cron_expr: String(fd.get('cron_expr') || '').trim(),
          command: String(fd.get('command') || '').trim(),
          target_type: tt,
          target_value: tv,
          enabled: form.querySelector('[name=enabled]').checked
        };
        if (!payload.name) { toast('请填写任务名称', 'error'); return false; }
        if (!payload.cron_expr) { toast('请填写 Cron 表达式', 'error'); return false; }
        if (!payload.command) { toast('请填写执行命令', 'error'); return false; }
        if (tt === 'group' && !payload.target_value) { toast('请选择目标分组', 'error'); return false; }
        if (tt === 'hosts' && !payload.target_value) { toast('请至少选择一台目标主机', 'error'); return false; }
        if (isEdit) await api('/cron/' + task.id, { method: 'PUT', body: payload });
        else await api('/cron', { method: 'POST', body: payload });
        toast(isEdit ? '定时任务已更新' : '定时任务已创建');
        refreshContent();
      }
    });

    const form = $('#cron-form');
    const sel = form.querySelector('[name=target_type]');
    function syncTarget() {
      const byGroup = sel.value === 'group';
      $('#cron-target-group').style.display = byGroup ? '' : 'none';
      $('#cron-target-hosts').style.display = byGroup ? 'none' : '';
    }
    sel.addEventListener('change', syncTarget);
    syncTarget();
  }

  /* ============================== 页面：一键部署 ============================== */

  const deployState = {
    templates: [],
    runs: [],
    runPage: 1,
    runPageSize: 8,
    runTotal: 0,
    detail: null,
    poll: null,
    hosts: [],
    groups: []
  };

  const DEPLOY_STATUS_LABEL = {
    running: '运行中',
    success: '成功',
    partial: '部分成功',
    failed: '失败',
    pending: '等待中',
    skipped: '已跳过'
  };

  function fmtDurationMs(ms) {
    if (ms === null || ms === undefined || !isFinite(ms)) return '—';
    return ms < 1000 ? ms + ' ms' : (ms / 1000).toFixed(1) + ' s';
  }

  function deployPill(status) {
    const key = status || 'pending';
    const cls = (key === 'success' || key === 'failed' || key === 'running' || key === 'partial') ? key : 'disabled';
    return '<span class="pill ' + cls + '">' + esc(DEPLOY_STATUS_LABEL[key] || key) + '</span>';
  }

  function deployTypeLabel(type) {
    return type === 'docker-compose' ? 'Docker Compose' : 'Shell';
  }

  function deployTypeBadge(type) {
    const t = type === 'docker-compose' ? 'docker-compose' : 'shell';
    return '<span class="tag ' + (t === 'docker-compose' ? 'tag-indigo' : 'tag-green') + '">' + deployTypeLabel(t) + '</span>';
  }

  const COMPOSE_ACTIONS = [
    { value: 'up', label: '启动 / 更新', cmd: 'up -d' },
    { value: 'up_build', label: '构建镜像并启动', cmd: 'up -d --build' },
    { value: 'pull_up', label: '拉取最新镜像后启动', cmd: 'pull && up -d' },
    { value: 'up_force', label: '强制重建并启动', cmd: 'up -d --force-recreate' },
    { value: 'restart', label: '重启服务', cmd: 'restart' },
    { value: 'down', label: '停止并移除', cmd: 'down' }
  ];

  function composeActionMeta(action) {
    const key = String(action || 'up').trim() || 'up';
    return COMPOSE_ACTIONS.find(function (a) { return a.value === key; }) || COMPOSE_ACTIONS[0];
  }

  function composeCommandSummary(action, extraArgs) {
    const extra = String(extraArgs || '').trim();
    return composeActionMeta(action).cmd + (extra ? ' ' + extra : '');
  }

  // 与后端 detectComposeFile 保持一致：优先指定文件，其次标准文件名，最后要求唯一 YAML
  function detectComposeFileNames(composeFile, names) {
    const list = names || [];
    const specified = String(composeFile || '').trim();
    if (specified) {
      if (list.indexOf(specified) >= 0) return { name: specified, ok: true, source: 'specified' };
      return { name: specified, ok: false, source: 'specified-missing' };
    }
    const preferred = ['docker-compose.yml', 'docker-compose.yaml', 'compose.yml', 'compose.yaml'];
    for (let i = 0; i < preferred.length; i++) {
      const hit = list.find(function (n) { return n.toLowerCase() === preferred[i]; });
      if (hit) return { name: hit, ok: true, source: 'auto' };
    }
    const yamls = list.filter(function (n) { return /\.ya?ml$/i.test(n); });
    if (yamls.length === 1) return { name: yamls[0], ok: true, source: 'auto' };
    if (yamls.length > 1) return { name: '', ok: false, source: 'ambiguous' };
    return { name: '', ok: false, source: 'missing' };
  }

  function detectComposeFileTpl(tpl) {
    return detectComposeFileNames(tpl && tpl.compose_file, ((tpl && tpl.files) || []).map(function (f) { return f.name; }));
  }

  function deployTemplatesHtml() {
    const tpls = deployState.templates || [];
    const writable = canWrite();
    if (!tpls.length) return emptyState('rocket', '还没有部署模板', '点击右上角「新建部署模板」创建 Shell 或 Docker Compose 部署流程');
    return '<div class="table-wrap"><table>' +
      '<thead><tr><th>模板</th><th>类型</th><th>内容</th><th>说明</th><th>更新时间</th><th class="right">操作</th></tr></thead>' +
      '<tbody>' + tpls.map(function (t) {
        const type = t.type === 'docker-compose' ? 'docker-compose' : 'shell';
        const steps = t.steps || [];
        const files = t.files || [];
        let content = '';
        if (type === 'docker-compose') {
          const names = files.map(function (f) { return f.name; }).join('、');
          const meta = composeActionMeta(t.compose_action);
          const detected = detectComposeFileTpl(t);
          const proj = String(t.compose_project || '').trim() || ('opsdeck-' + t.id);
          const extra = String(t.compose_extra_args || '').trim();
          const mountCount = (t.compose_mounts || []).length;
          content = '<span class="tag">' + files.length + ' 个文件</span>' +
            '<span class="tag tag-indigo">' + esc(meta.cmd) + '</span>' +
            (mountCount ? '<span class="tag tag-plain">' + mountCount + ' 个挂载</span>' : '') +
            (detected.ok ? '' : '<span class="tag tag-red">' + (detected.source === 'ambiguous' ? '未指定 Compose 文件' : '缺少 Compose 文件') + '</span>') +
            (names ? '<div class="cell-sub deploy-step-names" title="' + esc(names) + '">' + esc(names) + '</div>' : '<div class="cell-sub">未上传 compose 文件</div>') +
            '<div class="cell-sub">项目 ' + esc(proj) + ' · ' + esc(meta.label) + (extra ? ' · 参数 ' + esc(extra) : '') + (detected.ok ? ' · ' + esc(detected.name) : '') + '</div>';
        } else {
          const stepNames = steps.map(function (s) { return s.name; }).join(' → ');
          content = '<span class="tag">' + (t.step_count || steps.length) + ' 步</span>' +
            (stepNames ? '<div class="cell-sub deploy-step-names" title="' + esc(stepNames) + '">' + esc(stepNames) + '</div>' : '') +
            (files.length ? '<div class="cell-sub">附带 ' + files.length + ' 个文件</div>' : '');
        }
        return '<tr>' +
          '<td><div class="cell-strong">' + esc(t.name) + '</div>' + (t.work_dir ? '<div class="cell-sub">' + esc(t.work_dir) + '</div>' : '') + '</td>' +
          '<td>' + deployTypeBadge(type) + '</td>' +
          '<td>' + content + '</td>' +
          '<td><div class="detail-cell">' + (t.description ? esc(t.description) : '<span class="muted">—</span>') + '</div></td>' +
          '<td class="muted nowrap">' + esc(fmtTime(t.updated_at)) + '</td>' +
          '<td class="right nowrap"><div class="row-actions">' +
            (writable ? '<button class="btn primary sm" data-deploy-start="' + t.id + '">' + I.rocket + '部署</button>' : '') +
            (writable ? '<button class="icon-btn" data-deploy-edit="' + t.id + '" title="编辑">' + I.edit + '</button>' : '') +
            (writable ? '<button class="icon-btn danger" data-deploy-del-tpl="' + t.id + '" title="删除">' + I.trash + '</button>' : '') +
          '</div></td>' +
        '</tr>';
      }).join('') + '</tbody>' +
    '</table></div>';
  }

  function renderDeployHistory() {
    const container = $('#deploy-history');
    if (!container) return;
    const runs = deployState.runs || [];
    const writable = canWrite();
    const page = deployState.runPage || 1;
    const pageSize = deployState.runPageSize || 8;
    const total = deployState.runTotal || 0;
    const totalPages = Math.max(1, Math.ceil(total / pageSize));
    const totalEl = $('#deploy-runs-total');
    if (totalEl) totalEl.textContent = '共 ' + total + ' 次';
    if (!runs.length) {
      container.innerHTML = emptyState('rocket', '暂无部署记录', '点击部署模板右侧的「部署」按钮开始一键部署');
      return;
    }
    container.innerHTML =
      '<div class="table-wrap"><table>' +
        '<thead><tr><th>#</th><th>模板</th><th>状态</th><th>主机结果</th><th>操作人</th><th>开始时间</th><th class="right">操作</th></tr></thead>' +
        '<tbody>' + runs.map(function (run) {
          const active = deployState.detail && deployState.detail.id === run.id;
          return '<tr' + (active ? ' class="row-active"' : '') + '>' +
            '<td class="mono">' + run.id + '</td>' +
            '<td><div class="cell-strong">' + esc(run.template_name) + '</div><div class="cell-sub">模板 #' + run.template_id + '</div></td>' +
            '<td>' + deployPill(run.status) + '</td>' +
            '<td class="nowrap">' + (run.total ? '<span class="ok-text">' + run.success_count + '</span> / ' + run.total : '—') + '</td>' +
            '<td>' + esc(run.operator || '—') + '</td>' +
            '<td class="muted nowrap">' + esc(fmtTime(run.started_at)) + '</td>' +
            '<td class="right nowrap"><div class="row-actions">' +
              '<button class="btn ghost sm" data-deploy-view="' + run.id + '">查看</button>' +
              (writable && run.status !== 'running' ? '<button class="icon-btn danger" data-deploy-del-run="' + run.id + '" title="删除">' + I.trash + '</button>' : '') +
            '</div></td>' +
          '</tr>';
        }).join('') + '</tbody>' +
      '</table></div>' +
      '<div class="pager"><span class="muted">第 ' + page + ' / ' + totalPages + ' 页</span><div class="pager-btns">' +
        '<button class="btn ghost sm" data-deploy-prev' + (page <= 1 ? ' disabled' : '') + '>上一页</button>' +
        '<button class="btn ghost sm" data-deploy-next' + (page >= totalPages ? ' disabled' : '') + '>下一页</button>' +
      '</div></div>';
  }

  function deployStepResultHtml(s) {
    const status = s.status || (s.success ? 'success' : 'pending');
    return '<div class="deploy-step deploy-step-' + esc(status) + '">' +
      '<div class="deploy-step-head">' +
        '<span class="deploy-step-dot"></span>' +
        '<span class="deploy-step-name">' + esc(s.name || '步骤') + '</span>' +
        deployPill(status) +
        ((status === 'success' || status === 'failed') ? '<span class="code-pill' + (status === 'success' ? '' : ' bad') + '">exit ' + esc(s.exit_code) + '</span>' : '') +
        (s.duration_ms ? '<span class="muted">' + esc(fmtDurationMs(s.duration_ms)) + '</span>' : '') +
      '</div>' +
      '<div class="deploy-step-cmd mono">' + esc(s.command || '') + '</div>' +
      (s.error ? '<div class="result-error">' + esc(s.error) + '</div>' : '') +
      (s.output ? '<pre class="term-out">' + esc(s.output) + '</pre>' : '') +
    '</div>';
  }

  function deployHostResultHtml(r) {
    const status = r.status || 'pending';
    const dotCls = status === 'success' ? 'online' : status === 'failed' ? 'offline' : 'unknown';
    return '<div class="deploy-host deploy-host-' + esc(status) + '">' +
      '<div class="result-head">' +
        '<div class="result-host"><span class="dot ' + dotCls + '"></span><strong>' + esc(r.host_name || ('主机 #' + r.host_id)) + '</strong><span class="mono muted">' + esc(r.ip || '') + '</span></div>' +
        '<div class="result-meta">' + deployPill(status) + (r.duration_ms ? '<span class="muted">' + esc(fmtDurationMs(r.duration_ms)) + '</span>' : '') + '</div>' +
      '</div>' +
      (r.work_dir ? '<div class="deploy-host-dir mono">工作目录：' + esc(r.work_dir) + '</div>' : '') +
      (r.error ? '<div class="result-error">' + esc(r.error) + '</div>' : '') +
      '<div class="deploy-host-steps">' +
        ((r.steps || []).length ? r.steps.map(deployStepResultHtml).join('') : '<div class="muted">无步骤信息</div>') +
      '</div>' +
    '</div>';
  }

  function renderDeployDetail() {
    const card = $('#deploy-detail-card');
    if (!card) return;
    const run = deployState.detail;
    if (!run) { card.style.display = 'none'; return; }
    card.style.display = '';
    const meta = $('#deploy-detail-meta');
    if (meta) meta.textContent = '#' + run.id + ' · 模板「' + run.template_name + '」· ' + fmtTime(run.started_at) + ' · 操作人 ' + (run.operator || '—');
    const box = $('#deploy-detail');
    if (!box) return;
    const results = run.results || [];
    const running = run.status === 'running';
    let duration = null;
    if (run.finished_at) {
      const ms = new Date(run.finished_at).getTime() - new Date(run.started_at).getTime();
      if (isFinite(ms) && ms >= 0) duration = ms;
    }
    box.innerHTML =
      '<div class="exec-summary">' +
        '<div class="exec-counts">' + deployPill(run.status) +
          '<span class="muted">成功 <strong class="ok-text">' + run.success_count + '</strong> · 失败 <strong class="bad-text">' + run.fail_count + '</strong> · 共 ' + run.total + ' 台' +
            (duration !== null ? ' · 总耗时 ' + esc(fmtDurationMs(duration)) : '') + '</span>' +
        '</div>' +
        (running ? '<div class="hint-inline">部署进行中，页面会实时刷新各主机的步骤进度…</div>' : '') +
      '</div>' +
      (results.length ? '<div class="results">' + results.map(deployHostResultHtml).join('') + '</div>' : '<div class="muted">没有主机结果</div>');
  }

  function stopDeployPoll() {
    if (deployState.poll) {
      clearTimeout(deployState.poll);
      deployState.poll = null;
    }
  }

  function scheduleDeployPoll(id) {
    stopDeployPoll();
    deployState.poll = setTimeout(async function () {
      deployState.poll = null;
      if (!document.body.contains($('#deploy-detail-card'))) return;
      try {
        const run = await api('/deploy/runs/' + id);
        if (!deployState.detail || deployState.detail.id !== id) return;
        deployState.detail = run;
        renderDeployDetail();
        if (run.status === 'running') {
          scheduleDeployPoll(id);
        } else {
          loadDeployRuns(deployState.runPage || 1);
        }
      } catch (err) {
        /* 停止轮询 */
      }
    }, 1000);
  }

  async function loadDeployRuns(page) {
    const container = $('#deploy-history');
    if (!container) return;
    const pageSize = deployState.runPageSize || 8;
    let res;
    try {
      res = await api('/deploy/runs?page=' + page + '&page_size=' + pageSize);
    } catch (err) {
      container.innerHTML = emptyState('alert', '加载部署记录失败', err.message);
      return;
    }
    const total = res.total || 0;
    const totalPages = Math.max(1, Math.ceil(total / pageSize));
    if (page > totalPages) {
      page = totalPages;
    }
    deployState.runPage = page;
    deployState.runs = res.items || [];
    deployState.runTotal = total;
    renderDeployHistory();
  }

  async function showDeployRun(id, updateHash) {
    stopDeployPoll();
    try {
      const run = await api('/deploy/runs/' + id);
      deployState.detail = run;
      if (updateHash) {
        try { history.replaceState(null, '', '#/deploy?run=' + id); } catch (e) { /* ignore */ }
      }
      renderDeployDetail();
      renderDeployHistory();
      if (run.status === 'running') scheduleDeployPoll(id);
    } catch (err) {
      toast(err.message || '加载部署记录失败', 'error');
    }
  }

  function deployStepEditorHtml(step, idx) {
    step = step || {};
    return '<div class="deploy-step-row" data-step>' +
      '<div class="deploy-step-head">' +
        '<span class="deploy-step-badge">步骤 <span class="deploy-step-no">' + (idx + 1) + '</span></span>' +
        '<input class="input deploy-step-name-input" data-step-name value="' + esc(step.name || '') + '" placeholder="步骤名称（可选）">' +
        '<div class="deploy-step-tools">' +
          '<button type="button" class="icon-btn" data-move-step="up" title="上移步骤">' + I.arrowUp + '</button>' +
          '<button type="button" class="icon-btn" data-move-step="down" title="下移步骤">' + I.arrowDown + '</button>' +
          '<button type="button" class="icon-btn danger" data-remove-step title="删除步骤">' + I.trash + '</button>' +
        '</div>' +
      '</div>' +
      '<div class="deploy-step-command-wrap">' +
        '<div class="deploy-step-command-head"><span>Shell 命令</span><span data-step-lines>0 行</span></div>' +
        '<textarea class="input mono deploy-step-textarea" data-step-command rows="3" spellcheck="false" placeholder="支持多行 Shell 命令，例如：&#10;set -e&#10;systemctl restart nginx&#10;nginx -t">' + esc(step.command || '') + '</textarea>' +
      '</div>' +
    '</div>';
  }

  function normalizeDeployRelPath(raw) {
    let p = String(raw === null || raw === undefined ? '' : raw).trim().replace(/\\/g, '/');
    while (p.indexOf('./') === 0) p = p.slice(2);
    if (!p || p.charAt(0) === '/' || /[\r\n\x00]/.test(p)) return '';
    const parts = p.split('/');
    const out = [];
    for (let i = 0; i < parts.length; i++) {
      const part = parts[i];
      if (!part || part === '.') continue;
      if (part === '..') return '';
      out.push(part);
    }
    p = out.join('/');
    if (!p || p.length > 255) return '';
    return p;
  }

  function deployMountRowHtml(m, sources) {
    m = m || {};
    const kind = m.kind === 'file' ? 'file' : 'dir';
    const src = String(m.source_file || '');
    const options = '<option value="">不写入（使用宿主机已有文件）</option>' + (sources || []).map(function (n) {
      return '<option value="' + esc(n) + '"' + (n === src ? ' selected' : '') + '>' + esc(n) + '</option>';
    }).join('');
    return '<div class="deploy-mount-row" data-mount>' +
      '<div class="deploy-mount-line">' +
        '<label class="deploy-mount-field mount-kind"><span>类型</span>' +
          '<select class="input input-sm" data-mount-kind title="挂载类型">' +
            '<option value="dir"' + (kind === 'dir' ? ' selected' : '') + '>目录</option>' +
            '<option value="file"' + (kind === 'file' ? ' selected' : '') + '>文件</option>' +
          '</select></label>' +
        '<label class="deploy-mount-field mount-service"><span>服务名</span>' +
          '<input class="input input-sm" data-mount-service value="' + esc(m.service || '') + '" placeholder="如 web"></label>' +
        '<label class="deploy-mount-field mount-source" data-mount-source-field' + (kind === 'file' ? '' : ' style="display:none"') + '><span>源模板文件（可选）</span>' +
          '<select class="input input-sm" data-mount-source title="源模板文件">' + options + '</select></label>' +
        '<label class="deploy-mount-ro"><input type="checkbox" data-mount-ro' + (m.read_only ? ' checked' : '') + '> 只读</label>' +
        '<button type="button" class="icon-btn danger" data-remove-mount title="删除挂载">' + I.trash + '</button>' +
      '</div>' +
      '<div class="deploy-mount-line">' +
        '<label class="deploy-mount-field grow"><span>宿主机路径</span>' +
          '<input class="input input-sm" data-mount-host value="' + esc(m.host_path || '') + '" placeholder="/data/x 或 ./x"></label>' +
        '<label class="deploy-mount-field grow"><span>容器路径</span>' +
          '<input class="input input-sm" data-mount-container value="' + esc(m.container_path || '') + '" placeholder="/app/data"></label>' +
      '</div>' +
    '</div>';
  }

  async function uploadDeployTemplateFile(templateId, item) {
    const file = item && item.file ? item.file : item;
    const fd = new FormData();
    fd.append('file', file);
    if (item && item.path) fd.append('path', item.path);
    let res;
    try {
      res = await fetch('/api/deploy/templates/' + templateId + '/files', {
        method: 'POST',
        headers: { Authorization: 'Bearer ' + state.token },
        body: fd
      });
    } catch (e) {
      throw new Error('网络请求失败，请确认服务已启动');
    }
    let data = {};
    try { data = await res.json(); } catch (e) { data = {}; }
    if (!res.ok) {
      if (res.status === 401) logout(false);
      throw new Error((data && data.error) || ('上传失败（HTTP ' + res.status + '）'));
    }
    return data;
  }

  function deployFileRowHtml(f, existing) {
    const idAttr = existing ? ' data-remove-existing-file="' + f.id + '"' : ' data-remove-new-file="' + f.newIndex + '"';
    const nameHtml = existing
      ? '<span class="deploy-file-name" title="' + esc(f.name) + '">' + esc(f.name) + '</span>'
      : '<input class="input input-sm deploy-file-path-input" data-new-file-path="' + f.newIndex + '" value="' + esc(f.name) + '" placeholder="相对路径，如 conf/nginx.conf" autocomplete="off" spellcheck="false">';
    return '<div class="deploy-file-row">' +
      I.file +
      nameHtml +
      '<span class="deploy-file-size">' + esc(sftpFmtSize(f.size)) + '</span>' +
      '<span class="tag ' + (existing ? 'tag-green' : 'tag-plain') + '">' + (existing ? '已上传' : '待上传') + '</span>' +
      '<button type="button" class="icon-btn danger" title="移除' + (existing ? '已上传文件（保存后删除）' : '待上传文件') + '"' + idAttr + '>' + I.trash + '</button>' +
    '</div>';
  }

  function openDeployTemplateModal(tpl) {
    const isEdit = !!tpl;
    const tplType = tpl && tpl.type === 'docker-compose' ? 'docker-compose' : 'shell';
    const steps = (tpl && tpl.steps && tpl.steps.length) ? tpl.steps : [{ name: '', command: '' }];
    const existingFiles = (tpl && tpl.files ? tpl.files.slice() : []);
    const removedIds = new Set();
    const newFiles = [];
    const maxFiles = 20;
    const maxFileBytes = 10 * 1024 * 1024;
    const maxTotalBytes = 20 * 1024 * 1024;
    const initialMounts = (tpl && tpl.compose_mounts && tpl.compose_mounts.length) ? tpl.compose_mounts.slice() : [];
    const tplAction = (tpl && tpl.compose_action) || 'up';
    const workDirValue = tpl ? (tpl.work_dir || '') : '';
    const composeActionOptions = COMPOSE_ACTIONS.map(function (a) {
      return '<option value="' + a.value + '"' + (tplAction === a.value ? ' selected' : '') + '>' + esc(a.label) + '（' + esc(a.cmd) + '）</option>';
    }).join('');

    const body =
      '<form id="deploy-template-form" class="form-grid" autocomplete="off">' +
        '<div class="field"><label class="required">模板名称</label><input class="input" name="name" value="' + esc(tpl ? tpl.name : '') + '" placeholder="例如：Nginx 滚动更新"></div>' +
        '<div class="field"><label class="required">模板类型</label>' +
          '<select class="input" name="type">' +
            '<option value="shell"' + (tplType === 'shell' ? ' selected' : '') + '>Shell</option>' +
            '<option value="docker-compose"' + (tplType === 'docker-compose' ? ' selected' : '') + '>Docker Compose</option>' +
          '</select>' +
        '</div>' +
        '<div class="field full"><label>说明</label><input class="input" name="description" value="' + esc(tpl ? tpl.description : '') + '" placeholder="可选，说明这个模板的用途"></div>' +
        '<div class="field full"><label>远程部署目录</label><input class="input mono" name="work_dir" maxlength="255" value="' + esc(workDirValue) + '" placeholder="留空默认 ~/opsdeck-deploy/&lt;模板ID&gt;"><div class="hint">支持绝对路径（如 <code>/opt/app</code>）、<code>~/apps/app</code> 或相对登录用户主目录的路径；留空使用默认目录 <code>~/opsdeck-deploy/&lt;模板ID&gt;/</code>。模板文件、<code>{{dir}}</code>、Shell 步骤与 Compose 相对挂载路径都以该目录为基准。</div></div>' +
        '<div class="field full" id="deploy-steps-section"' + (tplType === 'docker-compose' ? ' style="display:none"' : '') + '>' +
          '<label class="required">部署步骤</label>' +
          '<div class="deploy-steps" id="deploy-steps">' + steps.map(deployStepEditorHtml).join('') + '</div>' +
          '<div class="deploy-steps-actions">' +
            '<button type="button" class="btn ghost sm" id="deploy-add-step">' + I.plus + '添加步骤</button>' +
            '<span class="hint-inline" id="deploy-step-count"></span>' +
          '</div>' +
          '<div class="hint">步骤按顺序逐台执行；某一步失败后，该主机会停止后续步骤，主机之间并发执行（最多 16 台）。步骤在「远程部署目录」下执行（留空则为 <code>~/opsdeck-deploy/&lt;模板ID&gt;/</code>）。</div>' +
        '</div>' +
        '<div class="field full" id="deploy-compose-section"' + (tplType === 'docker-compose' ? '' : ' style="display:none"') + '>' +
          '<label>Docker Compose 配置</label>' +
          '<div class="form-grid deploy-compose-grid">' +
            '<div class="field"><label>Compose 操作</label><select class="input" name="compose_action">' + composeActionOptions + '</select></div>' +
            '<div class="field"><label>项目名（-p）</label><input class="input" name="compose_project" maxlength="63" value="' + esc(tpl ? (tpl.compose_project || '') : '') + '" placeholder="留空默认 opsdeck-&lt;模板ID&gt;"><div class="hint">同一主机上相同项目名的容器归为一组，便于更新与停止</div></div>' +
            '<div class="field"><label>Compose 文件路径</label><input class="input mono" name="compose_file" maxlength="255" value="' + esc(tpl ? (tpl.compose_file || '') : '') + '" placeholder="留空自动识别 docker-compose.yml"><div class="hint">可填模板内相对路径（如 app/docker-compose.yml）；上传了多个 YAML 时填写主文件路径，留空自动识别根目录标准命名文件</div></div>' +
            '<div class="field"><label>额外参数</label><input class="input mono" name="compose_extra_args" maxlength="255" value="' + esc(tpl ? (tpl.compose_extra_args || '') : '') + '" placeholder="例如 --remove-orphans"><div class="hint">追加到 Compose 子命令末尾（如 --remove-orphans）</div></div>' +
          '</div>' +
          '<div class="deploy-compose-tip">部署时先通过 SFTP 上传模板文件到「远程部署目录」，再在该目录执行 <code>docker compose --project-directory . -f &lt;Compose 文件&gt; -p &lt;项目名&gt; &lt;操作&gt;</code>（无 compose 插件时自动回退到 <code>docker-compose</code>）。<code>--project-directory .</code> 保证 Compose 文件、挂载和构建上下文的相对路径都以该部署目录为基准。<br>支持上传 <code>.env</code> 文件（Compose 会自动加载）；请至少上传一个 Compose 文件，如 <code>docker-compose.yml</code>。</div>' +
          '<div class="deploy-mounts-block">' +
            '<div class="deploy-mounts-title">挂载目录 / 文件（可选）</div>' +
            '<div class="deploy-mounts" id="deploy-mounts-list"></div>' +
            '<div><button type="button" class="btn ghost sm" id="deploy-add-mount">' + I.plus + '添加挂载</button></div>' +
            '<div class="hint">目录挂载会在部署前自动创建宿主机目录；文件挂载选择源模板文件时会把该文件写入宿主机目标路径，不选择则要求目标文件已存在于宿主机。挂载通过自动生成的 <code>docker-compose.opsdeck.yml</code> 注入对应 Compose 服务，无需修改 compose 文件。宿主机路径以 <code>/</code> 开头为绝对路径，否则相对远程部署目录（如 <code>./html</code>、<code>./conf/nginx.conf</code>）。</div>' +
          '</div>' +
        '</div>' +
        '<div class="field full">' +
          '<label>模板文件</label>' +
          '<div class="deploy-files" id="deploy-files-list"></div>' +
          '<div class="deploy-file-input-row">' +
            '<label class="btn ghost sm" for="deploy-file-input">' + I.upload + '添加文件</label>' +
            '<input type="file" id="deploy-file-input" multiple hidden>' +
            '<label class="btn ghost sm" for="deploy-dir-input">' + I.folder + '添加目录</label>' +
            '<input type="file" id="deploy-dir-input" webkitdirectory multiple hidden>' +
            '<span class="hint-inline">单个文件 ≤ 10 MiB，模板最多 20 个文件、总大小 ≤ 20 MiB</span>' +
          '</div>' +
          '<div class="hint">文件路径支持子目录（如 <code>conf/nginx.conf</code>、<code>html/index.html</code>），添加目录会保留所选目录名；部署时自动创建上级目录并上传到「远程部署目录」。Shell 步骤可用 <code>{{dir}}</code> 表示工作目录、<code>{{file:conf/nginx.conf}}</code> 表示对应文件路径；Compose 挂载的源模板文件也可以选择这些子目录文件。</div>' +
        '</div>' +
      '</form>';

    const modal = openModal({
      title: isEdit ? '编辑部署模板' : '新建部署模板',
      body: body,
      okText: isEdit ? '保存修改' : '创建模板',
      wide: true,
      onOk: async function () {
        const form = modal.el.querySelector('#deploy-template-form');
        const name = String(form.querySelector('[name=name]').value || '').trim();
        const description = String(form.querySelector('[name=description]').value || '').trim();
        const type = form.querySelector('[name=type]').value === 'docker-compose' ? 'docker-compose' : 'shell';
        const workDir = String(form.querySelector('[name=work_dir]').value || '').trim();
        if (!name) { toast('请填写模板名称', 'error'); return false; }
        const stepsPayload = [];
        if (type === 'shell') {
          const rows = Array.from(form.querySelectorAll('[data-step]'));
          if (!rows.length) { toast('请至少添加一个部署步骤', 'error'); return false; }
          for (let i = 0; i < rows.length; i++) {
            const stepName = String(rows[i].querySelector('[data-step-name]').value || '').trim();
            const command = String(rows[i].querySelector('[data-step-command]').value || '').trim();
            if (!command) { toast('第 ' + (i + 1) + ' 步命令不能为空', 'error'); return false; }
            stepsPayload.push({ name: stepName, command: command });
          }
        }

        const keptExistingNames = existingFiles.filter(function (f) { return !removedIds.has(f.id); }).map(function (f) { return f.name; });
        const newPaths = [];
        for (const item of newFiles) {
          const np = normalizeDeployRelPath(item.path);
          if (!np) { toast('文件路径无效：' + (item.path || (item.file && item.file.name) || ''), 'error'); return false; }
          if (np === 'docker-compose.opsdeck.yml') { toast('「docker-compose.opsdeck.yml」为系统保留文件名，请重命名后再添加', 'error'); return false; }
          item.path = np;
          newPaths.push(np);
        }
        const allFileNames = keptExistingNames.concat(newPaths);
        const fileSeen = new Set();
        for (let i = 0; i < allFileNames.length; i++) {
          if (fileSeen.has(allFileNames[i])) { toast('文件路径重复：' + allFileNames[i], 'error'); return false; }
          fileSeen.add(allFileNames[i]);
        }

        const payload = { name: name, description: description, type: type, work_dir: workDir, steps: stepsPayload };
        if (type === 'docker-compose') {
          const composeAction = form.querySelector('[name=compose_action]').value || 'up';
          const composeProject = String(form.querySelector('[name=compose_project]').value || '').trim();
          const composeFileRaw = String(form.querySelector('[name=compose_file]').value || '').trim();
          const composeFile = composeFileRaw ? normalizeDeployRelPath(composeFileRaw) : '';
          const composeExtra = String(form.querySelector('[name=compose_extra_args]').value || '').trim();
          if (composeProject && !/^[a-z0-9][a-z0-9_-]{0,62}$/.test(composeProject)) {
            toast('项目名只能包含小写字母、数字、- 和 _，且以字母或数字开头（最多 63 个字符）', 'error');
            return false;
          }
          if (composeFileRaw && !composeFile) {
            toast('Compose 文件路径必须是模板内的相对路径', 'error');
            return false;
          }
          if (composeFile === 'docker-compose.opsdeck.yml') {
            toast('Compose 文件不能使用系统保留名 docker-compose.opsdeck.yml', 'error');
            return false;
          }
          if (composeExtra.length > 255) { toast('额外参数最多 255 个字符', 'error'); return false; }

          const fileNames = allFileNames;
          if (!fileNames.length) {
            toast('Docker Compose 模板至少需要上传一个文件（如 docker-compose.yml）', 'error');
            return false;
          }
          const detected = detectComposeFileNames(composeFile, fileNames);
          if (detected.source === 'specified-missing') {
            toast('指定的 Compose 文件「' + composeFile + '」不在模板文件中，请先添加该文件', 'error');
            return false;
          }
          if (detected.source === 'ambiguous') {
            toast('模板中有多个 YAML 文件，请填写 Compose 文件路径', 'error');
            return false;
          }
          if (detected.source === 'missing') {
            toast('未找到可用的 Compose 文件，请上传 docker-compose.yml 或填写 Compose 文件路径', 'error');
            return false;
          }
          const mounts = collectMounts();
          for (let i = 0; i < mounts.length; i++) {
            const m = mounts[i];
            const prefix = '第 ' + (i + 1) + ' 项挂载：';
            if (!m.service) { toast(prefix + '请填写服务名', 'error'); return false; }
            if (!m.host_path) { toast(prefix + '请填写宿主机路径', 'error'); return false; }
            if (!m.container_path) { toast(prefix + '请填写容器路径', 'error'); return false; }
            if (m.kind === 'file' && m.source_file && fileNames.indexOf(m.source_file) < 0) {
              toast(prefix + '源模板文件「' + m.source_file + '」不在模板文件中', 'error');
              return false;
            }
          }
          payload.compose_action = composeAction;
          payload.compose_project = composeProject;
          payload.compose_file = composeFile;
          payload.compose_extra_args = composeExtra;
          payload.compose_mounts = mounts;
        } else {
          payload.compose_action = '';
          payload.compose_project = '';
          payload.compose_file = '';
          payload.compose_extra_args = '';
          payload.compose_mounts = [];
        }
        let saved;
        if (isEdit) {
          saved = await api('/deploy/templates/' + tpl.id, { method: 'PUT', body: payload });
        } else {
          saved = await api('/deploy/templates', { method: 'POST', body: payload });
        }
        const templateId = saved.id;
        const errors = [];
        for (const fid of removedIds) {
          try {
            await api('/deploy/templates/' + templateId + '/files/' + fid, { method: 'DELETE' });
          } catch (err) {
            errors.push('删除文件失败：' + (err.message || '未知错误'));
          }
        }
        for (const item of newFiles) {
          try {
            await uploadDeployTemplateFile(templateId, item);
          } catch (err) {
            errors.push('上传「' + item.path + '」失败：' + (err && err.message ? err.message : '未知错误'));
          }
        }
        if (errors.length) {
          toast('模板已保存，但部分文件操作失败：' + errors.join('；'), 'error');
        } else {
          toast(isEdit ? '部署模板已更新' : '部署模板已创建');
        }
        refreshContent();
      }
    });

    const el = modal.el;
    const form = el.querySelector('#deploy-template-form');
    const typeSel = form.querySelector('[name=type]');
    function syncType() {
      const isCompose = typeSel.value === 'docker-compose';
      el.querySelector('#deploy-steps-section').style.display = isCompose ? 'none' : '';
      el.querySelector('#deploy-compose-section').style.display = isCompose ? '' : 'none';
      if (!isCompose) {
        setTimeout(function () {
          Array.from(el.querySelectorAll('[data-step-command]')).forEach(autoGrowStepTextarea);
        }, 0);
      }
    }
    typeSel.addEventListener('change', syncType);
    syncType();

    const stepsEl = el.querySelector('#deploy-steps');
    function autoGrowStepTextarea(ta) {
      if (!ta) return;
      ta.style.height = 'auto';
      const min = 92;
      const max = 360;
      const next = Math.min(max, Math.max(min, ta.scrollHeight + 2));
      ta.style.height = next + 'px';
      ta.style.overflowY = ta.scrollHeight > max ? 'auto' : 'hidden';
      const row = ta.closest('[data-step]');
      const lines = row && row.querySelector('[data-step-lines]');
      if (lines) lines.textContent = (ta.value ? ta.value.split('\n').length : 0) + ' 行';
    }
    function autoGrowAllStepTextareas() {
      Array.from(el.querySelectorAll('[data-step-command]')).forEach(autoGrowStepTextarea);
    }
    function refreshStepTools() {
      const rows = Array.from(stepsEl.querySelectorAll('[data-step]'));
      rows.forEach(function (row, i) {
        const no = row.querySelector('.deploy-step-no');
        if (no) no.textContent = String(i + 1);
        const up = row.querySelector('[data-move-step="up"]');
        const down = row.querySelector('[data-move-step="down"]');
        const remove = row.querySelector('[data-remove-step]');
        if (up) up.disabled = i === 0;
        if (down) down.disabled = i === rows.length - 1;
        if (remove) {
          remove.disabled = rows.length <= 1;
          remove.title = rows.length <= 1 ? '至少保留一个步骤' : '删除步骤';
        }
      });
      const countEl = el.querySelector('#deploy-step-count');
      if (countEl) countEl.textContent = '共 ' + rows.length + ' 步，可用右侧按钮调整顺序';
    }
    const addStepBtn = el.querySelector('#deploy-add-step');
    if (addStepBtn) {
      addStepBtn.addEventListener('click', function () {
        const count = stepsEl.querySelectorAll('[data-step]').length;
        stepsEl.insertAdjacentHTML('beforeend', deployStepEditorHtml({}, count));
        refreshStepTools();
        const rowsEls = stepsEl.querySelectorAll('[data-step]');
        const last = rowsEls[rowsEls.length - 1];
        autoGrowStepTextarea(last && last.querySelector('[data-step-command]'));
        const firstInput = last && last.querySelector('[data-step-name]');
        if (firstInput) firstInput.focus();
      });
    }
    if (stepsEl) {
      stepsEl.addEventListener('click', function (e) {
        const move = e.target.closest('[data-move-step]');
        if (move) {
          const row = move.closest('[data-step]');
          if (!row) return;
          if (move.dataset.moveStep === 'up' && row.previousElementSibling) {
            stepsEl.insertBefore(row, row.previousElementSibling);
          } else if (move.dataset.moveStep === 'down' && row.nextElementSibling) {
            stepsEl.insertBefore(row.nextElementSibling, row);
          }
          refreshStepTools();
          const ta = row.querySelector('[data-step-command]');
          if (ta) autoGrowStepTextarea(ta);
          return;
        }
        const remove = e.target.closest('[data-remove-step]');
        if (!remove) return;
        if (stepsEl.querySelectorAll('[data-step]').length <= 1) {
          toast('至少保留一个部署步骤', 'error');
          return;
        }
        const row = remove.closest('[data-step]');
        if (row) row.remove();
        refreshStepTools();
      });
      stepsEl.addEventListener('input', function (e) {
        const ta = e.target.closest('[data-step-command]');
        if (ta) autoGrowStepTextarea(ta);
      });
      refreshStepTools();
      setTimeout(autoGrowAllStepTextareas, 0);
    }

    const filesList = el.querySelector('#deploy-files-list');
    function renderFiles() {
      const parts = [];
      existingFiles.forEach(function (f) {
        if (removedIds.has(f.id)) return;
        parts.push(deployFileRowHtml(f, true));
      });
      newFiles.forEach(function (f, idx) {
        parts.push(deployFileRowHtml({ name: f.path, size: f.file.size, newIndex: idx }, false));
      });
      filesList.innerHTML = parts.length ? parts.join('') : '<div class="muted deploy-files-empty">暂未上传文件</div>';
      if (typeof refreshMountSourceOptions === 'function') refreshMountSourceOptions();
    }
    function currentFilesStats() {
      let count = newFiles.length;
      let total = newFiles.reduce(function (sum, f) { return sum + (Number(f.file.size) || 0); }, 0);
      existingFiles.forEach(function (f) {
        if (removedIds.has(f.id)) return;
        count++;
        total += Number(f.size) || 0;
      });
      return { count: count, total: total };
    }
    function currentFileNamesInModal() {
      const names = [];
      existingFiles.forEach(function (f) { if (!removedIds.has(f.id)) names.push(f.name); });
      newFiles.forEach(function (f) { names.push(normalizeDeployRelPath(f.path) || f.path); });
      return names;
    }
    function addIncomingFiles(incoming) {
      const stats = currentFilesStats();
      let count = stats.count;
      let total = stats.total;
      const used = new Set(currentFileNamesInModal());
      for (const f of incoming) {
        const rawPath = (f.webkitRelativePath && f.webkitRelativePath.length) ? f.webkitRelativePath : f.name;
        const p = normalizeDeployRelPath(rawPath);
        if (!p) { toast('文件路径无效：' + rawPath, 'error'); continue; }
        if (p === 'docker-compose.opsdeck.yml') { toast('「docker-compose.opsdeck.yml」为系统保留文件名，请重命名后再添加', 'error'); continue; }
        if (used.has(p)) { toast('文件路径重复：' + p, 'error'); continue; }
        if (count >= maxFiles) { toast('每个模板最多上传 ' + maxFiles + ' 个文件', 'error'); break; }
        if ((Number(f.size) || 0) > maxFileBytes) { toast('文件「' + rawPath + '」超过 10 MiB', 'error'); continue; }
        if (total + (Number(f.size) || 0) > maxTotalBytes) { toast('模板文件总大小不能超过 20 MiB（' + rawPath + ' 未添加）', 'error'); continue; }
        newFiles.push({ file: f, path: p });
        used.add(p);
        count++;
        total += Number(f.size) || 0;
      }
      renderFiles();
    }
    const fileInput = el.querySelector('#deploy-file-input');
    if (fileInput) {
      fileInput.addEventListener('change', function () {
        const incoming = Array.from(fileInput.files || []);
        fileInput.value = '';
        addIncomingFiles(incoming);
      });
    }
    const dirInput = el.querySelector('#deploy-dir-input');
    if (dirInput) {
      dirInput.addEventListener('change', function () {
        const incoming = Array.from(dirInput.files || []);
        dirInput.value = '';
        addIncomingFiles(incoming);
      });
    }
    filesList.addEventListener('input', function (e) {
      const inp = e.target.closest('[data-new-file-path]');
      if (!inp) return;
      const idx = Number(inp.dataset.newFilePath);
      if (newFiles[idx]) newFiles[idx].path = inp.value;
    });
    filesList.addEventListener('click', function (e) {
      const remExisting = e.target.closest('[data-remove-existing-file]');
      if (remExisting) {
        removedIds.add(Number(remExisting.dataset.removeExistingFile));
        renderFiles();
        return;
      }
      const remNew = e.target.closest('[data-remove-new-file]');
      if (remNew) {
        newFiles.splice(Number(remNew.dataset.removeNewFile), 1);
        renderFiles();
      }
    });

    const mountsList = el.querySelector('#deploy-mounts-list');
    function refreshMountSourceOptions() {
      if (!mountsList) return;
      const names = currentFileNamesInModal();
      Array.from(mountsList.querySelectorAll('[data-mount]')).forEach(function (row) {
        const sel = row.querySelector('[data-mount-source]');
        if (!sel) return;
        const prev = sel.value;
        sel.innerHTML = '<option value="">不写入（使用宿主机已有文件）</option>' + names.map(function (n) {
          return '<option value="' + esc(n) + '"' + (n === prev ? ' selected' : '') + '>' + esc(n) + '</option>';
        }).join('');
        if (prev && names.indexOf(prev) >= 0) sel.value = prev;
      });
    }
    function collectMounts() {
      return Array.from(form.querySelectorAll('#deploy-mounts-list [data-mount]')).map(function (row) {
        const kind = row.querySelector('[data-mount-kind]').value === 'file' ? 'file' : 'dir';
        return {
          kind: kind,
          service: String(row.querySelector('[data-mount-service]').value || '').trim(),
          host_path: String(row.querySelector('[data-mount-host]').value || '').trim(),
          container_path: String(row.querySelector('[data-mount-container]').value || '').trim(),
          read_only: row.querySelector('[data-mount-ro]').checked,
          source_file: kind === 'file' ? String(row.querySelector('[data-mount-source]').value || '') : ''
        };
      });
    }
    if (mountsList) {
      mountsList.innerHTML = initialMounts.map(function (m) { return deployMountRowHtml(m, currentFileNamesInModal()); }).join('');
      const addMountBtn = el.querySelector('#deploy-add-mount');
      if (addMountBtn) {
        addMountBtn.addEventListener('click', function () {
          mountsList.insertAdjacentHTML('beforeend', deployMountRowHtml({}, currentFileNamesInModal()));
          const rows = mountsList.querySelectorAll('[data-mount]');
          const last = rows[rows.length - 1];
          const svcInput = last && last.querySelector('[data-mount-service]');
          if (svcInput) svcInput.focus();
        });
      }
      mountsList.addEventListener('click', function (e) {
        const rem = e.target.closest('[data-remove-mount]');
        if (rem) {
          const row = rem.closest('[data-mount]');
          if (row) row.remove();
        }
      });
      mountsList.addEventListener('change', function (e) {
        const kindSel = e.target.closest('[data-mount-kind]');
        if (!kindSel) return;
        const row = kindSel.closest('[data-mount]');
        const sourceField = row && row.querySelector('[data-mount-source-field]');
        if (sourceField) sourceField.style.display = kindSel.value === 'file' ? '' : 'none';
      });
    }
    renderFiles();
  }

  function deployPreviewHtml(tpl) {
    const type = tpl.type === 'docker-compose' ? 'docker-compose' : 'shell';
    const steps = tpl.steps || [];
    const files = tpl.files || [];
    const workDirLabel = String(tpl.work_dir || '').trim() || ('~/opsdeck-deploy/' + tpl.id + '/');
    let inner = '<div class="deploy-preview">';
    inner += '<div class="deploy-preview-head">' + deployTypeBadge(type) +
      (tpl.description ? '<span class="deploy-preview-desc">' + esc(tpl.description) + '</span>' : '') +
      '</div>';
    inner += '<div class="deploy-preview-note">远程部署目录：<code>' + esc(workDirLabel) + '</code></div>';
    if (type === 'docker-compose') {
      const meta = composeActionMeta(tpl.compose_action);
      const detected = detectComposeFileTpl(tpl);
      const proj = String(tpl.compose_project || '').trim() || ('opsdeck-' + tpl.id);
      const extra = String(tpl.compose_extra_args || '').trim();
      const mounts = tpl.compose_mounts || [];
      const hasOverride = mounts.length > 0;
      const fileNames = files.map(function (f) { return f.name; });
      inner += '<div class="deploy-preview-note">操作：<strong>' + esc(meta.label) + '</strong>（<code>' + esc(composeCommandSummary(tpl.compose_action, extra)) + '</code>）<br>' +
        '执行命令：<code>docker compose --project-directory . -f ' + esc(detected.name || '<Compose 文件>') + (hasOverride ? ' -f docker-compose.opsdeck.yml' : '') + ' -p ' + esc(proj) + ' …</code>（在远程部署目录 <code>' + esc(workDirLabel) + '</code> 执行，无 compose 插件时自动回退 <code>docker-compose</code>）</div>';
      if (!files.length) {
        inner += '<div class="deploy-preview-warn">尚未上传 docker-compose.yml 等文件，无法部署</div>';
      } else if (!detected.ok) {
        const msg = detected.source === 'ambiguous'
          ? '模板中有多个 YAML 文件，但未指定 Compose 文件路径，无法部署'
          : (detected.source === 'specified-missing'
            ? '指定的 Compose 文件「' + (tpl.compose_file || '') + '」不在模板文件中，无法部署'
            : '未找到可用的 Compose 文件，请上传 docker-compose.yml 或填写 Compose 文件路径');
        inner += '<div class="deploy-preview-warn">' + esc(msg) + '</div>';
      }
      if (mounts.length) {
        inner += '<div class="deploy-preview-note">挂载配置（部署前自动准备目录/文件，并通过 override 注入）：<br>' +
          mounts.map(function (m) {
            const srcLabel = m.kind === 'file'
              ? (m.source_file ? '写入模板文件 ' + m.source_file : '使用宿主机已有文件')
              : '自动创建目录';
            return '· 服务 <code>' + esc(m.service) + '</code>：<code>' + esc(m.host_path) + '</code> → <code>' + esc(m.container_path) + '</code>（' + esc(srcLabel) + (m.read_only ? ' · 只读' : '') + '）';
          }).join('<br>') + '</div>';
        mounts.forEach(function (m) {
          if (m.kind === 'file' && m.source_file && fileNames.indexOf(m.source_file) < 0) {
            inner += '<div class="deploy-preview-warn">挂载配置引用的模板文件「' + esc(m.source_file || '') + '」不在模板文件中，无法部署</div>';
          }
        });
      }
      if (files.some(function (f) { return f.name === '.env'; })) {
        inner += '<div class="deploy-preview-note">检测到 <code>.env</code> 文件，部署时会被 Compose 自动加载。</div>';
      }
    } else {
      inner += steps.map(function (s, i) {
        return '<div class="deploy-preview-step">' +
          '<span class="deploy-preview-no">' + (i + 1) + '</span>' +
          '<div class="deploy-preview-main">' +
            '<div class="deploy-preview-name">' + esc(s.name || ('步骤 ' + (i + 1))) + '</div>' +
            '<code class="deploy-preview-cmd">' + esc(s.command || '') + '</code>' +
          '</div>' +
        '</div>';
      }).join('');
      inner += '<div class="deploy-preview-note">步骤在远程部署目录 <code>' + esc(workDirLabel) + '</code> 下按顺序执行；可使用 <code>{{dir}}</code> 与 <code>{{file:相对路径}}</code> 引用模板文件。</div>';
    }
    if (files.length) {
      inner += '<div class="deploy-preview-files"><span class="muted">模板文件：</span>' +
        files.map(function (f) { return '<span class="tag tag-plain">' + esc(f.name) + ' · ' + esc(sftpFmtSize(f.size)) + '</span>'; }).join(' ') +
        '</div>';
    }
    inner += '</div>';
    return inner;
  }

  function openDeployRunModal(tpl) {
    const hosts = deployState.hosts || [];
    const flatGroups = flattenGroups(deployState.groups || []).filter(function (g) { return g.id > 0; });
    const groupOptions = flatGroups.length
      ? flatGroups.map(function (g) {
          return '<option value="' + g.id + '">' + esc(groupOptionLabel(g)) + '（' + (g.total || 0) + ' 台）</option>';
        }).join('')
      : '<option value="">暂无可选分组</option>';
    const hostRows = hosts.length
      ? hosts.map(function (h) {
          return '<label class="pick-row">' +
            '<input type="checkbox" data-deploy-host-id="' + h.id + '">' +
            '<span class="dot ' + esc(h.status || 'unknown') + '"></span>' +
            '<span class="pick-name">' + esc(h.name) + '</span>' +
            '<span class="mono muted pick-ip">' + esc(h.ip) + ':' + (h.port || 22) + '</span>' +
            '<span class="tag">' + esc(h.group_name || '未分组') + '</span>' +
          '</label>';
        }).join('')
      : '<div class="empty">暂无可选主机</div>';

    const body =
      deployPreviewHtml(tpl) +
      '<div class="form-grid">' +
        '<div class="field full"><label class="required">目标方式</label>' +
          '<select class="input" id="deploy-target-type">' +
            '<option value="hosts">按主机</option>' +
            '<option value="group">按分组</option>' +
          '</select>' +
        '</div>' +
        '<div class="field full" id="deploy-target-group" style="display:none">' +
          '<label class="required">目标分组</label>' +
          '<select class="input" id="deploy-group-select">' + groupOptions + '</select>' +
          '<div class="hint">将部署到该分组及其全部子分组下的主机</div>' +
        '</div>' +
        '<div class="field full" id="deploy-target-hosts">' +
          '<label class="required">目标主机</label>' +
          '<div class="pick-toolbar"><span class="muted" id="deploy-selected-count">已选 0 台</span><div class="spacer"></div>' +
            '<button type="button" class="btn ghost sm" id="deploy-select-all">全选</button>' +
            '<button type="button" class="btn ghost sm" id="deploy-clear">清空</button>' +
          '</div>' +
          '<div class="pick-list compact" id="deploy-host-list">' + hostRows + '</div>' +
        '</div>' +
      '</div>';

    const modal = openModal({
      title: '一键部署 · ' + tpl.name,
      body: body,
      okText: '开始部署',
      wide: true,
      onOk: async function () {
        const type = el.querySelector('#deploy-target-type').value;
        const payload = { template_id: tpl.id };
        if (type === 'group') {
          const gid = Number(el.querySelector('#deploy-group-select').value);
          if (!gid) { toast('请选择目标分组', 'error'); return false; }
          payload.group_id = gid;
        } else {
          const ids = Array.from(selected);
          if (!ids.length) { toast('请至少选择一台目标主机', 'error'); return false; }
          payload.host_ids = ids;
        }
        const run = await api('/deploy/runs', { method: 'POST', body: payload });
        toast('部署任务已提交 #' + run.id);
        deployState.detail = run;
        try { history.replaceState(null, '', '#/deploy?run=' + run.id); } catch (e) { /* ignore */ }
        renderDeployDetail();
        loadDeployRuns(1);
        if (run.status === 'running') scheduleDeployPoll(run.id);
      }
    });

    const el = modal.el;
    const selected = new Set();
    const typeSel = el.querySelector('#deploy-target-type');
    const countEl = el.querySelector('#deploy-selected-count');
    function updateCount() {
      if (countEl) countEl.textContent = '已选 ' + selected.size + ' 台';
    }
    function syncTarget() {
      const hostsMode = typeSel.value === 'hosts';
      el.querySelector('#deploy-target-hosts').style.display = hostsMode ? '' : 'none';
      el.querySelector('#deploy-target-group').style.display = hostsMode ? 'none' : '';
    }
    typeSel.addEventListener('change', syncTarget);
    syncTarget();

    const hostList = el.querySelector('#deploy-host-list');
    hostList.addEventListener('change', function (e) {
      const cb = e.target.closest('[data-deploy-host-id]');
      if (!cb) return;
      const id = Number(cb.dataset.deployHostId);
      if (cb.checked) selected.add(id); else selected.delete(id);
      updateCount();
    });
    const selectAll = el.querySelector('#deploy-select-all');
    if (selectAll) {
      selectAll.addEventListener('click', function () {
        hostList.querySelectorAll('[data-deploy-host-id]').forEach(function (cb) {
          cb.checked = true;
          selected.add(Number(cb.dataset.deployHostId));
        });
        updateCount();
      });
    }
    const clearBtn = el.querySelector('#deploy-clear');
    if (clearBtn) {
      clearBtn.addEventListener('click', function () {
        hostList.querySelectorAll('[data-deploy-host-id]').forEach(function (cb) { cb.checked = false; });
        selected.clear();
        updateCount();
      });
    }
  }

  async function renderDeploy(root, params) {
    stopDeployPoll();
    const runParam = params ? params.get('run') : '';
    const results = await Promise.all([
      api('/deploy/templates'),
      api('/deploy/runs?page=1&page_size=8'),
      api('/hosts'),
      api('/groups')
    ]);
    deployState.templates = results[0].items || [];
    deployState.runs = results[1].items || [];
    deployState.runTotal = results[1].total || 0;
    deployState.runPage = 1;
    deployState.runPageSize = 8;
    deployState.hosts = (results[2].items || []).filter(function (h) { return (h.protocol || 'ssh') !== 'rdp'; });
    deployState.groups = results[3].items || [];
    deployState.detail = null;

    const writable = canWrite();
    root.innerHTML =
      '<div class="toolbar">' +
        '<span class="muted">共 ' + deployState.templates.length + ' 个部署模板 · ' + deployState.runTotal + ' 次部署</span>' +
        '<div class="spacer"></div>' +
        (writable
          ? '<button class="btn primary" id="btn-add-deploy-tpl">' + I.plus + '新建部署模板</button>'
          : '<span class="readonly-hint">只读角色，仅可查看</span>') +
      '</div>' +
      '<section class="card" id="deploy-templates-card">' +
        '<div class="card-head"><h3>部署模板</h3><span class="muted">按步骤顺序执行，选择主机或分组即可一键部署</span></div>' +
        deployTemplatesHtml() +
      '</section>' +
      '<section class="card" id="deploy-detail-card" style="margin-top:18px;display:none">' +
        '<div class="card-head"><h3>部署进度</h3><span class="muted" id="deploy-detail-meta"></span></div>' +
        '<div class="card-body" id="deploy-detail"></div>' +
      '</section>' +
      '<section class="card" style="margin-top:18px">' +
        '<div class="card-head"><h3>部署记录</h3><span class="muted" id="deploy-runs-total">共 ' + deployState.runTotal + ' 次</span></div>' +
        '<div id="deploy-history"></div>' +
      '</section>';

    const addBtn = root.querySelector('#btn-add-deploy-tpl');
    if (addBtn) addBtn.addEventListener('click', function () { openDeployTemplateModal(null); });

    const tplCard = root.querySelector('#deploy-templates-card');
    if (tplCard) {
      tplCard.addEventListener('click', async function (e) {
        const start = e.target.closest('[data-deploy-start]');
        if (start) {
          const tpl = deployState.templates.find(function (t) { return t.id === Number(start.dataset.deployStart); });
          if (tpl) openDeployRunModal(tpl);
          return;
        }
        const edit = e.target.closest('[data-deploy-edit]');
        if (edit) {
          const tpl = deployState.templates.find(function (t) { return t.id === Number(edit.dataset.deployEdit); });
          if (tpl) openDeployTemplateModal(tpl);
          return;
        }
        const del = e.target.closest('[data-deploy-del-tpl]');
        if (del) {
          const tpl = deployState.templates.find(function (t) { return t.id === Number(del.dataset.deployDelTpl); });
          if (!tpl) return;
          const ok = await confirmDialog({ title: '删除部署模板', message: '确定删除部署模板「' + tpl.name + '」吗？已产生的部署记录会保留。' });
          if (!ok) return;
          try {
            await api('/deploy/templates/' + tpl.id, { method: 'DELETE' });
            toast('部署模板已删除');
            refreshContent();
          } catch (err) { toast(err.message, 'error'); }
        }
      });
    }

    const historyEl = root.querySelector('#deploy-history');
    if (historyEl) {
      historyEl.addEventListener('click', async function (e) {
        const view = e.target.closest('[data-deploy-view]');
        if (view) {
          showDeployRun(Number(view.dataset.deployView), true);
          return;
        }
        const del = e.target.closest('[data-deploy-del-run]');
        if (del) {
          const id = Number(del.dataset.deployDelRun);
          const ok = await confirmDialog({ title: '删除部署记录', message: '确定删除部署记录 #' + id + ' 吗？删除后不可恢复。' });
          if (!ok) return;
          try {
            await api('/deploy/runs/' + id, { method: 'DELETE' });
            toast('部署记录已删除');
            if (deployState.detail && deployState.detail.id === id) {
              deployState.detail = null;
              renderDeployDetail();
              try { history.replaceState(null, '', '#/deploy'); } catch (err) { /* ignore */ }
            }
            loadDeployRuns(deployState.runPage || 1);
          } catch (err) { toast(err.message, 'error'); }
          return;
        }
        if (e.target.closest('[data-deploy-prev]')) {
          if ((deployState.runPage || 1) > 1) loadDeployRuns(deployState.runPage - 1);
          return;
        }
        if (e.target.closest('[data-deploy-next]')) {
          loadDeployRuns((deployState.runPage || 1) + 1);
        }
      });
    }

    renderDeployHistory();
    if (runParam && Number(runParam) > 0) await showDeployRun(Number(runParam), false);
  }

  /* ============================== 页面：操作记录 ============================== */

  const recordFilter = { search: '', protocol: '' };
  let recordPage = 1;

  function recordDuration(sess) {
    if (!sess.ended_at) return '进行中';
    const ms = new Date(sess.ended_at).getTime() - new Date(sess.started_at).getTime();
    if (!isFinite(ms) || ms < 0) return '—';
    if (ms < 1000) return ms + ' ms';
    if (ms < 60000) return (ms / 1000).toFixed(1) + ' 秒';
    const sec = Math.floor(ms / 1000);
    const h = Math.floor(sec / 3600);
    const m = Math.floor((sec % 3600) / 60);
    const s = sec % 60;
    if (h > 0) return h + ' 小时 ' + m + ' 分';
    return m + ' 分 ' + s + ' 秒';
  }

  async function renderRecords(root) {
    const pageSize = 12;
    const qs = new URLSearchParams({ page: String(recordPage), page_size: String(pageSize) });
    if (recordFilter.search) qs.set('search', recordFilter.search);
    if (recordFilter.protocol) qs.set('protocol', recordFilter.protocol);
    const res = await api('/terminal-sessions?' + qs.toString());
    const items = res.items || [];
    const total = res.total || 0;
    const totalPages = Math.max(1, Math.ceil(total / pageSize));
    if (recordPage > totalPages) {
      recordPage = totalPages;
      return renderRecords(root);
    }
    const writable = canWrite();

    const rows = items.map(function (s) {
      const running = s.status === 'running';
      const statusPill = running ? '<span class="pill running">进行中</span>' : '<span class="pill success">已结束</span>';
      const isRdp = (s.protocol || 'ssh') === 'rdp';
      const typeTag = isRdp ? '<span class="tag tag-indigo">RDP 桌面</span>' : '<span class="tag tag-plain">Web 终端</span>';
      const content = isRdp
        ? ((s.video_size || 0) > 0
            ? '录像 ' + esc(sftpFmtSize(s.video_size)) + (s.video_truncated ? '（已达上限）' : '')
            : (running ? '录制中…' : '无录像'))
        : (s.command_count || 0) + ' 条命令';
      return '<tr>' +
        '<td><div class="cell-strong">' + esc(s.host_name || ('主机 #' + s.host_id)) + '</div><div class="cell-sub mono">' + esc(s.ip || '') + '</div></td>' +
        '<td>' + typeTag + '</td>' +
        '<td>' + esc(s.host_user || '—') + '</td>' +
        '<td>' + esc(s.operator || '—') + '</td>' +
        '<td>' + content + '</td>' +
        '<td>' + statusPill + '</td>' +
        '<td class="muted nowrap">' + esc(fmtTime(s.started_at)) + '</td>' +
        '<td class="muted nowrap">' + esc(recordDuration(s)) + '</td>' +
        '<td class="right nowrap"><div class="row-actions">' +
          '<button class="btn ghost sm" data-record-view="' + s.id + '">查看</button>' +
          (writable && !running ? '<button class="icon-btn danger" data-record-del="' + s.id + '" title="删除">' + I.trash + '</button>' : '') +
        '</div></td>' +
      '</tr>';
    }).join('');

    root.innerHTML =
      '<div class="toolbar">' +
        '<form id="record-search-form" class="toolbar-inline">' +
          '<div class="search-box">' + I.search + '<input class="input" id="record-search" placeholder="搜索主机、IP、登录用户、操作人" value="' + esc(recordFilter.search) + '"></div>' +
          '<select class="input input-sm" id="record-protocol-filter" style="width:auto">' +
            '<option value=""' + (!recordFilter.protocol ? ' selected' : '') + '>全部类型</option>' +
            '<option value="ssh"' + (recordFilter.protocol === 'ssh' ? ' selected' : '') + '>Web 终端</option>' +
            '<option value="rdp"' + (recordFilter.protocol === 'rdp' ? ' selected' : '') + '>RDP 桌面</option>' +
          '</select>' +
          '<button class="btn primary" type="submit">查询</button>' +
        '</form>' +
        '<div class="spacer"></div>' +
        '<span class="muted">共 ' + total + ' 条记录</span>' +
      '</div>' +
      '<div class="card">' +
        (items.length
          ? '<div class="table-wrap"><table><thead><tr><th>主机</th><th>类型</th><th>登录用户</th><th>操作人</th><th>记录内容</th><th>状态</th><th>开始时间</th><th>时长</th><th class="right">操作</th></tr></thead><tbody>' + rows + '</tbody></table></div>'
          : emptyState('history', '暂无操作记录', '通过 Web 终端或 RDP 远程桌面连接主机后，操作与录像会自动记录在这里')) +
        '<div class="pager"><span class="muted">第 ' + recordPage + ' / ' + totalPages + ' 页</span><div class="pager-btns">' +
          '<button class="btn ghost sm" id="record-prev"' + (recordPage <= 1 ? ' disabled' : '') + '>上一页</button>' +
          '<button class="btn ghost sm" id="record-next"' + (recordPage >= totalPages ? ' disabled' : '') + '>下一页</button>' +
        '</div></div>' +
      '</div>';

    $('#record-search-form').addEventListener('submit', function (e) {
      e.preventDefault();
      recordFilter.search = $('#record-search').value.trim();
      recordPage = 1;
      refreshContent();
    });
    const protocolFilter = $('#record-protocol-filter');
    if (protocolFilter) {
      protocolFilter.addEventListener('change', function () {
        recordFilter.protocol = protocolFilter.value;
        recordPage = 1;
        refreshContent();
      });
    }
    $('#record-prev').addEventListener('click', function () { if (recordPage > 1) { recordPage--; refreshContent(); } });
    $('#record-next').addEventListener('click', function () { if (recordPage < totalPages) { recordPage++; refreshContent(); } });

    const card = root.querySelector('.card');
    if (card) {
      card.addEventListener('click', async function (e) {
        const view = e.target.closest('[data-record-view]');
        if (view) {
          openTerminalRecordDetail(Number(view.dataset.recordView));
          return;
        }
        const del = e.target.closest('[data-record-del]');
        if (del) {
          const id = Number(del.dataset.recordDel);
          const ok = await confirmDialog({ title: '删除操作记录', message: '确定删除操作记录 #' + id + ' 吗？删除后无法恢复。' });
          if (!ok) return;
          try {
            await api('/terminal-sessions/' + id, { method: 'DELETE' });
            toast('操作记录已删除');
            refreshContent();
          } catch (err) { toast(err.message, 'error'); }
        }
      });
    }
  }

  async function openTerminalRecordDetail(id) {
    let sess;
    try {
      sess = await api('/terminal-sessions/' + id);
    } catch (err) {
      toast(err.message, 'error');
      return;
    }
    const commands = sess.commands || [];
    const running = sess.status === 'running';
    if ((sess.protocol || 'ssh') === 'rdp') {
      openRdpRecordDetail(sess);
      return;
    }
    const statusPill = running ? '<span class="pill running">进行中</span>' : '<span class="pill success">已结束</span>';
    const hostName = sess.host_name || ('主机 #' + sess.host_id);
    const output = sess.output || '';
    const commandsHtml = commands.length
      ? '<div class="record-commands">' + commands.map(function (c) {
          const at = new Date(c.at);
          const t = isNaN(at.getTime()) ? '' : [pad2(at.getHours()), pad2(at.getMinutes()), pad2(at.getSeconds())].join(':');
          return '<div class="record-cmd"><span class="record-cmd-time">' + esc(t) + '</span><code class="record-cmd-text">' + esc(c.command) + '</code></div>';
        }).join('') + '</div>'
      : '<div class="record-empty">本次会话未识别到输入的命令</div>';
    const outputSize = output ? (new Blob([output]).size) : 0;
    const terminalHtml = output
      ? '<div class="record-terminal-wrap">' +
          '<div class="record-terminal-bar"><span class="term-dot red"></span><span class="term-dot amber"></span><span class="term-dot green"></span><span class="record-terminal-label">' + esc(hostName) + ' · ' + esc(sess.host_user || 'root') + '</span></div>' +
          '<div class="record-terminal" id="record-terminal"></div>' +
        '</div>'
      : '<div class="record-empty">暂未记录到返回内容</div>';

    const body =
      '<div class="record-detail">' +
        '<div class="record-hero">' +
          '<div class="record-hero-top">' +
            '<div class="record-hero-host">' +
              '<span class="record-host-icon">' + I.server + '</span>' +
              '<div class="record-host-text"><div class="record-host-name">' + esc(hostName) + '</div><div class="record-host-ip mono">' + esc(sess.ip || '') + '</div></div>' +
            '</div>' +
            '<div class="record-hero-status">' + statusPill + '</div>' +
          '</div>' +
          '<div class="record-meta-grid">' +
            '<div class="record-meta-item"><span class="muted">登录用户</span><span class="mono">' + esc(sess.host_user || '—') + '</span></div>' +
            '<div class="record-meta-item"><span class="muted">操作人</span><span>' + esc(sess.operator || '—') + '</span></div>' +
            '<div class="record-meta-item"><span class="muted">开始时间</span><span>' + esc(fmtTime(sess.started_at)) + '</span></div>' +
            '<div class="record-meta-item"><span class="muted">结束时间</span><span>' + (sess.ended_at ? esc(fmtTime(sess.ended_at)) : '—') + '</span></div>' +
            '<div class="record-meta-item"><span class="muted">时长</span><span>' + esc(recordDuration(sess)) + '</span></div>' +
            '<div class="record-meta-item"><span class="muted">命令数</span><span>' + commands.length + ' 条</span></div>' +
          '</div>' +
        '</div>' +
        (running ? '<div class="record-tip">会话仍在进行中，当前显示的是已记录的内容，结束后会保存完整记录。</div>' : '') +
        (sess.truncated ? '<div class="record-tip record-tip-warn">返回内容超过 1 MiB，仅保留前 1 MiB。</div>' : '') +
        '<div class="record-panel">' +
          '<div class="record-panel-head">' +
            '<div class="record-panel-title">' + I.list + '<span>操作命令</span><span class="record-count">' + commands.length + '</span></div>' +
          '</div>' +
          commandsHtml +
        '</div>' +
        '<div class="record-panel">' +
          '<div class="record-panel-head">' +
            '<div class="record-panel-title">' + I.terminal + '<span>返回记录</span><span class="record-panel-sub">终端只读回放</span></div>' +
            (outputSize ? '<span class="record-panel-meta">' + esc(sftpFmtSize(outputSize)) + '</span>' : '') +
          '</div>' +
          terminalHtml +
        '</div>' +
      '</div>';

    let replayTerm = null;
    let replayFit = null;
    let resizeHandler = null;
    openModal({
      title: '操作记录 #' + sess.id,
      body: body,
      xwide: true,
      hideOk: true,
      cancelText: '关闭',
      onClose: function () {
        if (resizeHandler) {
          window.removeEventListener('resize', resizeHandler);
          resizeHandler = null;
        }
        if (replayTerm) {
          try { replayTerm.dispose(); } catch (e) { /* ignore */ }
          replayTerm = null;
          replayFit = null;
        }
      }
    });

    const container = $('#record-terminal');
    if (container && output && window.Terminal) {
      replayTerm = new Terminal({
        disableStdin: true,
        cursorBlink: false,
        fontSize: 13,
        fontFamily: 'Menlo, Monaco, Consolas, "Liberation Mono", monospace',
        scrollback: 5000,
        theme: {
          background: '#0b1220',
          foreground: '#dbe4f3',
          selectionBackground: 'rgba(79,110,247,0.40)'
        }
      });
      if (window.FitAddon && window.FitAddon.FitAddon) {
        replayFit = new FitAddon.FitAddon();
        replayTerm.loadAddon(replayFit);
      }
      replayTerm.open(container);
      if (replayFit) {
        try { replayFit.fit(); } catch (e) { /* ignore */ }
        resizeHandler = debounce(function () {
          if (replayFit) {
            try { replayFit.fit(); } catch (e) { /* ignore */ }
          }
        }, 120);
        window.addEventListener('resize', resizeHandler);
      }
      replayTerm.write(output);
    }
  }

  function openRdpRecordDetail(sess) {
    const running = sess.status === 'running';
    const statusPill = running ? '<span class="pill running">录制中</span>' : '<span class="pill success">已结束</span>';
    const hostName = sess.host_name || ('主机 #' + sess.host_id);
    const videoSize = Number(sess.video_size) || 0;
    const hasVideo = videoSize > 0;
    const resolution = sess.resolution || '—';
    const reason = sess.disconnect_reason || '—';
    const videoHtml = hasVideo
      ? '<div class="record-terminal-wrap">' +
          '<video id="rdp-record-video" class="rdp-record-video" controls playsinline preload="metadata"></video>' +
          '<div id="rdp-record-video-status" class="record-empty">正在加载录像…</div>' +
        '</div>'
      : (running
          ? '<div class="record-empty">会话仍在进行中，录像将在会话结束后可回放。</div>'
          : '<div class="record-empty">本次会话没有保存录像（浏览器不支持画面录制，或录制过程未产生画面数据）。</div>');

    const body =
      '<div class="record-detail">' +
        '<div class="record-hero">' +
          '<div class="record-hero-top">' +
            '<div class="record-hero-host">' +
              '<span class="record-host-icon">' + I.desktop + '</span>' +
              '<div class="record-host-text"><div class="record-host-name">' + esc(hostName) + '</div><div class="record-host-ip mono">' + esc(sess.ip || '') + '</div></div>' +
            '</div>' +
            '<div class="record-hero-status">' + statusPill + '</div>' +
          '</div>' +
          '<div class="record-meta-grid">' +
            '<div class="record-meta-item"><span class="muted">Windows 用户</span><span class="mono">' + esc(sess.host_user || '—') + '</span></div>' +
            '<div class="record-meta-item"><span class="muted">操作人</span><span>' + esc(sess.operator || '—') + '</span></div>' +
            '<div class="record-meta-item"><span class="muted">开始时间</span><span>' + esc(fmtTime(sess.started_at)) + '</span></div>' +
            '<div class="record-meta-item"><span class="muted">结束时间</span><span>' + (sess.ended_at ? esc(fmtTime(sess.ended_at)) : '—') + '</span></div>' +
            '<div class="record-meta-item"><span class="muted">时长</span><span>' + esc(recordDuration(sess)) + '</span></div>' +
            '<div class="record-meta-item"><span class="muted">分辨率</span><span>' + esc(resolution) + '</span></div>' +
            '<div class="record-meta-item"><span class="muted">结束原因</span><span>' + esc(reason) + '</span></div>' +
            '<div class="record-meta-item"><span class="muted">录像大小</span><span>' + (hasVideo ? esc(sftpFmtSize(videoSize)) : '—') + '</span></div>' +
          '</div>' +
        '</div>' +
        (sess.video_truncated ? '<div class="record-tip record-tip-warn">录像已超过单会话存储上限，仅保留前面的内容。</div>' : '') +
        '<div class="record-panel">' +
          '<div class="record-panel-head">' +
            '<div class="record-panel-title">' + I.desktop + '<span>桌面录像</span><span class="record-panel-sub">浏览器内录制，平台保存与回放</span></div>' +
            (hasVideo ? '<span class="record-panel-meta">' + esc(sftpFmtSize(videoSize)) + '</span>' : '') +
          '</div>' +
          videoHtml +
        '</div>' +
      '</div>';

    let objectUrl = null;
    const modal = openModal({
      title: '操作记录 #' + sess.id,
      body: body,
      xwide: true,
      hideOk: true,
      cancelText: '关闭',
      onClose: function () {
        const video = $('#rdp-record-video');
        if (video) {
          try { video.pause(); } catch (e) { /* ignore */ }
          video.removeAttribute('src');
          try { video.load(); } catch (e) { /* ignore */ }
        }
        if (objectUrl) {
          try { URL.revokeObjectURL(objectUrl); } catch (e) { /* ignore */ }
          objectUrl = null;
        }
      }
    });
    if (!hasVideo) return;
    const video = $('#rdp-record-video');
    const statusEl = $('#rdp-record-video-status');
    (async function loadVideo() {
      try {
        const res = await fetch('/api/rdp-sessions/' + sess.id + '/video', {
          headers: state.token ? { Authorization: 'Bearer ' + state.token } : {}
        });
        if (res.status === 401) {
          logout(false);
          throw new Error('登录已过期，请重新登录');
        }
        if (!res.ok) {
          let msg = '加载录像失败';
          try {
            const data = await res.json();
            if (data && data.error) msg = data.error;
          } catch (e) { /* ignore */ }
          throw new Error(msg);
        }
        const blob = await res.blob();
        objectUrl = URL.createObjectURL(blob);
        if (!document.body.contains(video)) return;
        video.src = objectUrl;
        if (statusEl) statusEl.style.display = 'none';
        video.addEventListener('error', function () {
          if (statusEl) {
            statusEl.style.display = '';
            statusEl.textContent = '录像无法播放（录制可能异常中断，或当前浏览器不支持该视频格式）';
          }
        });
      } catch (e) {
        if (statusEl) {
          statusEl.style.display = '';
          statusEl.textContent = (e && e.message) ? e.message : '加载录像失败';
        }
      }
    })();
  }

  /* ============================== 页面：系统设置 ============================== */

  async function renderSettings(root) {
    const data = await api('/settings');
    const days = Number(data.operation_record_retention_days) || 0;
    const total = Number(data.operation_record_total) || 0;
    const idle = Number(data.session_idle_timeout_minutes) || 0;
    const presets = [7, 30, 90, 180, 365];
    const idlePresets = [15, 30, 60, 120, 240];
    root.innerHTML =
      '<div class="settings-page">' +
        '<div class="settings-hero">' +
          '<div class="settings-hero-main">' +
            '<span class="settings-hero-icon">' + I.settings + '</span>' +
            '<div>' +
              '<div class="settings-hero-title">策略概览</div>' +
              '<div class="settings-hero-sub">所有修改保存后立即生效，关键设置变更会记入审计日志</div>' +
            '</div>' +
          '</div>' +
          '<div class="settings-hero-stats">' +
            '<div class="settings-stat"><span class="settings-stat-label">操作记录</span><span class="settings-stat-value">' + total + ' 条</span></div>' +
            '<div class="settings-stat"><span class="settings-stat-label">记录留存</span><span class="settings-stat-value">' + (days > 0 ? days + ' 天' : '永久保留') + '</span></div>' +
            '<div class="settings-stat"><span class="settings-stat-label">会话超时</span><span class="settings-stat-value">' + (idle > 0 ? idle + ' 分钟' : '不限制') + '</span></div>' +
          '</div>' +
        '</div>' +
        '<div class="settings-grid">' +
          '<section class="card settings-card">' +
            '<div class="card-head settings-card-head">' +
              '<div class="settings-card-title">' +
                '<span class="settings-card-icon record">' + I.history + '</span>' +
                '<div><h3>操作记录</h3><div class="settings-card-sub">管理 Web 终端与 RDP 桌面操作记录的保存期限与过期清理</div></div>' +
              '</div>' +
              '<span class="settings-head-meta">当前共有 ' + total + ' 条操作记录</span>' +
            '</div>' +
            '<div class="card-body settings-card-body">' +
              '<div class="settings-field">' +
                '<div class="settings-label">操作记录保存时间</div>' +
                '<div class="hint">超过保存期限的已结束记录会被自动清理（保存设置时立即执行，并每小时自动清理一次）；进行中的会话不会被清理。填写 0 表示永久保留。</div>' +
              '</div>' +
              '<div class="settings-control-box">' +
                '<div class="setting-input-wrap">' +
                  '<input class="input" type="number" id="setting-retention-days" min="0" max="3650" step="1" value="' + days + '">' +
                  '<span class="setting-unit">天</span>' +
                '</div>' +
                '<div class="setting-presets">' +
                  presets.map(function (n) { return '<button type="button" class="chip" data-retention-preset="' + n + '">' + n + ' 天</button>'; }).join('') +
                  '<button type="button" class="chip" data-retention-preset="0">永久保留</button>' +
                '</div>' +
              '</div>' +
              '<div class="settings-summary ' + (days > 0 ? 'active' : 'muted') + '">' +
                '<span class="settings-summary-icon">' + (days > 0 ? I.history : I.info) + '</span>' +
                '<div class="settings-summary-main">' +
                  '<div class="settings-summary-line"><span class="tag ' + (days > 0 ? 'tag-indigo' : 'tag-plain') + '">当前策略：' + (days > 0 ? '保留 ' + days + ' 天' : '永久保留') + '</span></div>' +
                  '<div class="settings-summary-desc">' + (days > 0 ? '保存后，超过 ' + days + ' 天的已结束操作记录会被清理' : '所有操作记录一直保留，直到手动删除') + '</div>' +
                '</div>' +
              '</div>' +
              '<div class="settings-actions">' +
                '<button class="btn primary" id="btn-save-settings">' + I.check + '保存设置</button>' +
                '<button class="btn ghost" id="btn-cleanup-records">' + I.trash + '立即清理过期记录</button>' +
              '</div>' +
            '</div>' +
          '</section>' +
          '<section class="card settings-card">' +
            '<div class="card-head settings-card-head">' +
              '<div class="settings-card-title">' +
                '<span class="settings-card-icon session">' + I.clock + '</span>' +
                '<div><h3>会话设置</h3><div class="settings-card-sub">Web 终端与 RDP 远程桌面的空闲断开策略</div></div>' +
              '</div>' +
              '<span class="settings-head-meta">适用于 Web 终端与 RDP 桌面</span>' +
            '</div>' +
            '<div class="card-body settings-card-body">' +
              '<div class="settings-field">' +
                '<div class="settings-label">会话无操作超时时间</div>' +
                '<div class="hint">Web 终端或 RDP 远程桌面在指定时间内无键盘、鼠标操作时自动断开并结束会话；填写 0 表示不限制，最长 1440 分钟（24 小时）。新设置对已连接会话同样生效（后台每隔数秒检查一次）。</div>' +
              '</div>' +
              '<div class="settings-control-box">' +
                '<div class="setting-input-wrap">' +
                  '<input class="input" type="number" id="setting-idle-timeout" min="0" max="1440" step="1" value="' + idle + '">' +
                  '<span class="setting-unit">分钟</span>' +
                '</div>' +
                '<div class="setting-presets">' +
                  idlePresets.map(function (n) { return '<button type="button" class="chip" data-idle-preset="' + n + '">' + n + ' 分钟</button>'; }).join('') +
                  '<button type="button" class="chip" data-idle-preset="0">不限制</button>' +
                '</div>' +
              '</div>' +
              '<div class="settings-summary ' + (idle > 0 ? 'active' : 'muted') + '">' +
                '<span class="settings-summary-icon">' + (idle > 0 ? I.clock : I.info) + '</span>' +
                '<div class="settings-summary-main">' +
                  '<div class="settings-summary-line"><span class="tag ' + (idle > 0 ? 'tag-indigo' : 'tag-plain') + '">当前策略：' + (idle > 0 ? '无操作 ' + idle + ' 分钟自动断开' : '不自动断开') + '</span></div>' +
                  '<div class="settings-summary-desc">' + (idle > 0 ? '会话在 ' + idle + ' 分钟内无操作将被自动断开' : '会话保持连接，直到手动关闭或网络中断') + '</div>' +
                '</div>' +
              '</div>' +
              '<div class="settings-actions">' +
                '<button class="btn primary" id="btn-save-idle-timeout">' + I.check + '保存会话超时设置</button>' +
              '</div>' +
            '</div>' +
          '</section>' +
        '</div>' +
      '</div>';

    const input = $('#setting-retention-days');
    function syncPresets(inputEl, attr) {
      $$('[data-' + attr + ']').forEach(function (b) {
        b.classList.toggle('active', b.getAttribute('data-' + attr) === String(inputEl.value).trim());
      });
    }
    $$('[data-retention-preset]').forEach(function (btn) {
      btn.addEventListener('click', function () {
        input.value = btn.dataset.retentionPreset;
        syncPresets(input, 'retention-preset');
        input.focus();
      });
    });
    input.addEventListener('input', function () { syncPresets(input, 'retention-preset'); });
    syncPresets(input, 'retention-preset');
    $('#btn-save-settings').addEventListener('click', async function () {
      const raw = String(input.value || '').trim();
      if (!/^\d+$/.test(raw)) { toast('请输入有效的保存天数（0-3650 的整数）', 'error'); return; }
      const n = Number(raw);
      if (n < 0 || n > 3650) { toast('保存天数必须在 0-3650 之间（0 表示永久保留）', 'error'); return; }
      const btn = $('#btn-save-settings');
      btn.disabled = true;
      btn.textContent = '保存中…';
      try {
        const res = await api('/settings', { method: 'PUT', body: { operation_record_retention_days: n } });
        const cleaned = Number(res.cleaned) || 0;
        toast('设置已保存' + (cleaned > 0 ? '，已清理 ' + cleaned + ' 条过期记录' : ''));
        refreshContent();
      } catch (err) {
        toast(err.message, 'error');
        btn.disabled = false;
        btn.textContent = '保存设置';
      }
    });
    const idleInput = $('#setting-idle-timeout');
    $$('[data-idle-preset]').forEach(function (btn) {
      btn.addEventListener('click', function () {
        idleInput.value = btn.dataset.idlePreset;
        syncPresets(idleInput, 'idle-preset');
        idleInput.focus();
      });
    });
    idleInput.addEventListener('input', function () { syncPresets(idleInput, 'idle-preset'); });
    syncPresets(idleInput, 'idle-preset');
    $('#btn-save-idle-timeout').addEventListener('click', async function () {
      const raw = String(idleInput.value || '').trim();
      if (!/^\d+$/.test(raw)) { toast('请输入有效的会话无操作超时分钟数（0-1440 的整数）', 'error'); return; }
      const n = Number(raw);
      if (n < 0 || n > 1440) { toast('会话超时时间必须在 0-1440 分钟之间（0 表示不限制）', 'error'); return; }
      const btn = $('#btn-save-idle-timeout');
      btn.disabled = true;
      btn.textContent = '保存中…';
      try {
        await api('/settings', { method: 'PUT', body: { session_idle_timeout_minutes: n } });
        toast(n > 0 ? '会话无操作超时已设置为 ' + n + ' 分钟' : '会话无操作超时已关闭（不限制）');
        refreshContent();
      } catch (err) {
        toast(err.message, 'error');
        btn.disabled = false;
        btn.textContent = '保存会话超时设置';
      }
    });
    $('#btn-cleanup-records').addEventListener('click', async function () {
      const btn = $('#btn-cleanup-records');
      btn.disabled = true;
      btn.textContent = '清理中…';
      try {
        const res = await api('/settings/cleanup-records', { method: 'POST' });
        const cleaned = Number(res.cleaned) || 0;
        if (Number(res.retention_days) === 0) {
          toast('当前为永久保留，未执行清理', 'info');
        } else if (cleaned > 0) {
          toast('已清理 ' + cleaned + ' 条过期记录');
        } else {
          toast('没有需要清理的过期记录', 'info');
        }
        refreshContent();
      } catch (err) {
        toast(err.message, 'error');
        btn.disabled = false;
        btn.textContent = '立即清理过期记录';
      }
    });
  }

  /* ============================== 页面：审计日志 ============================== */

  const auditFilter = { search: '', action: '', username: '' };
  let auditPage = 1;

  async function renderAudits(root) {
    const pageSize = 15;
    const qs = new URLSearchParams({ page: String(auditPage), page_size: String(pageSize) });
    if (auditFilter.search) qs.set('search', auditFilter.search);
    if (auditFilter.action) qs.set('action', auditFilter.action);
    if (auditFilter.username) qs.set('username', auditFilter.username);
    const res = await api('/audits?' + qs.toString());
    const items = res.items || [];
    const total = res.total || 0;
    const totalPages = Math.max(1, Math.ceil(total / pageSize));
    if (auditPage > totalPages) {
      auditPage = totalPages;
      return renderAudits(root);
    }

    const rows = items.map(function (a) {
      const danger = /删除|失败/.test(a.action || '');
      const good = /登录$/.test(a.action || '');
      return '<tr>' +
        '<td class="muted nowrap">' + esc(fmtTime(a.created_at)) + '</td>' +
        '<td>' + esc(a.username || '—') + '</td>' +
        '<td><span class="tag ' + (danger ? 'tag-red' : good ? 'tag-green' : 'tag-indigo') + '">' + esc(a.action) + '</span></td>' +
        '<td>' + esc(a.target || '—') + '</td>' +
        '<td><div class="detail-cell" title="' + esc(a.detail || '') + '">' + esc(a.detail || '—') + '</div></td>' +
        '<td class="mono muted">' + esc(a.ip || '—') + '</td>' +
      '</tr>';
    }).join('');

    root.innerHTML =
      '<div class="toolbar">' +
        '<form id="audit-filter-form" class="toolbar-inline">' +
          '<div class="search-box">' + I.search + '<input class="input" id="audit-search" placeholder="搜索对象或详情" value="' + esc(auditFilter.search) + '"></div>' +
          '<input class="input" id="audit-action" placeholder="操作类型，如 删除" style="width:150px" value="' + esc(auditFilter.action) + '">' +
          '<input class="input" id="audit-username" placeholder="用户名" style="width:130px" value="' + esc(auditFilter.username) + '">' +
          '<button class="btn primary" type="submit">查询</button>' +
          '<button class="btn ghost" type="button" id="audit-reset">重置</button>' +
        '</form>' +
      '</div>' +
      '<div class="card">' +
        (items.length
          ? '<div class="table-wrap"><table><thead><tr><th>时间</th><th>用户</th><th>操作</th><th>对象</th><th>详情</th><th>IP</th></tr></thead><tbody>' + rows + '</tbody></table></div>'
          : emptyState('list', '暂无审计记录', '登录与关键操作会自动记录在这里')) +
        '<div class="pager"><span class="muted">共 ' + total + ' 条</span><div class="pager-btns">' +
          '<span class="muted">第 ' + auditPage + ' / ' + totalPages + ' 页</span>' +
          '<button class="btn ghost sm" id="audit-prev"' + (auditPage <= 1 ? ' disabled' : '') + '>上一页</button>' +
          '<button class="btn ghost sm" id="audit-next"' + (auditPage >= totalPages ? ' disabled' : '') + '>下一页</button>' +
        '</div></div>' +
      '</div>';

    $('#audit-filter-form').addEventListener('submit', function (e) {
      e.preventDefault();
      auditFilter.search = $('#audit-search').value.trim();
      auditFilter.action = $('#audit-action').value.trim();
      auditFilter.username = $('#audit-username').value.trim();
      auditPage = 1;
      refreshContent();
    });
    $('#audit-reset').addEventListener('click', function () {
      auditFilter.search = '';
      auditFilter.action = '';
      auditFilter.username = '';
      auditPage = 1;
      refreshContent();
    });
    $('#audit-prev').addEventListener('click', function () {
      if (auditPage > 1) { auditPage--; refreshContent(); }
    });
    $('#audit-next').addEventListener('click', function () {
      if (auditPage < totalPages) { auditPage++; refreshContent(); }
    });
  }

  /* ============================== 页面：用户管理 ============================== */

  let userCache = [];

  async function renderUsers(root) {
    const res = await api('/users');
    const users = res.items || [];
    userCache = users;
    const selfId = state.user.id;

    const rows = users.map(function (u) {
      const name = u.display_name || u.username;
      const initial = String(name).trim().charAt(0).toUpperCase() || 'U';
      return '<tr>' +
        '<td><div class="user-cell"><div class="avatar sm">' + esc(initial) + '</div><div><div class="cell-strong">' + esc(u.username) + '</div><div class="cell-sub">' + esc(name) + '</div></div></div></td>' +
        '<td><span class="tag ' + (u.role === 'admin' ? 'tag-indigo' : u.role === 'operator' ? 'tag-green' : 'tag-plain') + '">' + esc(ROLE_LABELS[u.role] || u.role) + '</span></td>' +
        '<td class="muted nowrap">' + esc(fmtTime(u.created_at)) + '</td>' +
        '<td class="right nowrap"><div class="row-actions">' +
          '<button class="icon-btn" data-edit-user="' + u.id + '" title="编辑">' + I.edit + '</button>' +
          (u.id === selfId ? '' : '<button class="icon-btn danger" data-del-user="' + u.id + '" title="删除">' + I.trash + '</button>') +
        '</div></td>' +
      '</tr>';
    }).join('');

    root.innerHTML =
      '<div class="toolbar">' +
        '<span class="muted">共 ' + users.length + ' 个账号</span>' +
        '<div class="spacer"></div>' +
        '<button class="btn primary" id="btn-add-user">' + I.plus + '新增用户</button>' +
      '</div>' +
      '<div class="card">' +
        '<div class="table-wrap"><table><thead><tr><th>用户</th><th>角色</th><th>创建时间</th><th class="right">操作</th></tr></thead><tbody>' + rows + '</tbody></table></div>' +
      '</div>';

    $('#btn-add-user').addEventListener('click', function () { openUserModal(null); });

    const card = root.querySelector('.card');
    if (card) {
      card.addEventListener('click', async function (e) {
        const edit = e.target.closest('[data-edit-user]');
        if (edit) {
          const user = userCache.find(function (u) { return u.id === Number(edit.dataset.editUser); });
          if (user) openUserModal(user);
          return;
        }
        const del = e.target.closest('[data-del-user]');
        if (del) {
          const id = Number(del.dataset.delUser);
          const user = userCache.find(function (u) { return u.id === id; });
          if (!user) return;
          const ok = await confirmDialog({ title: '删除用户', message: '确定删除用户「' + user.username + '」吗？删除后该账号将无法登录。' });
          if (!ok) return;
          try {
            await api('/users/' + id, { method: 'DELETE' });
            toast('用户已删除');
            refreshContent();
          } catch (err) { toast(err.message, 'error'); }
        }
      });
    }
  }

  function openUserModal(user) {
    const isEdit = !!user;
    const role = user ? user.role : 'operator';
    const body =
      '<form id="user-form" class="form-grid" autocomplete="off">' +
        '<div class="field"><label class="required">用户名</label><input class="input" name="username" value="' + esc(user ? user.username : '') + '"' + (isEdit ? ' disabled' : '') + ' placeholder="3-32 位字母、数字或 _ . -"></div>' +
        '<div class="field"><label>' + (isEdit ? '显示名称' : '显示名称') + '</label><input class="input" name="display_name" value="' + esc(user ? user.display_name : '') + '" placeholder="可选，默认与用户名相同"></div>' +
        '<div class="field"><label class="required">角色</label><select class="input" name="role">' +
          '<option value="admin"' + (role === 'admin' ? ' selected' : '') + '>管理员 · 全部权限</option>' +
          '<option value="operator"' + (role === 'operator' ? ' selected' : '') + '>操作员 · 可管理主机并执行命令</option>' +
          '<option value="viewer"' + (role === 'viewer' ? ' selected' : '') + '>只读成员 · 仅可查看</option>' +
        '</select></div>' +
        '<div class="field"><label' + (isEdit ? '' : ' class="required"') + '>' + (isEdit ? '重置密码' : '登录密码') + '</label><input class="input" type="password" name="password" autocomplete="new-password" placeholder="' + (isEdit ? '留空则不修改密码' : '至少 6 位') + '"></div>' +
      '</form>';

    openModal({
      title: isEdit ? '编辑用户' : '新增用户',
      body: body,
      okText: isEdit ? '保存修改' : '创建用户',
      onOk: async function () {
        const form = $('#user-form');
        const fd = new FormData(form);
        const password = String(fd.get('password') || '');
        const displayName = String(fd.get('display_name') || '').trim();
        const roleVal = String(fd.get('role') || 'operator');
        if (isEdit) {
          if (password && password.length < 6) { toast('密码长度至少为 6 位', 'error'); return false; }
          const payload = { display_name: displayName || user.username, role: roleVal };
          if (password) payload.password = password;
          await api('/users/' + user.id, { method: 'PUT', body: payload });
          toast('用户已更新');
        } else {
          const username = String(fd.get('username') || '').trim();
          if (!/^[a-zA-Z0-9_.-]{3,32}$/.test(username)) { toast('用户名为 3-32 位字母、数字或 _ . -', 'error'); return false; }
          if (password.length < 6) { toast('密码长度至少为 6 位', 'error'); return false; }
          await api('/users', { method: 'POST', body: { username: username, password: password, display_name: displayName, role: roleVal } });
          toast('用户已创建');
        }
        if (isEdit && user.id === state.user.id) {
          /* 当前用户自己的显示名可能变化，刷新外壳 */
          try {
            const me = await api('/auth/me');
            state.user = me;
            saveAuth();
            renderShell();
          } catch (e) { /* ignore */ }
        }
        refreshContent();
      }
    });
  }

  /* ============================== 页面：权限管理（预览） ============================== */

  const PERMISSION_PREVIEW_ACTIONS = [
    { key: 'view', label: '查看' },
    { key: 'list', label: '列表' },
    { key: 'create', label: '创建' },
    { key: 'update', label: '修改' },
    { key: 'delete', label: '删除' }
  ];
  const PERMISSION_PREVIEW_ROLES = [
    { key: 'admin', code: 'system-admin', name: '系统管理员', description: '拥有平台全部权限，不参与资源权限限制', scope: '全局' },
    { key: 'operator', code: 'system-operator', name: '操作员', description: '执行日常主机与运维操作', scope: '全局' },
    { key: 'viewer', code: 'system-viewer', name: '只读成员', description: '只读查看平台资源', scope: '全局' }
  ];
  const PERMISSION_PREVIEW_STORAGE_KEY = 'opsdeck_permission_preview_v1';
  const PERMISSION_PREVIEW_ROLE_KEY = 'opsdeck_permission_preview_role';

  function permissionPreviewSaved() {
    try {
      const raw = localStorage.getItem(PERMISSION_PREVIEW_STORAGE_KEY);
      const data = raw ? JSON.parse(raw) : {};
      return data && typeof data === 'object' ? data : {};
    } catch (e) {
      return {};
    }
  }

  function permissionPreviewPluginVerb(action) {
    const fixed = {
      host_list: 'list', host_add: 'create', host_edit: 'update', host_delete: 'delete',
      overview: 'view', list_vms: 'list', vm_power: 'update', snapshot_data: 'view',
      snapshots: 'update', guest_os_list: 'list', vm_inventory: 'list', vm_detail: 'view',
      vm_console_ticket: 'view', create_vm: 'create', clone_vm: 'create', reconfigure_vm: 'update',
      register_vm: 'create', unregister_vm: 'delete', delete_vm: 'delete', datastores: 'update'
    };
    const id = String((action && action.id) || '').toLowerCase();
    if (fixed[id]) return fixed[id];
    const text = (id + ' ' + String((action && action.name) || '')).toLowerCase();
    if (/(delete|remove|unregister|destroy|删除|移除|销毁|注销)/.test(text)) return 'delete';
    if (/(create|add|clone|register|创建|添加|注册|克隆)/.test(text)) return 'create';
    if (/(edit|update|reconfigure|power|snapshot|move|mkdir|修改|编辑|电源|快照|移动|重命名)/.test(text)) return 'update';
    if (/(list|inventory|menu|列表|清单)/.test(text)) return 'list';
    return 'view';
  }

  function permissionPreviewBuildCatalog(data) {
    const hosts = data.hosts || [];
    const groups = data.groups || [];
    const plugins = data.plugins || [];
    const all = ['view', 'list', 'create', 'update', 'delete'];
    const catalog = [];
    const seenGroup = {};
    groups.forEach(function (group) {
      const members = hosts.filter(function (host) { return (host.group_name || '默认分组') === group.name; });
      const resources = [{ key: 'group:' + group.id + ':all', name: '*', subtitle: '该分组全部主机（' + members.length + ' 台）', actions: all.slice(), accountNote: '按主机账号' }];
      members.forEach(function (host) {
        resources.push({
          key: 'host:' + host.id,
          name: host.name,
          subtitle: (host.protocol || 'ssh').toUpperCase() + ' · ' + host.ip,
          actions: ['view', 'update', 'delete'],
          accounts: host.accounts || []
        });
      });
      seenGroup[group.name] = true;
      catalog.push({ key: 'hostgroup:' + group.id, source: 'host', label: group.name, resources: resources });
    });
    const orphanHosts = hosts.filter(function (host) { return !seenGroup[host.group_name || '默认分组']; });
    if (orphanHosts.length) {
      catalog.push({
        key: 'hostgroup:other', source: 'host', label: '未分组资产',
        resources: orphanHosts.map(function (host) {
          return { key: 'host:' + host.id, name: host.name, subtitle: (host.protocol || 'ssh').toUpperCase() + ' · ' + host.ip, actions: ['view', 'update', 'delete'], accounts: host.accounts || [] };
        })
      });
    }
    catalog.push({
      key: 'ops', source: 'ops', label: '运维操作',
      resources: [
        { key: 'ops:terminal', name: 'Web 终端', subtitle: '会话与终端连接', actions: ['view', 'list', 'create', 'delete'] },
        { key: 'ops:rdp', name: 'RDP 远程桌面', subtitle: '远程桌面连接与录像', actions: ['view', 'list', 'create', 'delete'] },
        { key: 'ops:sftp', name: 'SFTP 文件传输', subtitle: '浏览、上传与下载', actions: ['list', 'create'] },
        { key: 'ops:exec', name: '批量执行', subtitle: '命令执行与执行记录', actions: ['view', 'list', 'create', 'delete'] },
        { key: 'ops:deploy', name: '一键部署', subtitle: '部署模板与部署记录', actions: ['view', 'list', 'create', 'update', 'delete'] },
        { key: 'ops:cron', name: '定时任务', subtitle: '周期任务与手动触发', actions: all.slice() }
      ]
    });
    catalog.push({
      key: 'system', source: 'system', label: '系统管理',
      resources: [
        { key: 'system:users', name: '用户管理', subtitle: '平台用户与角色', actions: all.slice() },
        { key: 'system:settings', name: '系统设置', subtitle: '运行参数与清理策略', actions: ['view', 'update'] },
        { key: 'system:audits', name: '审计日志', subtitle: '平台操作审计', actions: ['view', 'list'] },
        { key: 'system:sessions', name: '操作记录', subtitle: '终端与远程桌面记录', actions: ['view', 'list', 'delete'] },
        { key: 'system:plugins', name: '插件中心', subtitle: '安装、升级、启停与卸载', actions: all.slice() }
      ]
    });
    plugins.forEach(function (plugin) {
      const actions = (plugin.actions || []).map(function (action) {
        const verb = permissionPreviewPluginVerb(action);
        return {
          key: 'plugin:' + plugin.key + ':' + action.id,
          name: action.name || action.id,
          subtitle: 'action: ' + action.id + ' · 自动归类: ' + (PERMISSION_PREVIEW_ACTIONS.find(function (a) { return a.key === verb; }) || {}).label,
          actions: [verb],
          pluginVerb: verb
        };
      });
      if (!actions.length) {
        actions.push({ key: 'plugin:' + plugin.key + ':*', name: '插件页面访问', subtitle: plugin.version ? 'v' + plugin.version : '', actions: ['view'] });
      }
      catalog.push({
        key: 'plugin:' + plugin.key, source: 'plugin', label: '插件 · ' + plugin.name,
        pluginType: plugin.type, pluginVersion: plugin.version, resources: actions
      });
    });
    return { groups: catalog, hosts: hosts, users: data.users || [], plugins: plugins };
  }

  function permissionPreviewDefaultChecked(roleKey, group, actionKey) {
    if (roleKey === 'admin') return true;
    if (roleKey === 'viewer') return actionKey === 'view' || actionKey === 'list';
    if (group.source === 'system') return actionKey === 'view' || actionKey === 'list';
    if (group.source === 'plugin') return group.pluginType === 'remote';
    return true;
  }

  function permissionPreviewAccountCell(roleKey, resource) {
    if (resource.accountNote) return '<span class="muted">' + esc(resource.accountNote) + '</span>';
    if (!Array.isArray(resource.accounts)) return '<span class="muted">—</span>';
    if (!resource.accounts.length) return '<span class="muted">未绑定资产账号</span>';
    return resource.accounts.map(function (account) {
      let allowed = false;
      if (roleKey === 'admin') allowed = true;
      else if (roleKey === 'operator') allowed = !!account.is_default;
      return '<span class="tag ' + (allowed ? 'tag-green' : 'tag-plain') + '" title="' + (allowed ? '当前角色可用' : '当前角色不可用或不在默认账号规则内') + '">' +
        esc(account.name) + '（' + esc(account.username) + '）' + (account.is_default ? ' · 默认' : '') + '</span>';
    }).join(' ');
  }

  async function renderPermissionsPreview(root) {
    const results = await Promise.all([api('/users'), api('/hosts'), api('/groups'), api('/plugins')]);
    const data = {
      users: results[0].items || [],
      hosts: results[1].items || [],
      groups: results[2].items || [],
      plugins: results[3].items || []
    };
    const catalog = permissionPreviewBuildCatalog(data);
    const saved = permissionPreviewSaved();
    let roleKey = 'admin';
    try { roleKey = localStorage.getItem(PERMISSION_PREVIEW_ROLE_KEY) || 'admin'; } catch (e) { /* ignore */ }
    if (!PERMISSION_PREVIEW_ROLES.some(function (role) { return role.key === roleKey; })) roleKey = 'admin';
    const role = PERMISSION_PREVIEW_ROLES.find(function (item) { return item.key === roleKey; });
    const roleUsers = data.users.filter(function (user) { return user.role === roleKey; });
    const savedRole = saved[roleKey] || {};

    const rowsHtml = catalog.groups.map(function (group) {
      return group.resources.map(function (resource, index) {
        const rowStart = index === 0
          ? '<td rowspan="' + group.resources.length + '" class="pp-group-cell"><div class="cell-strong">' + esc(group.label) + '</div>' +
            (group.source === 'plugin' ? '<div class="cell-sub">自动生成 · ' + group.resources.length + ' 项</div>' : '<div class="cell-sub">' + group.resources.length + ' 项资源</div>') + '</td>'
          : '';
        const checks = PERMISSION_PREVIEW_ACTIONS.map(function (action) {
          const applicable = (resource.actions || []).indexOf(action.key) >= 0;
          const key = roleKey + '|' + group.key + '|' + resource.key + '|' + action.key;
          const checked = Object.prototype.hasOwnProperty.call(savedRole, key)
            ? !!savedRole[key]
            : (applicable && permissionPreviewDefaultChecked(roleKey, group, action.key));
          return '<td class="pp-check-cell">' +
            '<input class="pp-check" type="checkbox" data-pp-key="' + esc(key) + '"' + (checked ? ' checked' : '') + (applicable ? '' : ' disabled') + ' aria-label="' + esc(resource.name + ' ' + action.label) + '">' +
            '</td>';
        }).join('');
        return '<tr class="pp-resource-row">' + rowStart +
          '<td><div class="cell-strong">' + esc(resource.name) + '</div>' + (resource.subtitle ? '<div class="cell-sub">' + esc(resource.subtitle) + '</div>' : '') + '</td>' +
          '<td class="pp-account-cell">' + permissionPreviewAccountCell(roleKey, resource) + '</td>' +
          checks + '</tr>';
      }).join('');
    }).join('');

    const roleOptions = PERMISSION_PREVIEW_ROLES.map(function (item) {
      const count = data.users.filter(function (user) { return user.role === item.key; }).length;
      return '<option value="' + item.key + '"' + (item.key === roleKey ? ' selected' : '') + '>' + esc(item.name) + '（' + count + ' 人）</option>';
    }).join('');
    const userRows = roleUsers.length
      ? roleUsers.map(function (user) {
          return '<tr><td class="cell-strong">' + esc(user.username) + '</td><td>' + esc(user.display_name || '—') + '</td><td><span class="tag ' + (user.role === 'admin' ? 'tag-indigo' : user.role === 'operator' ? 'tag-green' : 'tag-plain') + '">' + esc(ROLE_LABELS[user.role] || user.role) + '</span></td><td class="muted">当前按 users.role 关联</td></tr>';
        }).join('')
      : '<tr><td colspan="4"><div class="muted" style="padding:20px;text-align:center">该角色暂无关联用户</div></td></tr>';

    root.innerHTML =
      '<div class="notice" style="margin-bottom:12px"><strong>预览版</strong>：按 Kuboard 的角色权限矩阵展示当前资产、功能资源与已安装插件动作；勾选结果只保存在当前浏览器，不参与实际接口鉴权。</div>' +
      '<div class="card">' +
        '<div class="card-head"><h3>角色详情</h3><div style="display:flex;align-items:center;gap:8px">' +
          '<label class="muted" for="pp-role-select">查看角色</label><select class="input" id="pp-role-select" style="width:230px">' + roleOptions + '</select>' +
        '</div></div>' +
        '<div class="card-body">' +
          '<div class="pp-role-grid">' +
            '<div><span>编号</span><strong>' + esc(role.code) + '</strong></div>' +
            '<div><span>名称</span><strong>' + esc(role.name) + '</strong></div>' +
            '<div><span>作用域类型</span><em class="tag tag-green">' + esc(role.scope) + '</em></div>' +
            '<div class="wide"><span>描述</span><strong>' + esc(role.description) + '</strong></div>' +
            '<div><span>当前资产</span><strong>' + data.hosts.length + ' 台主机 / ' + data.groups.length + ' 个分组</strong></div>' +
            '<div><span>已安装插件</span><strong>' + data.plugins.length + ' 个</strong></div>' +
            '<div><span>关联用户</span><strong>' + esc(roleUsers.map(function (u) { return u.username; }).join('、') || '—') + '</strong></div>' +
          '</div>' +
          '<div class="pp-tabs"><button type="button" class="pp-tab-button active" data-pp-tab="matrix">权限</button><button type="button" class="pp-tab-button" data-pp-tab="users">关联用户</button></div>' +
        '</div>' +
      '</div>' +
      '<div id="pp-panel-matrix" class="pp-panel">' +
        '<div class="card" style="margin-top:14px">' +
          '<div class="card-head"><h3>资源权限矩阵</h3><button type="button" class="btn primary" id="pp-save-grants">' + I.check + '保存授权</button></div>' +
          '<div class="table-wrap"><table class="pp-matrix"><thead><tr><th>资源分组</th><th>资源名称</th><th>授权账号</th>' +
            PERMISSION_PREVIEW_ACTIONS.map(function (a) { return '<th class="pp-check-cell">' + a.label + '</th>'; }).join('') +
          '</tr></thead><tbody>' + rowsHtml + '</tbody></table></div>' +
          '<div class="card-foot-note">插件动作由已安装插件自动生成；当前预览按动作 ID 归类到查看 / 列表 / 创建 / 修改 / 删除。授权账号按当前角色显示：管理员可用全部绑定账号，操作员仅默认账号，只读成员不可连接。勾选“未适用的操作”会被禁用。</div>' +
        '</div>' +
      '</div>' +
      '<div id="pp-panel-users" class="pp-panel" hidden>' +
        '<div class="card" style="margin-top:14px">' +
          '<div class="card-head"><h3>关联用户</h3></div>' +
          '<div class="table-wrap"><table><thead><tr><th>用户名</th><th>显示名称</th><th>角色</th><th>关联方式</th></tr></thead><tbody>' + userRows + '</tbody></table></div>' +
          '<div class="card-foot-note">预览版先按 users.role 直接关联用户；正式版按截图中的「用户组 → 角色」关联。</div>' +
        '</div>' +
      '</div>';

    const roleSelect = $('#pp-role-select');
    if (roleSelect) {
      roleSelect.addEventListener('change', function () {
        try { localStorage.setItem(PERMISSION_PREVIEW_ROLE_KEY, this.value); } catch (e) { /* ignore */ }
        renderPermissionsPreview(root);
      });
    }
    $$('.pp-tab-button', root).forEach(function (btn) {
      btn.addEventListener('click', function () {
        const tab = btn.dataset.ppTab;
        $$('.pp-tab-button', root).forEach(function (b) { b.classList.toggle('active', b === btn); });
        var matrix = $('#pp-panel-matrix'); var users = $('#pp-panel-users');
        if (matrix) matrix.hidden = tab !== 'matrix';
        if (users) users.hidden = tab !== 'users';
      });
    });
    const saveBtn = $('#pp-save-grants');
    if (saveBtn) {
      saveBtn.addEventListener('click', function () {
        const state = permissionPreviewSaved();
        const roleState = {};
        root.querySelectorAll('input.pp-check[data-pp-key]').forEach(function (checkbox) {
          roleState[checkbox.dataset.ppKey] = checkbox.checked;
        });
        state[roleKey] = roleState;
        try {
          localStorage.setItem(PERMISSION_PREVIEW_STORAGE_KEY, JSON.stringify(state));
          toast('预览权限已保存到当前浏览器');
        } catch (e) {
          toast('保存失败：浏览器本地存储不可用', 'error');
        }
      });
    }
  }

  /* ============================== 页面：RDP 远程桌面 ============================== */
  let rdpWasm = null;
  const rdpState = {
    session: null,
    host: null,
    accountId: 0,
    abort: null,
    connecting: false,
    connected: false,
    seq: 0,
    resTimer: null,
    resizeHandler: null,
    resizeObserver: null,
    viewEl: null
  };

  // RDP 文本剪贴板同步状态（浏览器剪贴板 <-> IronRDP CLIPRDR）。
  const RDP_CLIPBOARD_POLL_MS = 500;
  const rdpClipState = {
    timer: null,
    session: null,
    reading: false,
    writing: false,
    lastLocal: null,
    lastSent: null,
    lastRemote: null,
    pendingRemote: null,
    focusHandler: null,
    visibilityHandler: null,
    warnedRead: false,
    warnedWrite: false,
    forcePending: false,
    nextWriteAt: 0,
    writeBlockedUntilFocus: false,
    remoteSeq: 0
  };
  function rdpEl(sel) {
    return rdpState.viewEl ? rdpState.viewEl.querySelector(sel) : document.querySelector(sel);
  }

  function updateNavSessionBadges() {
    const shell = document.getElementById('shell');
    if (!shell) return;
    const termBadge = shell.querySelector('[data-nav-badge="terminal"]');
    if (termBadge) {
      const n = termState.sessions.filter(function (s) { return s.status === 'connecting' || s.status === 'connected'; }).length;
      termBadge.textContent = n ? (n > 99 ? '99+' : String(n)) : '';
      termBadge.hidden = !n;
      termBadge.title = n ? n + ' 个终端会话保持连接' : '';
    }
    const rdpBadge = shell.querySelector('[data-nav-badge="rdp"]');
    if (rdpBadge) {
      const n = (rdpState.connected || rdpState.connecting) ? 1 : 0;
      rdpBadge.textContent = n ? '1' : '';
      rdpBadge.hidden = !n;
      rdpBadge.title = n ? '远程桌面会话保持连接' : '';
    }
  }

  const RDP_FILE_PASTE_GUARD_MS = 60000;
  const rdpFiles = {
    uploadFiles: new Map(),
    uploaded: [],
    remoteFiles: [],
    streams: new Map(),
    nextStreamId: 1,
    modal: null,
    lastDescriptors: [],
    pasteGuardActive: false,
    pasteGuardTimer: null
  };

  let rdpRecord = null;

  function rdpNewSessionRef() {
    try {
      if (window.crypto && typeof window.crypto.randomUUID === 'function') {
        return window.crypto.randomUUID().replace(/-/g, '');
      }
      if (window.crypto && window.crypto.getRandomValues) {
        const arr = new Uint8Array(16);
        window.crypto.getRandomValues(arr);
        return Array.from(arr, function (b) { return ('0' + b.toString(16)).slice(-2); }).join('');
      }
    } catch (e) { /* ignore */ }
    return String(Date.now()) + Math.random().toString(16).slice(2);
  }

  function rdpPickVideoMime() {
    if (typeof MediaRecorder === 'undefined') return '';
    const candidates = ['video/mp4', 'video/webm;codecs=vp9', 'video/webm;codecs=vp8', 'video/webm'];
    for (let i = 0; i < candidates.length; i++) {
      try {
        if (MediaRecorder.isTypeSupported(candidates[i])) return candidates[i];
      } catch (e) { /* ignore */ }
    }
    return '';
  }

  async function rdpUploadRecordChunk(rec, seq, blob) {
    if (!rec || rec.drop) return;
    let res;
    try {
      res = await fetch('/api/rdp-sessions/' + rec.id + '/chunks?seq=' + seq, {
        method: 'POST',
        headers: {
          'Authorization': 'Bearer ' + state.token,
          'Content-Type': 'application/octet-stream'
        },
        body: blob
      });
    } catch (e) {
      return;
    }
    if (res.status === 401) {
      logout(false);
      rec.drop = true;
      return;
    }
    if (!res.ok) {
      if (res.status === 413) rec.truncated = true;
      rec.drop = true;
    }
  }

  function rdpFinalizeRecord(rec, reason) {
    if (!rec || rec.finalized) return Promise.resolve();
    rec.finalized = true;
    const finish = async function () {
      try { await rec.chain; } catch (e) { /* ignore */ }
      let resolution = '';
      try {
        if (rec.canvas && rec.canvas.width > 0 && rec.canvas.height > 0) {
          resolution = rec.canvas.width + 'x' + rec.canvas.height;
        }
      } catch (e) { /* ignore */ }
      try {
        await api('/rdp-sessions/' + rec.id + '/finish', {
          method: 'POST',
          body: { disconnect_reason: reason || '', resolution: resolution }
        });
      } catch (e) { /* ignore */ }
      try {
        if (rec.stream) rec.stream.getTracks().forEach(function (t) { t.stop(); });
      } catch (e) { /* ignore */ }
    };
    return new Promise(function (resolve) {
      if (rec.recorder && rec.recorder.state !== 'inactive') {
        rec.recorder.onstop = function () { finish().then(resolve, resolve); };
        try { rec.recorder.stop(); } catch (e) { finish().then(resolve, resolve); }
      } else {
        finish().then(resolve, resolve);
      }
    });
  }

  function rdpFinishRecord(reason) {
    const rec = rdpRecord;
    rdpRecord = null;
    if (rec) rdpFinalizeRecord(rec, reason);
  }

  function rdpBeaconFinishRecord(reason) {
    const rec = rdpRecord;
    if (!rec || !navigator.sendBeacon) return;
    try {
      const body = new Blob([JSON.stringify({ disconnect_reason: reason || '页面关闭' })], { type: 'application/json' });
      let url = '/api/rdp-sessions/' + rec.id + '/finish';
      if (state.token) url += '?token=' + encodeURIComponent(state.token);
      if (navigator.sendBeacon(url, body)) rdpRecord = null;
    } catch (e) { /* ignore */ }
  }

  window.addEventListener('pagehide', function () {
    if (rdpRecord) rdpBeaconFinishRecord('页面关闭');
  });

  async function rdpStartRecord(session, canvas, host, resolution, recordRef, accountID) {
    const mime = rdpPickVideoMime();
    let created = null;
    try {
      created = await api('/rdp-sessions', {
        method: 'POST',
        body: {
          host_id: host.id,
          account_id: accountID || 0,
          resolution: resolution ? (resolution.w + 'x' + resolution.h) : '',
          video_mime: mime,
          session_ref: recordRef
        }
      });
    } catch (e) {
      return;
    }
    if (!created || !created.id) return;
    const rec = {
      id: created.id,
      canvas: canvas,
      recorder: null,
      stream: null,
      chain: Promise.resolve(),
      seq: 0,
      drop: false,
      truncated: false,
      finalized: false,
      noVideo: false,
      mime: mime
    };
    if (rdpRecord && rdpRecord !== rec) {
      const old = rdpRecord;
      rdpRecord = null;
      rdpFinalizeRecord(old, '重新连接');
    }
    if (rdpState.session !== session || !rdpState.connected) {
      rdpFinalizeRecord(rec, '连接已断开');
      return;
    }
    rdpRecord = rec;
    if (!mime || !canvas || typeof canvas.captureStream !== 'function') {
      rec.noVideo = true;
      return;
    }
    try {
      const stream = canvas.captureStream(8);
      rec.stream = stream;
      const recorder = new MediaRecorder(stream, { mimeType: mime, videoBitsPerSecond: 1200000 });
      rec.recorder = recorder;
      recorder.ondataavailable = function (e) {
        if (!e.data || !e.data.size || rec.drop) return;
        const seq = rec.seq++;
        const blob = e.data;
        rec.chain = rec.chain.then(function () {
          return rdpUploadRecordChunk(rec, seq, blob);
        }).catch(function () { /* ignore */ });
      };
      recorder.onerror = function () {
        rec.noVideo = true;
      };
      recorder.start(5000);
    } catch (e) {
      rec.noVideo = true;
      if (rec.stream) {
        try { rec.stream.getTracks().forEach(function (t) { t.stop(); }); } catch (err) { /* ignore */ }
        rec.stream = null;
      }
    }
  }

  const RDP_SCANCODE = {
    'Escape': 0x01, 'Digit1': 0x02, 'Digit2': 0x03, 'Digit3': 0x04,
    'Digit4': 0x05, 'Digit5': 0x06, 'Digit6': 0x07, 'Digit7': 0x08,
    'Digit8': 0x09, 'Digit9': 0x0A, 'Digit0': 0x0B, 'Minus': 0x0C,
    'Equal': 0x0D, 'Backspace': 0x0E, 'Tab': 0x0F,
    'KeyQ': 0x10, 'KeyW': 0x11, 'KeyE': 0x12, 'KeyR': 0x13,
    'KeyT': 0x14, 'KeyY': 0x15, 'KeyU': 0x16, 'KeyI': 0x17,
    'KeyO': 0x18, 'KeyP': 0x19, 'BracketLeft': 0x1A, 'BracketRight': 0x1B,
    'Enter': 0x1C, 'ControlLeft': 0x1D,
    'KeyA': 0x1E, 'KeyS': 0x1F, 'KeyD': 0x20, 'KeyF': 0x21,
    'KeyG': 0x22, 'KeyH': 0x23, 'KeyJ': 0x24, 'KeyK': 0x25,
    'KeyL': 0x26, 'Semicolon': 0x27, 'Quote': 0x28, 'Backquote': 0x29,
    'ShiftLeft': 0x2A, 'Backslash': 0x2B,
    'KeyZ': 0x2C, 'KeyX': 0x2D, 'KeyC': 0x2E, 'KeyV': 0x2F,
    'KeyB': 0x30, 'KeyN': 0x31, 'KeyM': 0x32, 'Comma': 0x33,
    'Period': 0x34, 'Slash': 0x35, 'ShiftRight': 0x36,
    'NumpadMultiply': 0x37, 'AltLeft': 0x38, 'Space': 0x39,
    'CapsLock': 0x3A,
    'F1': 0x3B, 'F2': 0x3C, 'F3': 0x3D, 'F4': 0x3E,
    'F5': 0x3F, 'F6': 0x40, 'F7': 0x41, 'F8': 0x42,
    'F9': 0x43, 'F10': 0x44,
    'NumLock': 0x45, 'ScrollLock': 0x46,
    'Numpad7': 0x47, 'Numpad8': 0x48, 'Numpad9': 0x49,
    'NumpadSubtract': 0x4A, 'Numpad4': 0x4B, 'Numpad5': 0x4C,
    'Numpad6': 0x4D, 'NumpadAdd': 0x4E, 'Numpad1': 0x4F,
    'Numpad2': 0x50, 'Numpad3': 0x51, 'Numpad0': 0x52,
    'NumpadDecimal': 0x53,
    'F11': 0x57, 'F12': 0x58,
    'NumpadEnter': 0xE01C, 'ControlRight': 0xE01D,
    'NumpadDivide': 0xE035, 'PrintScreen': 0xE037,
    'AltRight': 0xE038, 'Home': 0xE047, 'ArrowUp': 0xE048,
    'PageUp': 0xE049, 'ArrowLeft': 0xE04B, 'ArrowRight': 0xE04D,
    'End': 0xE04F, 'ArrowDown': 0xE050, 'PageDown': 0xE051,
    'Insert': 0xE052, 'Delete': 0xE053,
    'MetaLeft': 0xE05B, 'MetaRight': 0xE05C, 'ContextMenu': 0xE05D,
    'Pause': 0xE11D45
  };

  const RDP_RESOLUTIONS = [
    { w: 1024, h: 768 },
    { w: 1280, h: 720 },
    { w: 1280, h: 800 },
    { w: 1366, h: 768 },
    { w: 1440, h: 900 },
    { w: 1600, h: 900 },
    { w: 1680, h: 1050 },
    { w: 1920, h: 1080 },
    { w: 1920, h: 1200 },
    { w: 2560, h: 1440 },
    { w: 3840, h: 2160 }
  ];
  const RDP_RES_DEFAULT = '1280x720';
  const RDP_RES_STORAGE = 'opsdeck_rdp_resolution';

  function rdpResValue(r) { return r.w + 'x' + r.h; }

  function storedRdpResolution() {
    try {
      const v = localStorage.getItem(RDP_RES_STORAGE);
      if (v && RDP_RESOLUTIONS.some(function (r) { return rdpResValue(r) === v; })) return v;
    } catch (e) { /* ignore */ }
    return RDP_RES_DEFAULT;
  }

  function currentRdpResolution() {
    const sel = rdpEl('#rdp-resolution');
    const raw = sel ? sel.value : storedRdpResolution();
    const parts = String(raw || '').split('x');
    const w = Number(parts[0]);
    const h = Number(parts[1]);
    if (w >= 640 && h >= 480) return { w: Math.round(w), h: Math.round(h) };
    return { w: 1280, h: 720 };
  }

  function syncRdpResolutionSelect(w, h) {
    const sel = rdpEl('#rdp-resolution');
    if (!sel) return;
    const val = w + 'x' + h;
    const exists = Array.prototype.some.call(sel.options, function (o) { return o.value === val; });
    if (exists) {
      sel.value = val;
      try { localStorage.setItem(RDP_RES_STORAGE, val); } catch (e) { /* ignore */ }
    }
  }

  // 将画布按比例缩放到容器可用区域（画布 CSS 尺寸与实际渲染内容一致，保证鼠标坐标换算准确）。
  function fitRdpCanvas() {
    const canvas = rdpEl('#rdp-canvas');
    const wrap = rdpEl('#rdp-canvas-wrap');
    if (!canvas || !wrap) return;
    const cw = canvas.width || 1280;
    const ch = canvas.height || 720;
    const availW = wrap.clientWidth - 16;
    const availH = wrap.clientHeight - 16;
    if (availW <= 0 || availH <= 0) return;
    const scale = Math.min(availW / cw, availH / ch);
    canvas.style.width = Math.max(1, Math.floor(cw * scale)) + 'px';
    canvas.style.height = Math.max(1, Math.floor(ch * scale)) + 'px';
  }

  function rdpHandleDesktopResize(w, h) {
    const current = rdpState.session;
    const cvs = rdpEl('#rdp-canvas');
    if (!current || !cvs) return;
    let nw = Number(w);
    let nh = Number(h);
    if (!(nw > 0) || !(nh > 0)) {
      try {
        const ds = current.desktopSize();
        nw = ds.width;
        nh = ds.height;
      } catch (e) { return; }
    }
    nw = Math.round(nw);
    nh = Math.round(nh);
    if (!(nw > 0) || !(nh > 0)) return;
    if (rdpState.resTimer) {
      clearTimeout(rdpState.resTimer);
      rdpState.resTimer = null;
    }
    if (cvs.width !== nw) cvs.width = nw;
    if (cvs.height !== nh) cvs.height = nh;
    syncRdpResolutionSelect(nw, nh);
    fitRdpCanvas();
    rdpSetStatus('connected', '已连接 · ' + nw + '×' + nh);
  }

  function applyRdpResolution(res) {
    const session = rdpState.session;
    const canvas = rdpEl('#rdp-canvas');
    if (!session || !canvas || !rdpState.connected) return;
    const beforeW = canvas.width || res.w;
    const beforeH = canvas.height || res.h;
    const targetSession = session;
    if (rdpState.resTimer) clearTimeout(rdpState.resTimer);
    rdpSetStatus('connecting', '正在切换分辨率…');
    // 部分服务端 / 虚拟机显示驱动不支持动态分辨率（Display Control），
    // 超时未生效时自动断开并以新分辨率重新建立会话（初始分辨率协商更通用）。
    rdpState.resTimer = setTimeout(function () {
      rdpState.resTimer = null;
      if (rdpState.session !== targetSession) return;
      let w = beforeW;
      let h = beforeH;
      try {
        const ds = targetSession.desktopSize();
        if (ds && ds.width && ds.height) { w = ds.width; h = ds.height; }
      } catch (e) { /* ignore */ }
      if (w === res.w && h === res.h) {
        if (canvas.width !== w) canvas.width = w;
        if (canvas.height !== h) canvas.height = h;
        syncRdpResolutionSelect(w, h);
        fitRdpCanvas();
        rdpSetStatus('connected', '已连接 · ' + w + '×' + h);
        return;
      }
      toast('当前会话不支持动态调整分辨率，正在以 ' + res.w + '×' + res.h + ' 重新连接…', 'info');
      reconnectRdpWithResolution();
    }, 1200);
    try {
      session.resize(res.w, res.h);
    } catch (e) {
      clearTimeout(rdpState.resTimer);
      rdpState.resTimer = null;
      toast('调整分辨率失败：' + rdpErrorText(e), 'error');
      syncRdpResolutionSelect(beforeW, beforeH);
      rdpSetStatus('connected', '已连接 · ' + beforeW + '×' + beforeH);
      return;
    }
    requestAnimationFrame(function () {
      if (rdpState.session !== targetSession) return;
      try {
        const ds = targetSession.desktopSize();
        if (ds && ds.width === res.w && ds.height === res.h) rdpHandleDesktopResize(ds.width, ds.height);
      } catch (e) { /* 等待服务端确认 */ }
    });
  }

  function reconnectRdpWithResolution() {
    if (!rdpState.host) return;
    rdpClipboardStop();
    rdpFinishRecord('切换分辨率重连');
    rdpState.seq++;
    const old = rdpState.session;
    rdpState.session = null;
    rdpState.connected = false;
    rdpState.connecting = false;
    if (rdpState.resTimer) {
      clearTimeout(rdpState.resTimer);
      rdpState.resTimer = null;
    }
    if (rdpState.abort) {
      try { rdpState.abort.abort(); } catch (e) { /* ignore */ }
      rdpState.abort = null;
    }
    if (old) {
      try { old.shutdown(); } catch (e) { /* ignore */ }
    }
    rdpResetView(false);
    connectRdp();
  }

  const RDP_ERROR_KINDS = ['一般错误', '密码错误', '登录失败', '权限不足', 'RDP 代理握手失败', '无法连接代理', '协议协商失败'];

  function rdpErrorText(e) {
    if (e && typeof e === 'object' && typeof e.kind === 'function') {
      try {
        const k = e.kind();
        let msg = RDP_ERROR_KINDS[k] || ('远程桌面错误（' + k + '）');
        const bt = e.backtrace ? String(e.backtrace()) : '';
        const line = bt.split('\n').map(function (x) { return x.trim(); }).find(Boolean) || '';
        if (line) msg += '：' + line.slice(0, 180);
        return msg;
      } catch (err) { /* fall through */ }
    }
    return (e && e.message) ? e.message : String(e || '连接失败');
  }

  function triggerBrowserFileDownload(blob, name) {
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = name || 'download.bin';
    a.style.display = 'none';
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(function () { URL.revokeObjectURL(url); }, 30000);
  }

  function rdpFileBadgeUpdate() {
    const badge = rdpEl('#rdp-files-badge');
    if (!badge) return;
    const n = rdpFiles.remoteFiles.filter(function (f) {
      return f.status === 'available' || f.status === 'error' || f.status === 'downloading';
    }).length;
    badge.style.display = n > 0 ? '' : 'none';
    badge.textContent = n > 99 ? '99+' : String(n);
  }

  function closeRdpFilesModal() {
    if (rdpFiles.modal) {
      try { rdpFiles.modal.close(); } catch (e) { /* ignore */ }
      rdpFiles.modal = null;
    }
  }

  // 文件剪贴板刚写入远程后，Windows rdpclip 可能先发出 CB_FORMAT_LIST_REQUEST，
  // 或本机文本剪贴板轮询检测到变化。此时若继续同步文本，会把刚发送的文件列表
  // 覆盖成 text/plain，导致 Ctrl+V 粘贴失效。文件剪贴板生效期间及最后一次
  // 文件内容请求后 60 秒内暂缓文本同步（远程复制新内容时立即恢复）。
  function clearRdpFilePasteGuard() {
    if (rdpFiles.pasteGuardTimer) {
      clearTimeout(rdpFiles.pasteGuardTimer);
      rdpFiles.pasteGuardTimer = null;
    }
    rdpFiles.pasteGuardActive = false;
  }

  function armRdpFilePasteGuard() {
    clearRdpFilePasteGuard();
    rdpFiles.pasteGuardActive = true;
    rdpFiles.pasteGuardTimer = setTimeout(function () {
      rdpFiles.pasteGuardTimer = null;
      rdpFiles.pasteGuardActive = false;
    }, RDP_FILE_PASTE_GUARD_MS);
  }

  function resetRdpFiles() {
    clearRdpFilePasteGuard();
    rdpFiles.lastDescriptors = [];
    closeRdpFilesModal();
    rdpFiles.uploadFiles.clear();
    rdpFiles.uploaded = [];
    rdpFiles.remoteFiles = [];
    rdpFiles.streams.clear();
    rdpFiles.nextStreamId = 1;
    const filesBtn = rdpEl('#rdp-files');
    if (filesBtn) filesBtn.disabled = true;
    rdpFileBadgeUpdate();
  }

  function rdpFileStatusLabel(f) {
    if (f.isDirectory) return '文件夹（暂不支持下载）';
    if (f.status === 'downloading') return '下载中 ' + (f.progress || 0) + '%';
    if (f.status === 'done') return '已下载';
    if (f.status === 'error') return '下载失败';
    return f.size ? sftpFmtSize(f.size) + ' · 可下载' : '可下载';
  }

  function renderRdpFileModal() {
    const wrap = rdpFiles.modal ? rdpFiles.modal.el : null;
    if (!wrap) return;
    const upList = wrap.querySelector('#rdp-upload-list');
    if (upList) {
      upList.innerHTML = rdpFiles.uploaded.length
        ? rdpFiles.uploaded.map(function (f) {
            const st = f.status === 'error' ? '发送失败' : '已放入远程剪贴板，请在 Windows 中按 Ctrl+V 粘贴';
            return '<div class="rdp-file-row">' +
              '<span class="rdp-file-icon">' + I.file + '</span>' +
              '<div class="rdp-file-main"><div class="rdp-file-name">' + esc(f.name) + '</div>' +
              '<div class="rdp-file-sub">' + esc(sftpFmtSize(f.size)) + ' · ' + esc(st) + '</div></div>' +
            '</div>';
          }).join('')
        : '<div class="rdp-files-empty">还没有选择文件。点击「选择文件」后，到远程 Windows 中按 Ctrl+V 粘贴保存。</div>';
    }
    const downList = wrap.querySelector('#rdp-download-list');
    if (downList) {
      downList.innerHTML = rdpFiles.remoteFiles.length
        ? rdpFiles.remoteFiles.map(function (f, i) {
            const busy = f.status === 'downloading';
            const done = f.status === 'done';
            return '<div class="rdp-file-row">' +
              '<span class="rdp-file-icon">' + I.file + '</span>' +
              '<div class="rdp-file-main"><div class="rdp-file-name">' + esc(f.name) + '</div>' +
              '<div class="rdp-file-sub">' + esc(rdpFileStatusLabel(f)) + '</div></div>' +
              (f.isDirectory
                ? ''
                : (done
                  ? '<span class="rdp-file-done" title="已下载">' + I.check + '</span>'
                  : '<button type="button" class="btn ghost sm" data-rdp-download="' + i + '"' + (busy ? ' disabled' : '') + '>' + I.download + (busy ? '下载中' : (f.status === 'error' ? '重试' : '下载')) + '</button>')) +
            '</div>';
          }).join('')
        : '<div class="rdp-files-empty">在远程 Windows 资源管理器中选中文件并按 Ctrl+C 复制，文件会出现在这里。</div>';
    }
    const allBtn = wrap.querySelector('#rdp-download-all');
    if (allBtn) {
      allBtn.disabled = !rdpFiles.remoteFiles.some(function (f) {
        return !f.isDirectory && (f.status === 'available' || f.status === 'error');
      });
    }
    rdpFileBadgeUpdate();
  }

  function openRdpFilesModal() {
    if (!rdpState.session || !rdpState.connected) { toast('请先连接远程桌面', 'error'); return; }
    if (rdpFiles.modal) {
      try { rdpFiles.modal.close(); } catch (e) { /* ignore */ }
      rdpFiles.modal = null;
    }
    const hostName = rdpState.host ? rdpState.host.name : '';
    const body =
      '<div class="rdp-files-panel">' +
        '<div class="rdp-files-section">' +
          '<div class="rdp-files-head">' +
            '<div class="rdp-files-headmain"><div class="rdp-files-title">上传文件到 Windows</div>' +
              '<div class="rdp-files-sub">选择文件后会放入远程剪贴板；在远程 Windows 中按 <strong>Ctrl+V</strong> 粘贴到资源管理器或桌面即可保存。</div></div>' +
            '<label class="btn primary sm" for="rdp-upload-input">' + I.upload + '选择文件</label>' +
            '<input type="file" id="rdp-upload-input" multiple hidden>' +
          '</div>' +
          '<div class="rdp-files-list" id="rdp-upload-list"></div>' +
        '</div>' +
        '<div class="rdp-files-section">' +
          '<div class="rdp-files-head">' +
            '<div class="rdp-files-headmain"><div class="rdp-files-title">从 Windows 下载文件</div>' +
              '<div class="rdp-files-sub">在远程 Windows 中选中文件按 <strong>Ctrl+C</strong> 复制，文件会出现在下方，点击「下载」保存到本机。</div></div>' +
            '<button type="button" class="btn ghost sm" id="rdp-download-all" disabled>' + I.download + '全部下载</button>' +
          '</div>' +
          '<div class="rdp-files-list" id="rdp-download-list"></div>' +
        '</div>' +
      '</div>';
    rdpFiles.modal = openModal({
      title: 'RDP 文件传输 · ' + hostName,
      body: body,
      hideOk: true,
      cancelText: '关闭',
      wide: true,
      onClose: function () { rdpFiles.modal = null; }
    });
    const el = rdpFiles.modal.el;
    const input = el.querySelector('#rdp-upload-input');
    if (input) {
      input.addEventListener('change', function () {
        const files = Array.from(input.files || []);
        input.value = '';
        uploadRdpFiles(files);
      });
    }
    const downList = el.querySelector('#rdp-download-list');
    if (downList) {
      downList.addEventListener('click', function (e) {
        const btn = e.target.closest('[data-rdp-download]');
        if (!btn) return;
        requestRdpDownload(Number(btn.dataset.rdpDownload));
      });
    }
    const allBtn = el.querySelector('#rdp-download-all');
    if (allBtn) {
      allBtn.addEventListener('click', function () {
        rdpFiles.remoteFiles.forEach(function (f, i) {
          if (!f.isDirectory && (f.status === 'available' || f.status === 'error')) requestRdpDownload(i);
        });
      });
    }
    renderRdpFileModal();
  }

  function requestRdpDownload(index) {
    const session = rdpState.session;
    const file = rdpFiles.remoteFiles[index];
    if (!session || !rdpWasm || !file) { toast('请先连接远程桌面', 'error'); return; }
    if (file.isDirectory) { toast('暂不支持下载文件夹，请在 Windows 中复制单个文件', 'error'); return; }
    if (file.status === 'downloading' || file.status === 'done') return;
    file.status = 'downloading';
    file.progress = 0;
    const streamId = rdpFiles.nextStreamId++;
    const entry = { file: file, phase: 'size', chunks: [], received: 0, expectedSize: 0 };
    rdpFiles.streams.set(streamId, entry);
    renderRdpFileModal();
    try {
      session.invokeExtension(new rdpWasm.Extension('request_file_contents', {
        stream_id: streamId,
        file_index: file.fileIndex,
        flags: 0x00000001,
        position: 0,
        size: 8,
        clip_data_id: file.clipDataId
      }));
    } catch (e) {
      rdpFiles.streams.delete(streamId);
      file.status = 'error';
      renderRdpFileModal();
      toast('请求下载文件失败：' + rdpErrorText(e), 'error');
    }
  }

  function rdpOnRemoteFilesAvailable(files, clipDataId) {
    const list = Array.isArray(files) ? files : (files && typeof files.length === 'number' ? Array.from(files) : []);
    if (rdpFiles.pasteGuardActive) clearRdpFilePasteGuard();
    rdpFiles.streams.clear();
    rdpFiles.remoteFiles = list.map(function (info, i) {
      info = info || {};
      return {
        name: info.name || info.fileName || ('file_' + (i + 1)),
        size: Number(info.size || info.fileSize || 0) || 0,
        fileIndex: i,
        clipDataId: clipDataId,
        isDirectory: !!(info && info.isDirectory),
        status: 'available',
        progress: 0
      };
    });
    renderRdpFileModal();
    if (rdpFiles.remoteFiles.length) {
      toast('远程剪贴板中有 ' + rdpFiles.remoteFiles.length + ' 个文件，可在「文件传输」中下载', 'info');
    }
  }

  async function rdpHandleFileContentsRequest(req) {
    const session = rdpState.session;
    const mod = rdpWasm;
    if (!session || !mod || !req) return;
    const streamId = req.streamId != null ? req.streamId : req.stream_id;
    const index = req.index != null ? req.index : req.file_index;
    const flags = Number(req.flags) || 0;
    const respond = function (isError, data) {
      try {
        session.invokeExtension(new mod.Extension('submit_file_contents', {
          stream_id: streamId,
          is_error: !!isError,
          data: data || new Uint8Array(0)
        }));
      } catch (e) { /* 会话可能已断开 */ }
    };
    const file = rdpFiles.uploadFiles.get(Number(index));
    if (!file) { respond(true); return; }
    if (rdpFiles.pasteGuardActive) armRdpFilePasteGuard();
    try {
      if (flags & 0x00000001) {
        const sizeBytes = new Uint8Array(8);
        new DataView(sizeBytes.buffer).setBigUint64(0, BigInt(file.size), true);
        respond(false, sizeBytes);
        return;
      }
      if (flags & 0x00000002) {
        const start = Math.max(0, Number(req.position) || 0);
        const requested = Number(req.size) || 0;
        const length = requested > 0 ? requested : (file.size - start);
        const buffer = await file.slice(start, start + length).arrayBuffer();
        respond(false, new Uint8Array(buffer));
        return;
      }
      respond(true);
    } catch (e) {
      respond(true);
    }
  }

  function rdpOnFileContentsResponse(resp) {
    if (!resp) return;
    const streamId = resp.streamId != null ? resp.streamId : resp.stream_id;
    const entry = rdpFiles.streams.get(streamId);
    if (!entry) return;
    const raw = resp.data ? new Uint8Array(resp.data) : new Uint8Array(0);
    if (resp.isError) {
      rdpFiles.streams.delete(streamId);
      entry.file.status = 'error';
      renderRdpFileModal();
      toast('下载失败：' + entry.file.name, 'error');
      return;
    }
    if (entry.phase === 'size') {
      if (raw.length < 8) {
        rdpFiles.streams.delete(streamId);
        entry.file.status = 'error';
        renderRdpFileModal();
        return;
      }
      const size = Number(new DataView(raw.buffer, raw.byteOffset, raw.byteLength).getBigUint64(0, true));
      entry.expectedSize = size;
      entry.file.size = size;
      rdpFiles.streams.delete(streamId);
      if (size <= 0) {
        triggerBrowserFileDownload(new Blob([]), entry.file.name);
        entry.file.status = 'done';
        entry.file.progress = 100;
        renderRdpFileModal();
        toast('已下载 ' + entry.file.name, 'success');
        return;
      }
      const dataSid = rdpFiles.nextStreamId++;
      entry.phase = 'data';
      entry.chunks = [];
      entry.received = 0;
      rdpFiles.streams.set(dataSid, entry);
      renderRdpFileModal();
      const session = rdpState.session;
      if (!session || !rdpWasm) {
        rdpFiles.streams.delete(dataSid);
        entry.file.status = 'error';
        renderRdpFileModal();
        return;
      }
      try {
        session.invokeExtension(new rdpWasm.Extension('request_file_contents', {
          stream_id: dataSid,
          file_index: entry.file.fileIndex,
          flags: 0x00000002,
          position: 0,
          size: size,
          clip_data_id: entry.file.clipDataId
        }));
      } catch (e) {
        rdpFiles.streams.delete(dataSid);
        entry.file.status = 'error';
        renderRdpFileModal();
        toast('请求下载文件失败：' + rdpErrorText(e), 'error');
      }
      return;
    }
    entry.chunks.push(raw);
    entry.received += raw.length;
    if (entry.expectedSize > 0) {
      entry.file.progress = Math.min(100, Math.round(entry.received / entry.expectedSize * 100));
    }
    if (entry.received >= entry.expectedSize) {
      rdpFiles.streams.delete(streamId);
      const blob = new Blob(entry.chunks, { type: 'application/octet-stream' });
      triggerBrowserFileDownload(blob, entry.file.name);
      entry.file.status = 'done';
      entry.file.progress = 100;
      renderRdpFileModal();
      toast('已下载 ' + entry.file.name, 'success');
      return;
    }
    renderRdpFileModal();
  }

  async function uploadRdpFiles(fileList) {
    const session = rdpState.session;
    const files = Array.from(fileList || []);
    if (!session || !rdpWasm) { toast('请先连接远程桌面', 'error'); return; }
    if (!files.length) return;
    rdpFiles.uploadFiles.clear();
    const descriptors = files.map(function (file, index) {
      rdpFiles.uploadFiles.set(index, file);
      return { name: file.name, size: file.size, lastModified: file.lastModified || Date.now() };
    });
    rdpFiles.lastDescriptors = descriptors;
    rdpFiles.uploaded = files.map(function (file) {
      return { name: file.name, size: file.size, status: 'ok' };
    });
    try {
      session.invokeExtension(new rdpWasm.Extension('initiate_file_copy', descriptors));
      armRdpFilePasteGuard();
      toast('已把 ' + files.length + ' 个文件放入远程剪贴板，请在 Windows 中按 Ctrl+V 粘贴', 'success');
    } catch (e) {
      rdpFiles.uploaded.forEach(function (f) { f.status = 'error'; });
      toast('发送文件到远程剪贴板失败：' + rdpErrorText(e), 'error');
    }
    renderRdpFileModal();
  }

  function rdpSetStatus(kind, text) {
    const el = rdpEl('#rdp-status');
    const txt = rdpEl('#rdp-status-text');
    if (el) el.className = 'rdp-status ' + (kind || '');
    if (txt) txt.textContent = text || '';
    updateNavSessionBadges();
  }

  function rdpSetOverlay(text) {
    const ov = rdpEl('#rdp-overlay');
    const txt = rdpEl('#rdp-overlay-text');
    if (ov) ov.style.display = text ? '' : 'none';
    if (txt && text) txt.textContent = text;
  }

  function rdpResetView(showError) {
    const ov = rdpEl('#rdp-overlay');
    const wrap = rdpEl('#rdp-canvas-wrap');
    const empty = rdpEl('#rdp-empty');
    if (ov) ov.style.display = 'none';
    if (wrap) wrap.style.display = 'none';
    if (empty) {
      empty.style.display = '';
      empty.classList.toggle('error', !!showError);
    }
    if (!showError) {
      const title = rdpEl('#rdp-empty-title');
      const sub = rdpEl('#rdp-empty-sub');
      if (title) title.textContent = '点击「连接」打开 Windows 远程桌面';
      if (sub) sub.textContent = '通过浏览器直接连接，无需安装远程桌面客户端';
    }
  }

  function rdpFinish(kind, text, reason) {
    rdpClipboardStop();
    rdpFinishRecord(reason || text || '会话结束');
    if (rdpState.abort) {
      try { rdpState.abort.abort(); } catch (e) { /* ignore */ }
      rdpState.abort = null;
    }
    if (rdpState.resTimer) {
      clearTimeout(rdpState.resTimer);
      rdpState.resTimer = null;
    }
    rdpState.session = null;
    rdpState.connected = false;
    rdpState.connecting = false;
    rdpSetOverlay(null);
    rdpResetView(kind === 'error');
    const connectBtn = rdpEl('#rdp-connect');
    const disconnectBtn = rdpEl('#rdp-disconnect');
    const resSelect = rdpEl('#rdp-resolution');
    if (connectBtn) { connectBtn.disabled = false; connectBtn.innerHTML = I.desktop + '连接'; }
    if (disconnectBtn) disconnectBtn.disabled = true;
    if (resSelect) resSelect.disabled = false;
    resetRdpFiles();
    rdpSetStatus(kind === 'error' ? 'error' : '', text || '未连接');
  }

  // 仅在退出登录、切换远程桌面主机或页面销毁时调用，关闭当前远程桌面会话。
  function disposeRdp(reason) {
    rdpClipboardStop();
    rdpFinishRecord(reason || '连接已关闭');
    rdpState.seq++;
    const session = rdpState.session;
    rdpState.session = null;
    rdpState.connected = false;
    rdpState.connecting = false;
    if (rdpState.resTimer) {
      clearTimeout(rdpState.resTimer);
      rdpState.resTimer = null;
    }
    if (rdpState.resizeHandler) {
      window.removeEventListener('resize', rdpState.resizeHandler);
      rdpState.resizeHandler = null;
    }
    if (rdpState.resizeObserver) {
      try { rdpState.resizeObserver.disconnect(); } catch (e) { /* ignore */ }
      rdpState.resizeObserver = null;
    }
    if (rdpState.abort) {
      try { rdpState.abort.abort(); } catch (e) { /* ignore */ }
      rdpState.abort = null;
    }
    if (session) {
      try { session.shutdown(); } catch (e) { /* ignore */ }
    }
    resetRdpFiles();
    if (rdpState.viewEl && rdpState.viewEl.parentNode) {
      rdpState.viewEl.parentNode.removeChild(rdpState.viewEl);
    }
    rdpState.viewEl = null;
    rdpState.host = null;
    updateNavSessionBadges();
  }

  function disconnectRdp() {
    rdpFinishRecord('用户主动断开');
    const session = rdpState.session;
    rdpState.seq++;
    rdpState.session = null;
    rdpState.connected = false;
    if (rdpState.abort) {
      try { rdpState.abort.abort(); } catch (e) { /* ignore */ }
      rdpState.abort = null;
    }
    if (session) {
      try { session.shutdown(); } catch (e) { /* ignore */ }
    }
    rdpFinish('', '未连接');
  }

  function bindRdpInput(canvas, session, mod, signal) {
    const active = function () { return rdpState.session === session && rdpState.connected; };
    const send = function (ev) {
      if (!active()) return;
      try {
        const tx = new mod.InputTransaction();
        tx.addEvent(ev);
        session.applyInputs(tx);
      } catch (e) { /* ignore input errors */ }
    };
    canvas.addEventListener('keydown', function (e) {
      e.preventDefault();
      e.stopPropagation();
      if (!active()) return;
      const sc = RDP_SCANCODE[e.code];
      if (sc === undefined) return;
      send(mod.DeviceEvent.keyPressed(sc));
    }, { signal: signal });
    canvas.addEventListener('keyup', function (e) {
      e.preventDefault();
      e.stopPropagation();
      if (!active()) return;
      const sc = RDP_SCANCODE[e.code];
      if (sc === undefined) return;
      send(mod.DeviceEvent.keyReleased(sc));
    }, { signal: signal });
    canvas.addEventListener('mousemove', function (e) {
      if (!active()) return;
      try {
        const rect = canvas.getBoundingClientRect();
        if (!rect.width || !rect.height) return;
        const x = Math.round((e.clientX - rect.left) * (canvas.width / rect.width));
        const y = Math.round((e.clientY - rect.top) * (canvas.height / rect.height));
        if (x < 0 || y < 0 || x >= canvas.width || y >= canvas.height) return;
        send(mod.DeviceEvent.mouseMove(x, y));
      } catch (err) { /* ignore */ }
    }, { signal: signal });
    canvas.addEventListener('mousedown', function (e) {
      e.preventDefault();
      canvas.focus();
      if (!active()) return;
      send(mod.DeviceEvent.mouseButtonPressed(e.button));
    }, { signal: signal });
    canvas.addEventListener('mouseup', function (e) {
      e.preventDefault();
      if (!active()) return;
      send(mod.DeviceEvent.mouseButtonReleased(e.button));
    }, { signal: signal });
    canvas.addEventListener('wheel', function (e) {
      e.preventDefault();
      if (!active()) return;
      if (e.deltaY !== 0) {
        send(mod.DeviceEvent.wheelRotations(true, e.deltaY > 0 ? -1 : 1, 1));
      }
      if (e.deltaX !== 0) {
        send(mod.DeviceEvent.wheelRotations(false, e.deltaX > 0 ? -1 : 1, 1));
      }
    }, { passive: false, signal: signal });
    canvas.addEventListener('contextmenu', function (e) { e.preventDefault(); }, { signal: signal });
  }

  /* ---------- RDP 文本剪贴板同步（浏览器剪贴板 <-> CLIPRDR） ---------- */

  function rdpClipboardAvailable() {
    return !!(navigator.clipboard &&
      typeof navigator.clipboard.readText === 'function' &&
      typeof navigator.clipboard.writeText === 'function');
  }

  function rdpClipboardUnavailableText() {
    if (!window.isSecureContext) {
      return '当前页面不是 HTTPS 安全上下文，浏览器禁止访问剪贴板；请通过 HTTPS 或 localhost 访问 OpsDeck 后再使用 RDP 剪贴板同步';
    }
    return '当前浏览器不支持剪贴板 API，无法自动同步 RDP 剪贴板';
  }

  function rdpClipboardErrText(err) {
    if (!err) return '未知错误';
    if (err.name === 'NotAllowedError') return '浏览器未授权访问剪贴板';
    if (err.name === 'ClipboardTimeoutError') return String(err.message || '剪贴板操作超时');
    return String(err.message || err);
  }

  function rdpClipboardWithTimeout(promise, ms, label) {
    let timer = null;
    const timeout = new Promise(function (_, reject) {
      timer = setTimeout(function () {
        const error = new Error(label + '超时');
        error.name = 'ClipboardTimeoutError';
        reject(error);
      }, ms);
    });
    return Promise.race([promise, timeout]).finally(function () {
      if (timer !== null) clearTimeout(timer);
    });
  }

  function rdpClipboardExtractText(data) {
    if (!data || typeof data.items !== 'function') return '';
    try {
      const items = data.items() || [];
      let fallback = '';
      for (let i = 0; i < items.length; i++) {
        const item = items[i];
        const mime = String(item && item.mimeType ? item.mimeType() : '');
        if (mime !== 'text/plain' && mime.indexOf('text/') !== 0) continue;
        const value = item.value();
        if (typeof value !== 'string') continue;
        if (mime === 'text/plain') return value;
        if (!fallback) fallback = value;
      }
      return fallback;
    } catch (e) {
      return '';
    }
  }

  async function rdpClipboardSendText(session, text) {
    if (!rdpWasm || rdpState.session !== session) return false;
    const data = new rdpWasm.ClipboardData();
    if (text) data.addText('text/plain', text);
    await session.onClipboardPaste(data);
    return true;
  }

  function rdpClipboardWarnRead(message) {
    if (rdpClipState.warnedRead) return;
    rdpClipState.warnedRead = true;
    toast(message, 'warning');
  }

  function rdpClipboardWarnWrite(message) {
    if (rdpClipState.warnedWrite) return;
    rdpClipState.warnedWrite = true;
    toast(message, 'warning');
  }

  async function rdpClipboardApplyPendingRemote() {
    const cs = rdpClipState;
    const session = cs.session;
    if (cs.pendingRemote === null || cs.writing) return;
    if (!session || rdpState.session !== session) return;
    if (!rdpClipboardAvailable()) {
      cs.pendingRemote = null;
      rdpClipboardWarnWrite(rdpClipboardUnavailableText());
      return;
    }
    if (cs.writeBlockedUntilFocus || Date.now() < cs.nextWriteAt) return;
    const text = cs.pendingRemote;
    const prevLocal = cs.lastLocal;
    cs.writing = true;
    cs.lastLocal = text;
    let wrote = false;
    try {
      await rdpClipboardWithTimeout(navigator.clipboard.writeText(text), 1800, '写入本机剪贴板');
      if (cs.session !== session) return;
      wrote = true;
      if (cs.pendingRemote === text) cs.pendingRemote = null;
      cs.nextWriteAt = 0;
    } catch (err) {
      if (cs.session !== session) return;
      if (rdpClipState === cs && cs.lastLocal === text) cs.lastLocal = prevLocal;
      if (!document.hasFocus() || document.visibilityState === 'hidden') {
        // 浏览器要求当前文档有焦点才能写剪贴板；保留待同步内容，回到页面时立即重试。
        cs.writeBlockedUntilFocus = true;
      } else {
        cs.nextWriteAt = Date.now() + 1000;
        rdpClipboardWarnWrite('无法将远程复制的内容写入本机剪贴板：' + rdpClipboardErrText(err) + '。请允许浏览器的剪贴板权限后重试');
      }
    } finally {
      if (cs.session === session) {
        cs.writing = false;
        if (wrote && cs.pendingRemote !== null) {
          setTimeout(function () { rdpClipboardApplyPendingRemote(); }, 0);
        }
      }
    }
  }

  async function rdpClipboardSyncLocal(session, force) {
    const cs = rdpClipState;
    if (!session || rdpState.session !== session || cs.session !== session) return;
    if (rdpFiles.pasteGuardActive) return;
    if (cs.reading || cs.writing) {
      if (force) cs.forcePending = true;
      return;
    }
    if (!rdpClipboardAvailable()) {
      rdpClipboardWarnRead(rdpClipboardUnavailableText());
      if (force) {
        try { await rdpClipboardSendText(session, cs.lastSent || ''); } catch (e) { /* ignore */ }
      }
      return;
    }
    if (!force && (!document.hasFocus() || document.visibilityState === 'hidden')) return;
    cs.reading = true;
    const remoteSeq = cs.remoteSeq;
    let text;
    try {
      text = await rdpClipboardWithTimeout(navigator.clipboard.readText(), 2500, '读取本机剪贴板');
    } catch (err) {
      cs.reading = false;
      if (rdpState.session !== session || cs.session !== session) return;
      if (document.hasFocus()) {
        rdpClipboardWarnRead('无法读取本机剪贴板：' + rdpClipboardErrText(err) + '。请在浏览器地址栏允许剪贴板权限后重试');
      }
      if (force) {
        try { await rdpClipboardSendText(session, cs.lastSent || ''); } catch (e) { /* ignore */ }
      }
      return;
    }
    cs.reading = false;
    if (rdpState.session !== session || cs.session !== session) return;
    if (cs.remoteSeq !== remoteSeq) return; // 读取期间远程复制了新内容，避免把旧的本机内容发回去
    text = typeof text === 'string' ? text : '';
    if (!force && text === cs.lastLocal) return;
    cs.lastLocal = text;
    try {
      const sent = await rdpClipboardSendText(session, text);
      if (sent && cs.session === session) cs.lastSent = text;
    } catch (e) { /* ignore clipboard send errors */ }
  }

  async function rdpClipboardTick() {
    const cs = rdpClipState;
    const session = cs.session;
    if (!session || rdpState.session !== session || !rdpState.connected) return;
    // 远程复制写回本机优先处理：不要等本机剪贴板读取完成，缩短切走窗口前的写回延迟。
    await rdpClipboardApplyPendingRemote();
    if (cs.forcePending) {
      cs.forcePending = false;
      await rdpClipboardSyncLocal(session, true);
    } else {
      await rdpClipboardSyncLocal(session, false);
    }
    await rdpClipboardApplyPendingRemote();
  }

  function rdpClipboardKick() {
    const cs = rdpClipState;
    if (!cs.session || rdpState.session !== cs.session) return;
    rdpClipboardTick().catch(function () { /* ignore */ });
  }

  function rdpClipboardRemoteChanged(data) {
    const cs = rdpClipState;
    if (!cs.session || rdpState.session !== cs.session) return;
    if (rdpFiles.pasteGuardActive) clearRdpFilePasteGuard();
    const text = rdpClipboardExtractText(data);
    if (!text) return; // 仅文件或空剪贴板
    cs.remoteSeq++;
    cs.lastRemote = text;
    cs.pendingRemote = text;
    cs.nextWriteAt = 0;
    if (document.hasFocus() && document.visibilityState !== 'hidden') cs.writeBlockedUntilFocus = false;
    rdpClipboardKick();
  }

  function rdpClipboardStart(session) {
    rdpClipboardStop();
    const cs = rdpClipState;
    cs.session = session;
    cs.lastLocal = null;
    cs.lastSent = null;
    cs.lastRemote = null;
    cs.pendingRemote = null;
    cs.reading = false;
    cs.writing = false;
    cs.warnedRead = false;
    cs.warnedWrite = false;
    cs.forcePending = false;
    cs.nextWriteAt = 0;
    cs.writeBlockedUntilFocus = false;
    cs.remoteSeq = 0;
    cs.focusHandler = function () {
      cs.writeBlockedUntilFocus = false;
      cs.nextWriteAt = 0;
      rdpClipboardKick();
    };
    cs.visibilityHandler = function () {
      if (document.visibilityState === 'visible') {
        cs.writeBlockedUntilFocus = false;
        cs.nextWriteAt = 0;
        rdpClipboardKick();
      }
    };
    window.addEventListener('focus', cs.focusHandler);
    document.addEventListener('visibilitychange', cs.visibilityHandler);
    cs.timer = setInterval(function () { rdpClipboardTick().catch(function () { /* ignore */ }); }, RDP_CLIPBOARD_POLL_MS);
    if (!rdpClipboardAvailable()) rdpClipboardWarnRead(rdpClipboardUnavailableText());
  }

  function rdpClipboardStop() {
    const cs = rdpClipState;
    if (cs.timer) { clearInterval(cs.timer); cs.timer = null; }
    if (cs.focusHandler) { window.removeEventListener('focus', cs.focusHandler); cs.focusHandler = null; }
    if (cs.visibilityHandler) { document.removeEventListener('visibilitychange', cs.visibilityHandler); cs.visibilityHandler = null; }
    cs.session = null;
    cs.reading = false;
    cs.writing = false;
    cs.pendingRemote = null;
    cs.forcePending = false;
    cs.nextWriteAt = 0;
    cs.writeBlockedUntilFocus = false;
  }

  async function connectRdp() {
    if (rdpState.connecting || rdpState.session || !rdpState.host) return;
    const host = rdpState.host;
    if (!rdpState.accountId) {
      if (state.user && state.user.role === 'admin' && (host.accounts || []).length > 1) {
        const picked = await chooseTerminalAccount(host, '打开远程桌面');
        if (!picked) return;
        rdpState.accountId = picked;
      } else {
        rdpState.accountId = Number(host.account_id) || 0;
      }
    }
    const seq = ++rdpState.seq;
    const recordRef = rdpNewSessionRef();
    const connectBtn = rdpEl('#rdp-connect');
    const disconnectBtn = rdpEl('#rdp-disconnect');
    const resSelect = rdpEl('#rdp-resolution');
    const canvas = rdpEl('#rdp-canvas');
    if (!canvas) return;
    const resolution = currentRdpResolution();
    resetRdpFiles();
    rdpState.connecting = true;
    if (connectBtn) { connectBtn.disabled = true; connectBtn.innerHTML = '<span class="spinner sm"></span>连接中…'; }
    if (disconnectBtn) disconnectBtn.disabled = false;
    if (resSelect) resSelect.disabled = true;
    rdpSetStatus('connecting', '正在准备…');
    rdpSetOverlay('正在获取登录凭据…');
    let cred = null;
    try {
      cred = await api('/hosts/' + host.id + '/rdp-credentials' + (rdpState.accountId ? '?account_id=' + encodeURIComponent(rdpState.accountId) : ''));
      if (rdpState.seq !== seq) { cred = null; return; }
      rdpSetOverlay('正在加载远程桌面组件…');
      if (!rdpWasm) {
        const mod = await import('/vendor/ironrdp/rdp_client.js');
        await mod.default();
        mod.setup('warn');
        rdpWasm = mod;
      }
      if (rdpState.seq !== seq) { cred = null; return; }
      const mod = rdpWasm;
      rdpSetOverlay('正在连接 ' + cred.ip + ':' + cred.port + ' …');
      rdpSetStatus('connecting', '正在连接…');

      const wsProto = location.protocol === 'https:' ? 'wss:' : 'ws:';
      const proxyUrl = wsProto + '//' + location.host + '/api/rdp/proxy?host_id=' + encodeURIComponent(host.id) + '&token=' + encodeURIComponent(state.token) + '&session_ref=' + encodeURIComponent(recordRef) + (rdpState.accountId ? '&account_id=' + encodeURIComponent(rdpState.accountId) : '');

      const builder = new mod.SessionBuilder();
      builder.username(cred.username);
      builder.password(cred.password);
      builder.destination(cred.ip + ':' + cred.port);
      builder.proxyAddress(proxyUrl);
      builder.authToken('none');
      builder.desktopSize(new mod.DesktopSize(resolution.w, resolution.h));
      builder.renderCanvas(canvas);
      builder.extension(new mod.Extension('enable_credssp', true));
      builder.canvasResizedCallback(function (w, h) { rdpHandleDesktopResize(w, h); });
      // CLIPRDR 文件传输回调（上传 = 写入远程剪贴板，下载 = 远程 Ctrl+C 的文件）
      builder.extension(new mod.Extension('files_available_callback', function (files, clipDataId) {
        rdpOnRemoteFilesAvailable(files, clipDataId);
      }));
      builder.extension(new mod.Extension('file_contents_request_callback', function (request) {
        rdpHandleFileContentsRequest(request).catch(function () { /* ignore */ });
      }));
      builder.extension(new mod.Extension('file_contents_response_callback', function (response) {
        rdpOnFileContentsResponse(response);
      }));
      builder.extension(new mod.Extension('lock_callback', function () { /* ignore */ }));
      builder.extension(new mod.Extension('unlock_callback', function () { /* ignore */ }));
      builder.extension(new mod.Extension('locks_expired_callback', function () { /* ignore */ }));
      builder.extension(new mod.Extension('format_list_response_callback', function (ok) {
        // 只有文件剪贴板刚写入时，失败响应才代表发送失败；普通文本格式列表被拒绝不应误报。
        if (rdpFiles.pasteGuardActive && ok === false) {
          clearRdpFilePasteGuard();
          rdpFiles.uploaded.forEach(function (f) { f.status = 'error'; });
          renderRdpFileModal();
          toast('Windows 未接受文件剪贴板，请稍后重新选择文件', 'error');
        }
      }));

      builder.remoteClipboardChangedCallback(function (data) {
        rdpClipboardRemoteChanged(data);
      });
      builder.forceClipboardUpdateCallback(async function () {
        const current = rdpState.session;
        if (!current) return;
        // 远程请求刷新剪贴板格式列表时，若当前是刚发送的文件列表，必须重新
        // 宣告文件而不是发送本机文本；否则 Windows 的 Ctrl+V 将看不到文件。
        if (rdpFiles.pasteGuardActive && rdpFiles.lastDescriptors.length) {
          try {
            current.invokeExtension(new mod.Extension('initiate_file_copy', rdpFiles.lastDescriptors));
            armRdpFilePasteGuard();
          } catch (e) { /* ignore */ }
          return;
        }
        await rdpClipboardSyncLocal(current, true);
      });
      builder.setCursorStyleCallbackContext(canvas);
      builder.setCursorStyleCallback(function (style) { canvas.style.cursor = style || 'default'; });

      const session = await builder.connect();
      cred = null; // 建立连接后不再保留明文凭据引用
      if (rdpState.seq !== seq) {
        try { session.shutdown(); } catch (e) { /* ignore */ }
        return;
      }
      rdpState.session = session;
      rdpState.connected = true;
      rdpState.connecting = false;

      const ds = session.desktopSize();
      canvas.width = ds.width;
      canvas.height = ds.height;
      syncRdpResolutionSelect(ds.width, ds.height);
      rdpSetOverlay(null);
      const wrap = rdpEl('#rdp-canvas-wrap');
      const empty = rdpEl('#rdp-empty');
      if (empty) empty.style.display = 'none';
      if (wrap) wrap.style.display = '';
      fitRdpCanvas();
      rdpSetStatus('connected', '已连接 · ' + ds.width + '×' + ds.height);
      if (connectBtn) { connectBtn.disabled = true; connectBtn.innerHTML = I.check + '已连接'; }
      if (disconnectBtn) disconnectBtn.disabled = false;
      if (resSelect) resSelect.disabled = false;
      const filesBtn = rdpEl('#rdp-files');
      if (filesBtn) filesBtn.disabled = false;
      if (ds.width !== resolution.w || ds.height !== resolution.h) {
        toast('远程主机仅支持到 ' + ds.width + '×' + ds.height + '，当前分辨率已保持为该值（可能受虚拟机显示驱动或最大分辨率限制）', 'error');
      }

      if (rdpState.abort) { try { rdpState.abort.abort(); } catch (e) { /* ignore */ } }
      rdpState.abort = new AbortController();
      bindRdpInput(canvas, session, mod, rdpState.abort.signal);
      canvas.focus();
      rdpStartRecord(session, canvas, host, { w: ds.width, h: ds.height }, recordRef, rdpState.accountId);
      rdpClipboardStart(session);

      session.run().then(function (info) {
        if (rdpState.session !== session) return;
        let reason = '';
        try { reason = info && info.reason ? info.reason() : ''; } catch (e) { /* ignore */ }
        rdpFinish('', reason ? '会话已结束（' + reason + '）' : '会话已结束');
      }).catch(function (e) {
        if (rdpState.session !== session) return;
        const msg = rdpErrorText(e);
        rdpFinish('error', '连接中断');
        const title = rdpEl('#rdp-empty-title');
        const sub = rdpEl('#rdp-empty-sub');
        if (title) title.textContent = '连接中断';
        if (sub) sub.textContent = msg;
        toast('远程桌面连接中断：' + msg, 'error');
      });
    } catch (e) {
      cred = null;
      if (rdpState.seq !== seq) return;
      const msg = rdpErrorText(e);
      rdpFinish('error', '连接失败');
      const title = rdpEl('#rdp-empty-title');
      const sub = rdpEl('#rdp-empty-sub');
      if (title) title.textContent = '连接失败';
      if (sub) sub.textContent = msg;
      toast('远程桌面连接失败：' + msg, 'error');
    }
  }

  const rdpTree = {
    hosts: [],
    groups: [],
    collapsed: new Set(),
    search: ''
  };

  function rdpTreeSidebarHtml() {
    return '<aside class="term-sidebar rdp-sidebar">' +
      '<div class="term-sidebar-head">' +
        '<div class="term-sidebar-title">' + I.desktop + '<span>RDP 主机目录</span></div>' +
        '<button type="button" class="icon-btn" id="rdp-tree-refresh" title="刷新主机目录">' + I.refresh + '</button>' +
      '</div>' +
      '<div class="term-sidebar-search">' + I.search + '<input class="input input-sm" id="rdp-tree-search" placeholder="搜索主机 / IP / 分组" autocomplete="off" value="' + esc(rdpTree.search) + '"></div>' +
      '<div class="term-tree" id="rdp-tree"></div>' +
    '</aside>';
  }

  function renderRdpHostTree(selectedHostId) {
    const tree = rdpEl('#rdp-tree');
    if (!tree) return;
    const kw = String(rdpTree.search || '').trim().toLowerCase();
    const hosts = rdpTree.hosts || [];
    if (!hosts.length) {
      tree.innerHTML = '<div class="term-tree-empty">还没有 RDP 主机<br>请在「主机资产」中添加主机<br>并将「连接协议」设置为 RDP</div>';
      return;
    }
    const hostRow = function (h, showGroup) {
      const sel = String(h.id) === String(selectedHostId || '');
      const port = h.port || 3389;
      const osMeta = hostOSMeta(h);
      const sub = esc(h.ip) + ':' + port + (showGroup && h.group_name ? ' · ' + esc(h.group_name) : '');
      return '<button type="button" class="term-tree-host' + (sel ? ' active' : '') + '" data-rdp-tree-pick="' + h.id + '" title="' + esc(h.name + ' · ' + h.ip + ':' + port) + '">' +
        '<span class="host-os-icon term-tree-os-icon os-' + osMeta.key + '" title="' + esc(osMeta.label) + '">' + osMeta.icon + '</span>' +
        '<span class="term-tree-hostmain">' +
          '<span class="term-tree-hostname">' + esc(h.name) + '</span>' +
          '<span class="term-tree-hostip">' + sub + '</span>' +
        '</span>' +
        '<span class="dot ' + esc(h.status || 'unknown') + '"></span>' +
      '</button>';
    };
    if (kw) {
      const matched = hosts.filter(function (h) {
        return [h.name, h.ip, h.group_name, h.tags, h.os].some(function (v) {
          return String(v || '').toLowerCase().indexOf(kw) >= 0;
        });
      });
      tree.innerHTML = matched.length
        ? matched.map(function (h) { return '<div class="term-tree-hostrow">' + hostRow(h, true) + '</div>'; }).join('')
        : '<div class="term-tree-empty">没有匹配的 RDP 主机</div>';
      return;
    }
    const byGroup = new Map();
    hosts.forEach(function (h) {
      const g = h.group_name || '默认分组';
      if (!byGroup.has(g)) byGroup.set(g, []);
      byGroup.get(g).push(h);
    });
    const flatGroups = flattenGroups(rdpTree.groups || []);
    const nodeByName = new Map();
    const nodeById = new Map();
    flatGroups.forEach(function (g) {
      const node = { id: g.id, name: g.name, parentId: g.parent_id && g.parent_id > 0 ? g.parent_id : null, children: [], hosts: byGroup.get(g.name) || [] };
      nodeByName.set(g.name, node);
      if (node.id > 0) nodeById.set(node.id, node);
    });
    const roots = [];
    nodeByName.forEach(function (node) {
      const p = node.parentId ? nodeById.get(node.parentId) : null;
      if (p) p.children.push(node); else roots.push(node);
    });
    byGroup.forEach(function (list, name) {
      if (nodeByName.has(name)) return;
      const node = { id: 0, name: name, parentId: null, children: [], hosts: list };
      nodeByName.set(name, node);
      roots.push(node);
    });
    function countSubtree(node) {
      let total = node.hosts.length;
      node.children.forEach(function (c) { total += countSubtree(c); });
      node.total = total;
      return total;
    }
    function renderNode(node, depth) {
      countSubtree(node);
      if (node.total === 0) return '';
      const collapsed = rdpTree.collapsed.has(node.name);
      let body = '';
      if (!collapsed) {
        body = '<div class="term-tree-groupbody">' +
          node.children.map(function (c) { return renderNode(c, depth + 1); }).join('') +
          node.hosts.map(function (h) {
            return '<div class="term-tree-hostrow" style="padding-left:' + (18 + depth * 14) + 'px">' + hostRow(h, false) + '</div>';
          }).join('') +
        '</div>';
      }
      return '<div class="term-tree-node">' +
        '<div class="term-tree-group" data-rdp-tree-group="' + esc(node.name) + '" style="padding-left:' + (6 + depth * 14) + 'px">' +
          '<span class="term-tree-chevron' + (collapsed ? ' collapsed' : '') + '">' + I.chevronDown + '</span>' +
          '<span class="term-tree-folder">' + I.folder + '</span>' +
          '<span class="term-tree-groupname">' + esc(node.name) + '</span>' +
          '<span class="term-tree-count">' + node.total + '</span>' +
        '</div>' + body +
      '</div>';
    }
    tree.innerHTML = roots.map(function (n) { return renderNode(n, 0); }).join('') || '<div class="term-tree-empty">暂无 RDP 主机</div>';
  }

  function openRdpFromTree(hostId) {
    hostId = String(hostId || '');
    if (!hostId) return;
    const currentId = rdpState.host ? String(rdpState.host.id) : '';
    if (currentId === hostId) {
      if (!rdpState.session && !rdpState.connecting) connectRdp();
      return;
    }
    location.hash = '#/rdp?host=' + hostId;
  }

  async function reloadRdpTree() {
    const results = await Promise.all([api('/hosts'), api('/groups')]);
    rdpTree.hosts = (results[0].items || []).filter(function (h) { return (h.protocol || 'ssh') === 'rdp'; });
    rdpTree.groups = results[1].items || [];
  }

  function bindRdpSidebar(selectedHostId) {
    const search = rdpEl('#rdp-tree-search');
    if (search) {
      search.addEventListener('input', function (e) {
        rdpTree.search = e.target.value;
        renderRdpHostTree(selectedHostId);
      });
    }
    const refresh = rdpEl('#rdp-tree-refresh');
    if (refresh) {
      refresh.addEventListener('click', async function () {
        try {
          await reloadRdpTree();
          renderRdpHostTree(selectedHostId);
          toast('RDP 主机目录已刷新', 'info');
        } catch (err) {
          toast((err && err.message) || '刷新失败', 'error');
        }
      });
    }
    const tree = rdpEl('#rdp-tree');
    if (tree) {
      tree.addEventListener('click', function (e) {
        const groupEl = e.target.closest('[data-rdp-tree-group]');
        if (groupEl) {
          const name = groupEl.dataset.rdpTreeGroup;
          if (rdpTree.collapsed.has(name)) rdpTree.collapsed.delete(name);
          else rdpTree.collapsed.add(name);
          renderRdpHostTree(selectedHostId);
          return;
        }
        const hostEl = e.target.closest('[data-rdp-tree-pick]');
        if (hostEl) openRdpFromTree(hostEl.dataset.rdpTreePick);
      });
    }
    renderRdpHostTree(selectedHostId);
  }

  async function renderRdp(root, params) {
    const requestedHostId = params ? (params.get('host') || '') : '';
    const savedHostId = (rdpState.viewEl && rdpState.host) ? String(rdpState.host.id) : '';
    const hostId = requestedHostId || savedHostId;

    // 从其他页面返回远程桌面：沿用原视图与连接（画布、录像、输入绑定均保留）。
    if (hostId && savedHostId && String(hostId) === savedHostId) {
      const view = rdpState.viewEl;
      root.innerHTML = '';
      root.appendChild(view);
      try {
        await reloadRdpTree();
      } catch (e) { /* 刷新目录失败时保留原目录与现有连接 */ }
      const search = rdpEl('#rdp-tree-search');
      if (search) search.value = rdpTree.search || '';
      renderRdpHostTree(String(hostId));
      if (rdpState.connected) {
        requestAnimationFrame(function () {
          if (currentPage !== 'rdp') return;
          fitRdpCanvas();
        });
      }
      return;
    }

    await reloadRdpTree();

    if (!hostId) {
      disposeRdp('关闭远程桌面页面');
      root.innerHTML =
        '<div class="card terminal-card rdp-shell-card">' +
          '<div class="terminal-layout">' +
            rdpTreeSidebarHtml() +
            '<div class="rdp-main">' +
              '<div class="rdp-stage">' +
                (rdpTree.hosts.length
                  ? '<div class="rdp-empty">' + I.desktop +
                      '<div class="rdp-empty-title">在左侧目录中点击 RDP 主机即可打开远程桌面</div>' +
                      '<div class="rdp-empty-sub">仅显示连接协议为 RDP 的主机，按分组层级展示；点击主机后将直接发起连接</div>' +
                    '</div>'
                  : '<div class="rdp-empty">' + I.desktop +
                      '<div class="rdp-empty-title">还没有 RDP 主机</div>' +
                      '<div class="rdp-empty-sub">到「主机资产」新增或编辑主机，将「连接协议」设置为 RDP，即可在浏览器中打开 Windows 远程桌面</div>' +
                      '<a class="btn primary sm rdp-empty-link" href="#/hosts">' + I.server + '前往主机资产</a>' +
                    '</div>') +
              '</div>' +
            '</div>' +
          '</div>' +
        '</div>';
      bindRdpSidebar('');
      return;
    }

    const host = await api('/hosts/' + hostId);
    // 选择另一台主机或重新建立视图前，关闭当前远程桌面会话与录像。
    disposeRdp('切换远程桌面主机');
    if ((host.protocol || 'ssh') !== 'rdp') {
      root.innerHTML =
        '<div class="card terminal-card rdp-shell-card">' +
          '<div class="terminal-layout">' +
            rdpTreeSidebarHtml() +
            '<div class="rdp-main">' +
              '<div class="rdp-stage">' +
                '<div class="rdp-empty">' + I.terminal +
                  '<div class="rdp-empty-title">该主机不是 RDP 协议</div>' +
                  '<div class="rdp-empty-sub">「' + esc(host.name) + '」当前使用 SSH 协议，请使用 Web 终端连接，或在主机资产中将其连接协议改为 RDP</div>' +
                  '<a class="btn primary sm rdp-empty-link" href="#/terminal?host=' + host.id + '">' + I.terminal + '使用 Web 终端</a>' +
                '</div>' +
              '</div>' +
            '</div>' +
          '</div>' +
        '</div>';
      bindRdpSidebar('');
      return;
    }

    const port = host.port || 3389;
    if (!rdpState.host || rdpState.host.id !== host.id) rdpState.accountId = 0;
    rdpState.host = host;
    const selectedRes = storedRdpResolution();
    const resOptions = RDP_RESOLUTIONS.map(function (r) {
      const val = rdpResValue(r);
      return '<option value="' + val + '"' + (val === selectedRes ? ' selected' : '') + '>' + r.w + '×' + r.h + '</option>';
    }).join('');
    root.innerHTML =
      '<div class="card terminal-card rdp-shell-card">' +
        '<div class="terminal-layout">' +
          rdpTreeSidebarHtml() +
          '<div class="rdp-main">' +
            '<div class="rdp-bar">' +
              '<div class="rdp-target">' +
                '<span class="rdp-target-icon">' + I.desktop + '</span>' +
                '<div class="rdp-target-main">' +
                  '<div class="rdp-target-name">' + esc(host.name) + ' <span class="tag tag-indigo">RDP</span></div>' +
                  '<div class="rdp-target-sub mono">' + esc(host.ip) + ':' + port + ' · ' + esc(host.username) + (host.group_name ? ' · ' + esc(host.group_name) : '') + '</div>' +
                '</div>' +
              '</div>' +
              '<div class="rdp-actions">' +
                '<label class="rdp-res-picker" title="远程桌面分辨率（连接前选择或连接后切换）"><span>分辨率</span>' +
                  '<select class="input input-sm" id="rdp-resolution">' + resOptions + '</select>' +
                '</label>' +
                '<button class="btn primary" id="rdp-connect">' + I.desktop + '连接</button>' +
                '<button class="btn ghost" id="rdp-disconnect" disabled>' + I.x + '断开</button>' +
                '<button class="btn ghost" id="rdp-files" type="button" disabled title="通过远程剪贴板在 Windows 与浏览器之间传输文件">' + I.folder + '文件传输<span class="rdp-files-badge" id="rdp-files-badge" style="display:none"></span></button>' +
                '<span class="rdp-status" id="rdp-status"><span class="dot"></span><span id="rdp-status-text">未连接</span></span>' +
              '</div>' +
            '</div>' +
            '<div class="rdp-stage" id="rdp-stage">' +
              '<div class="rdp-empty" id="rdp-empty">' + I.desktop +
                '<div class="rdp-empty-title" id="rdp-empty-title">点击「连接」打开 Windows 远程桌面</div>' +
                '<div class="rdp-empty-sub" id="rdp-empty-sub">通过浏览器直接连接，无需安装远程桌面客户端</div>' +
              '</div>' +
              '<div class="rdp-canvas-wrap" id="rdp-canvas-wrap" style="display:none"><canvas id="rdp-canvas" class="rdp-canvas" tabindex="0"></canvas></div>' +
              '<div class="rdp-overlay" id="rdp-overlay" style="display:none"><span class="spinner"></span><span id="rdp-overlay-text">正在连接…</span></div>' +
            '</div>' +
            '<div class="rdp-foot">' +
              '<span class="rdp-foot-item">' + I.info + '使用 Windows 账户与密码登录，连接经由平台 RDP 代理转发；支持本机与远程 Windows 双向同步纯文本剪贴板（需浏览器允许剪贴板权限）</span>' +
              '<span class="rdp-foot-item">画面自动适应窗口大小，调节分辨率时若当前会话不支持将自动重连生效</span>' +
            '</div>' +
          '</div>' +
        '</div>' +
      '</div>';

    rdpState.viewEl = root.firstElementChild;
    bindRdpSidebar(hostId);
    rdpEl('#rdp-connect').addEventListener('click', connectRdp);
    rdpEl('#rdp-disconnect').addEventListener('click', disconnectRdp);
    rdpEl('#rdp-files').addEventListener('click', openRdpFilesModal);
    rdpEl('#rdp-resolution').addEventListener('change', function () {
      const res = currentRdpResolution();
      try { localStorage.setItem(RDP_RES_STORAGE, rdpResValue(res)); } catch (e) { /* ignore */ }
      if (rdpState.connected && rdpState.session) applyRdpResolution(res);
    });
    rdpState.resizeHandler = function () {
      if (rdpState.connected) fitRdpCanvas();
    };
    window.addEventListener('resize', rdpState.resizeHandler);
    if (typeof ResizeObserver !== 'undefined') {
      const stage = rdpEl('#rdp-stage');
      if (stage) {
        rdpState.resizeObserver = new ResizeObserver(function () {
          if (rdpState.connected) fitRdpCanvas();
        });
        rdpState.resizeObserver.observe(stage);
      }
    }
    // 从主机列表「桌面」或左侧目录点击主机进入时自动发起连接
    connectRdp();
  }

  /* ============================== 页面：插件中心 ============================== */

  const pluginState = {
    plugins: [],
    hosts: [],
    groups: [],
    runs: [],
    runTotal: 0,
    lastRun: null
  };

  async function reloadPluginsData() {
    const results = await Promise.all([
      api('/plugins'),
      api('/hosts'),
      api('/groups'),
      api('/plugins/runs?page=1&page_size=20')
    ]);
    pluginState.plugins = results[0].items || [];
    pluginNavPlugins = pluginState.plugins.filter(canUsePlugin);
    pluginState.hosts = (results[1].items || []).filter(function (h) { return (h.protocol || 'ssh') !== 'rdp'; });
    pluginState.groups = results[2].items || [];
    pluginState.runs = results[3].items || [];
    pluginState.runTotal = results[3].total || 0;
  }

  function pluginRunDuration(run) {
    if (!run || !run.started_at || !run.ended_at) return '—';
    const ms = new Date(run.ended_at).getTime() - new Date(run.started_at).getTime();
    if (!isFinite(ms) || ms < 0) return '—';
    return ms >= 1000 ? (ms / 1000).toFixed(1) + ' s' : Math.round(ms) + ' ms';
  }

  function pluginRunResultHtml(run, inline) {
    const results = run.results || [];
    const hostCards = results.map(function (r) {
      return '<div class="plugin-result-item ' + (r.status === 'success' ? 'ok' : 'bad') + '">' +
        '<div class="plugin-result-head">' +
          '<div class="plugin-result-hostline"><span class="plugin-result-host">' + esc(r.host_name) + '</span>' +
            (r.ip ? ' <span class="mono muted">' + esc(r.ip) + '</span>' : '') + '</div>' +
          '<div class="plugin-result-meta">' + execPill(r.status) +
            '<span class="muted">退出码 ' + r.exit_code + '</span>' +
            '<span class="muted">' + r.duration_ms + ' ms</span></div>' +
        '</div>' +
        (r.error ? '<div class="plugin-result-error">' + esc(r.error) + '</div>' : '') +
        (r.output ? '<pre class="plugin-output">' + esc(r.output) + '</pre>' : (!r.error ? '<div class="muted plugin-result-empty">无输出</div>' : '')) +
      '</div>';
    }).join('');
    const paramKeys = run.params ? Object.keys(run.params) : [];
    return '<section class="card plugin-result-card' + (inline ? '' : ' in-modal') + '">' +
      '<div class="card-head plugin-result-card-head">' +
        '<div>' +
          '<h3>执行结果 · ' + esc(run.plugin_name) + ' / ' + esc(run.action_name) + '</h3>' +
          '<div class="muted plugin-result-summary">' + esc(run.operator || '—') + ' · ' + esc(fmtTime(run.started_at || run.created_at)) + ' · ' + (run.success_count || 0) + ' / ' + (run.host_count || 0) + ' 成功</div>' +
        '</div>' +
        '<div>' + execPill(run.status) + '</div>' +
      '</div>' +
      '<div class="card-body plugin-result-body">' +
        (paramKeys.length ? '<div class="plugin-params"><span class="muted">执行参数：</span>' + paramKeys.map(function (k) {
          return '<span class="tag tag-plain"><span class="mono">' + esc(k) + '</span> = ' + esc(run.params[k] === '' ? '（空）' : run.params[k]) + '</span>';
        }).join(' ') + '</div>' : '') +
        (hostCards || emptyState('info', '无执行结果', '')) +
      '</div>' +
    '</section>';
  }

  function pluginCardHtml(p, admin) {
    const enabled = !!p.enabled;
    const actions = Array.isArray(p.actions) ? p.actions : [];
    const openBtn = enabled && canUsePlugin(p)
      ? '<a class="btn primary sm plugin-page-link" href="#/' + esc(pluginPagePath(p)) + '">' + I.desktop + '打开功能页</a>'
      : '<span class="plugin-disabled-hint">' + (enabled ? '本地插件仅管理员可运行' : '插件已停用，启用后可打开功能页') + '</span>';
    return '<article class="card plugin-card' + (enabled ? '' : ' disabled') + '">' +
      '<div class="plugin-card-head">' +
        '<div class="plugin-card-title">' +
          '<span class="plugin-card-icon ' + (p.type === 'local' ? 'local' : 'remote') + '">' + (I[p.icon] || I.puzzle) + '</span>' +
          '<div class="plugin-card-main">' +
            '<div class="plugin-card-name">' + esc(p.name) + (p.version ? ' <span class="plugin-version">v' + esc(p.version) + '</span>' : '') + '</div>' +
            '<div class="plugin-card-meta"><span class="tag ' + (p.type === 'local' ? 'tag-green' : 'tag-indigo') + '">' + esc(p.type_label || (p.type === 'local' ? '平台本地脚本' : '远程主机脚本')) + '</span>' +
              (p.author ? '<span class="muted">' + esc(p.author) + '</span>' : '') +
              (!enabled ? '<span class="tag tag-red">已停用</span>' : '') +
            '</div>' +
          '</div>' +
        '</div>' +
        (admin
          ? '<div class="plugin-card-admin">' +
              '<button type="button" class="btn ghost sm" data-plugin-toggle="' + p.id + '" data-enabled="' + (enabled ? '1' : '0') + '">' + I.power + (enabled ? '停用' : '启用') + '</button>' +
              '<button type="button" class="icon-btn danger" data-plugin-delete="' + p.id + '" title="卸载插件">' + I.trash + '</button>' +
            '</div>'
          : '') +
      '</div>' +
      '<div class="plugin-card-desc">' + esc(p.description || '暂无描述') + '</div>' +
      '<div class="plugin-card-foot plugin-card-foot-manage">' +
        '<span class="mono muted">ID: ' + esc(p.key) + '</span>' +
        '<span class="muted">' + actions.length + ' 个动作</span>' +
        '<span class="spacer"></span>' + openBtn +
      '</div>' +
    '</article>';
  }

  function renderPluginsPage(root) {
    const admin = isAdmin();
    const plugins = pluginState.plugins;
    root.innerHTML =
      '<div class="toolbar plugin-toolbar">' +
        '<div class="plugin-intro">' +
          '<span class="plugin-intro-icon">' + I.puzzle + '</span>' +
          '<div><div class="plugin-intro-title">插件中心</div><div class="muted">管理插件安装、升级、启停与卸载；启用插件后，左侧会按插件生成独立目录与功能入口</div></div>' +
        '</div>' +
        '<div class="spacer"></div>' +
        (admin
          ? '<button class="btn ghost" id="plugin-help-btn">' + I.info + '插件标准</button>' +
            '<button class="btn primary" id="plugin-upload-btn">' + I.upload + '上传插件</button>'
          : '') +
      '</div>' +
      (plugins.length
        ? '<div class="plugin-grid">' + plugins.map(function (p) { return pluginCardHtml(p, admin); }).join('') + '</div>'
        : '<div class="card"><div class="card-body">' + emptyState('puzzle', '还没有安装插件', admin ? '点击右上角「上传插件」安装 .zip 插件包或 .json 清单，按需扩展平台能力' : '管理员尚未安装可用插件') + '</div></div>');
    bindPluginEvents();
  }

  async function renderPlugins(root) {
    pluginState.lastRun = null;
    await reloadPluginsData();
    refreshPluginNavDom();
    renderPluginsPage(root);
  }

  function bindPluginEvents() {
    const uploadBtn = $('#plugin-upload-btn');
    if (uploadBtn) uploadBtn.addEventListener('click', showPluginUploadModal);
    const helpBtn = $('#plugin-help-btn');
    if (helpBtn) helpBtn.addEventListener('click', showPluginHelpModal);
    const grid = $('.plugin-grid');
    if (grid) {
      grid.addEventListener('click', function (e) {
        const toggleBtn = e.target.closest('[data-plugin-toggle]');
        if (toggleBtn) {
          togglePlugin(Number(toggleBtn.dataset.pluginToggle), toggleBtn.dataset.enabled !== '1');
          return;
        }
        const delBtn = e.target.closest('[data-plugin-delete]');
        if (delBtn) deletePlugin(Number(delBtn.dataset.pluginDelete));
      });
    }
  }

  async function togglePlugin(id, enable) {
    try {
      await api('/plugins/' + id, { method: 'PUT', body: { enabled: enable } });
      toast(enable ? '插件已启用' : '插件已停用');
      await reloadPluginsData();
      refreshPluginNavDom();
      renderPluginsPage($('#content'));
    } catch (err) {
      toast((err && err.message) || '操作失败', 'error');
    }
  }

  async function deletePlugin(id) {
    const plugin = pluginState.plugins.find(function (p) { return p.id === id; });
    const ok = await confirmDialog({
      title: '卸载插件',
      message: '确定卸载插件「' + (plugin ? plugin.name : '') + '」吗？插件文件与运行记录将一并删除。',
      okText: '卸载',
      danger: true
    });
    if (!ok) return;
    try {
      await api('/plugins/' + id, { method: 'DELETE' });
      toast('插件已卸载');
      await reloadPluginsData();
      refreshPluginNavDom();
      renderPluginsPage($('#content'));
    } catch (err) {
      toast((err && err.message) || '卸载失败', 'error');
    }
  }

  async function openPluginRunDetailModal(runId) {
    try {
      const run = await api('/plugins/runs/' + runId);
      openModal({
        title: '插件运行详情',
        body: pluginRunResultHtml(run, false),
        hideOk: true,
        cancelText: '关闭',
        wide: true
      });
    } catch (err) {
      toast((err && err.message) || '加载运行记录失败', 'error');
    }
  }

  async function openPluginRunModal(plugin, action, onDone) {
    const isLocal = plugin.type === 'local';
    if (!canWrite()) { toast('只读角色无法运行插件', 'error'); return; }
    if (isLocal && !isAdmin()) { toast('仅管理员可运行本地插件', 'error'); return; }
    if (!isLocal) {
      try {
        const results = await Promise.all([api('/hosts'), api('/groups')]);
        pluginState.hosts = (results[0].items || []).filter(function (h) { return (h.protocol || 'ssh') !== 'rdp'; });
        pluginState.groups = results[1].items || [];
      } catch (err) {
        toast((err && err.message) || '加载主机列表失败', 'error');
        return;
      }
    }
    const fields = action.fields || [];
    const fieldsHtml = fields.length
      ? '<div class="plugin-form-grid">' + fields.map(function (f) {
          const id = 'plugin-field-' + f.key;
          let control;
          if (f.type === 'select') {
            control = '<select class="input" name="' + esc(f.key) + '" id="' + id + '">' + (f.options || []).map(function (opt) {
              return '<option value="' + esc(opt) + '"' + ((f.default || '') === opt ? ' selected' : '') + '>' + esc(opt) + '</option>';
            }).join('') + '</select>';
          } else {
            control = '<input class="input" name="' + esc(f.key) + '" id="' + id + '" value="' + esc(f.default || '') + '" placeholder="' + esc(f.placeholder || '') + '" autocomplete="off">';
          }
          return '<div class="field"><label' + (f.required ? ' class="required"' : '') + ' for="' + id + '">' + esc(f.label || f.key) + '</label>' + control + '</div>';
        }).join('') + '</div>'
      : '';
    const pickerHtml = isLocal ? '' : '<div class="plugin-target">' +
      '<div class="plugin-section-title">目标主机 <span class="muted">（仅 SSH 主机，自动按跳板路由连接）</span></div>' +
      '<div class="pick-toolbar">' +
        '<span class="muted" id="plugin-selected-count">已选 0 台</span><div class="spacer"></div>' +
        '<select class="input input-sm" id="plugin-group-filter" style="width:160px"><option value="">全部分组</option>' +
          flattenGroups(pluginState.groups).map(function (g) { return '<option value="' + esc(g.name) + '">' + esc(groupOptionLabel(g)) + '</option>'; }).join('') +
        '</select>' +
        '<button class="btn ghost sm" type="button" id="plugin-select-all">全选当前</button>' +
        '<button class="btn ghost sm" type="button" id="plugin-clear-all">清空</button>' +
      '</div>' +
      '<div class="pick-list plugin-pick-list" id="plugin-pick-list"></div>' +
    '</div>';
    const body = '<form id="plugin-run-form" autocomplete="off">' +
      '<div class="plugin-run-head">' +
        '<span class="plugin-card-icon ' + (isLocal ? 'local' : 'remote') + '">' + (I[plugin.icon] || I.puzzle) + '</span>' +
        '<div><div class="plugin-run-title">' + esc(plugin.name) + ' / ' + esc(action.name) + '</div>' +
          '<div class="muted">' + esc(action.description || (isLocal ? '在平台服务器执行本地脚本' : '在所选主机上通过 SSH 执行命令')) + '</div></div>' +
      '</div>' +
      '<div class="plugin-run-tip">' + I.clock + '<span>单次执行超时：' + (action.timeout_seconds || 60) + ' 秒' + (isLocal ? ' · 本地脚本以平台服务进程身份运行，请确认脚本来源可信' : '') + '</span></div>' +
      fieldsHtml +
      pickerHtml +
    '</form>';
    const selected = new Set();
    const modal = openModal({
      title: '运行插件',
      body: body,
      okText: '开始执行',
      cancelText: '取消',
      wide: true,
      onOk: async function () {
        const form = $('#plugin-run-form');
        if (!form) return false;
        const fd = new FormData(form);
        const params = {};
        for (const f of fields) {
          const raw = fd.get(f.key);
          const val = raw == null ? '' : String(raw);
          if (f.required && !val.trim()) { toast('请填写「' + (f.label || f.key) + '」', 'error'); return false; }
          params[f.key] = val;
        }
        const payload = { action_id: action.id, params: params };
        if (!isLocal) {
          const hostIds = Array.from(form.querySelectorAll('#plugin-pick-list input[type=checkbox]:checked')).map(function (c) { return Number(c.dataset.hostId); });
          if (!hostIds.length) { toast('请至少选择一台目标主机', 'error'); return false; }
          payload.host_ids = hostIds;
        }
        const okBtn = modal.el.querySelector('[data-modal-ok]');
        if (okBtn) { okBtn.disabled = true; okBtn.innerHTML = '<span class="spinner sm"></span>执行中…'; }
        try {
          const run = await api('/plugins/' + plugin.id + '/run', { method: 'POST', body: payload });
          pluginState.lastRun = run;
          toast(run.status === 'success' ? '插件执行成功' : (run.status === 'partial' ? '插件部分执行成功' : '插件执行失败'), run.status === 'success' ? 'success' : (run.status === 'partial' ? 'info' : 'error'));
          if (typeof onDone === 'function') onDone(run);
          return true;
        } catch (err) {
          if (okBtn) { okBtn.disabled = false; okBtn.innerHTML = '开始执行'; }
          throw err;
        }
      }
    });
    if (!isLocal) {
      const groupSel = modal.el.querySelector('#plugin-group-filter');
      const pickList = modal.el.querySelector('#plugin-pick-list');
      const updateCount = function () {
        const el = modal.el.querySelector('#plugin-selected-count');
        if (el) el.textContent = '已选 ' + selected.size + ' 台';
      };
      const currentList = function () {
        const set = groupSel && groupSel.value ? descendantGroupSet(pluginState.groups, groupSel.value) : null;
        return pluginState.hosts.filter(function (h) { return !set || set.has(h.group_name || '默认分组'); });
      };
      const renderList = function () {
        if (!pickList) return;
        const list = currentList();
        if (!list.length) {
          pickList.innerHTML = '<div class="plugin-pick-empty">当前分组没有可用的 SSH 主机</div>';
          updateCount();
          return;
        }
        pickList.innerHTML = list.map(function (h) {
          return '<label class="pick-row">' +
            '<input type="checkbox" data-host-id="' + h.id + '"' + (selected.has(h.id) ? ' checked' : '') + '>' +
            '<span class="dot ' + esc(h.status || 'unknown') + '"></span>' +
            '<span class="pick-name">' + esc(h.name) + '</span>' +
            '<span class="mono muted pick-ip">' + esc(h.ip) + ':' + (h.port || 22) + '</span>' +
            '<span class="tag">' + esc(h.group_name || '未分组') + '</span>' +
          '</label>';
        }).join('');
        updateCount();
      };
      if (groupSel) groupSel.addEventListener('change', renderList);
      if (pickList) {
        pickList.addEventListener('change', function (e) {
          const cb = e.target.closest('input[type=checkbox][data-host-id]');
          if (!cb) return;
          const id = Number(cb.dataset.hostId);
          if (cb.checked) selected.add(id); else selected.delete(id);
          updateCount();
        });
      }
      const selAll = modal.el.querySelector('#plugin-select-all');
      if (selAll) selAll.addEventListener('click', function () {
        currentList().forEach(function (h) { selected.add(h.id); });
        renderList();
      });
      const clearAll = modal.el.querySelector('#plugin-clear-all');
      if (clearAll) clearAll.addEventListener('click', function () { selected.clear(); renderList(); });
      renderList();
    }
  }

  function renderGenericPluginPage(root, plugin) {
    const actions = Array.isArray(plugin.actions) ? plugin.actions : [];
    const canRun = canWrite() && (plugin.type !== 'local' || isAdmin());
    const actionCards = actions.map(function (action) {
      const fieldCount = (action.fields || []).length;
      return '<article class="card plugin-generic-card">' +
        '<div class="plugin-generic-card-main">' +
          '<div class="plugin-generic-title">' + esc(action.name) + '</div>' +
          '<div class="muted plugin-generic-desc">' + esc(action.description || '运行此插件动作') + '</div>' +
          '<div class="plugin-generic-meta"><span class="tag">超时 ' + (action.timeout_seconds || 60) + ' 秒</span><span class="tag">' + fieldCount + ' 个参数</span></div>' +
        '</div>' +
        '<button type="button" class="btn primary sm" data-plugin-page-action="' + esc(action.id) + '"' + (canRun ? '' : ' disabled') + '>' + I.play + '运行</button>' +
      '</article>';
    }).join('');
    let hint = '';
    if (!canWrite()) hint = '当前角色为只读成员，无法运行插件动作';
    else if (plugin.type === 'local' && !isAdmin()) hint = '本地插件仅管理员可运行';
    root.innerHTML =
      '<div class="plugin-generic-page">' +
        '<div class="card plugin-generic-head">' +
          '<span class="plugin-card-icon ' + (plugin.type === 'local' ? 'local' : 'remote') + '">' + (I[plugin.icon] || I.puzzle) + '</span>' +
          '<div class="plugin-generic-headmain">' +
            '<div class="plugin-generic-name">' + esc(pluginPageTitle(plugin)) + (plugin.version ? ' <span class="plugin-version">v' + esc(plugin.version) + '</span>' : '') + '</div>' +
            '<div class="muted">' + esc(plugin.description || '') + '</div>' +
            '<div class="plugin-generic-meta"><span class="tag ' + (plugin.type === 'local' ? 'tag-green' : 'tag-indigo') + '">' + esc(plugin.type_label || (plugin.type === 'local' ? '平台本地脚本' : '远程主机脚本')) + '</span>' +
              (plugin.author ? '<span class="muted">' + esc(plugin.author) + '</span>' : '') + '</div>' +
          '</div>' +
        '</div>' +
        (hint ? '<div class="plugin-generic-hint">' + I.info + '<span>' + esc(hint) + '</span></div>' : '') +
        '<div class="plugin-generic-grid">' + (actionCards || emptyState('puzzle', '插件未定义动作', '')) + '</div>' +
        '<div id="plugin-page-result"></div>' +
      '</div>';
    root.querySelectorAll('[data-plugin-page-action]').forEach(function (btn) {
      btn.addEventListener('click', function () {
        const action = actions.find(function (item) { return item.id === btn.dataset.pluginPageAction; });
        if (!action) return;
        openPluginRunModal(plugin, action, function (run) {
          const box = document.getElementById('plugin-page-result');
          if (box) {
            box.innerHTML = pluginRunResultHtml(run, true);
            if (box.scrollIntoView) box.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
          }
        });
      });
    });
  }

  async function renderPluginPage(root, plugin) {
    if (plugin.ui && plugin.ui.entry) {
      try {
        const data = await api('/plugins/' + plugin.id + '/ui');
        root.innerHTML = '<div class="plugin-page-shell"><iframe id="plugin-page-frame" class="plugin-page-frame" title="' + esc(pluginPageTitle(plugin)) + '"></iframe></div>';
        const frame = $('#plugin-page-frame');
        if (frame) frame.srcdoc = data.html || '';
        return;
      } catch (err) {
        toast((err && err.message) || '加载插件管理页面失败', 'error');
      }
    }
    renderGenericPluginPage(root, plugin);
  }

  function showPluginUploadModal() {
    if (!isAdmin()) return;
    const body =
      '<form id="plugin-upload-form" autocomplete="off">' +
        '<div class="plugin-upload-box">' +
          '<label class="plugin-upload-label" for="plugin-upload-input">' +
            '<span class="plugin-upload-icon">' + I.upload + '</span>' +
            '<div><strong>选择插件包文件</strong><span>支持 .zip（根目录包含 plugin.json 及可选脚本）或仅包含远程动作的 .json 清单，最大 20 MiB</span></div>' +
          '</label>' +
          '<input type="file" id="plugin-upload-input" name="file" accept=".zip,.json,application/zip,application/json" hidden>' +
          '<div class="plugin-upload-file" id="plugin-upload-file">尚未选择文件</div>' +
        '</div>' +
        '<div class="plugin-upload-hint">' + I.info +
          '<div>安装或升级会按清单中的 <code class="inline-code">id</code> 覆盖同名插件；上传后默认启用并在左侧按插件生成独立目录与功能入口，可在插件卡片中停用或卸载。本地脚本插件会以平台服务进程身份在服务器上运行，请确认插件来源可信。</div>' +
        '</div>' +
      '</form>';
    const modal = openModal({
      title: '上传插件',
      body: body,
      okText: '安装插件',
      cancelText: '取消',
      wide: true,
      onOk: async function () {
        const input = $('#plugin-upload-input');
        if (!input || !input.files || !input.files.length) { toast('请先选择插件包文件', 'error'); return false; }
        const file = input.files[0];
        if (file.size > 20 * 1024 * 1024) { toast('插件包不能超过 20 MiB', 'error'); return false; }
        const fd = new FormData();
        fd.append('file', file);
        const res = await fetch('/api/plugins', {
          method: 'POST',
          headers: state.token ? { Authorization: 'Bearer ' + state.token } : {},
          body: fd
        });
        let data = {};
        try { data = await res.json(); } catch (e) { data = {}; }
        if (!res.ok) throw new Error(data.error || ('上传失败（HTTP ' + res.status + '）'));
        toast('插件「' + (data.name || '') + '」已安装');
        await reloadPluginsData();
        refreshPluginNavDom();
        renderPluginsPage($('#content'));
        return true;
      }
    });
    const input = modal.el.querySelector('#plugin-upload-input');
    const fileEl = modal.el.querySelector('#plugin-upload-file');
    if (input) {
      input.addEventListener('change', function () {
        if (fileEl) fileEl.textContent = input.files && input.files.length
          ? (input.files[0].name + ' · ' + sftpFmtSize(input.files[0].size))
          : '尚未选择文件';
      });
    }
  }

  function showPluginHelpModal() {
    const remoteSample = JSON.stringify({
      id: 'disk-check',
      name: '磁盘巡检',
      version: '1.0.0',
      description: '检查 Linux 主机磁盘占用',
      author: 'ops',
      icon: 'activity',
      type: 'remote',
      actions: [
        {
          id: 'df',
          name: '查看磁盘',
          description: '执行 df -h 查看挂载点使用率',
          command: 'df -h {{path}}',
          timeout_seconds: 30,
          fields: [
            { key: 'path', label: '挂载点或目录', default: '/', required: true }
          ]
        }
      ]
    }, null, 2);
    const localSample = JSON.stringify({
      id: 'local-check',
      name: '本地检查脚本',
      version: '1.0.0',
      description: '在平台服务器执行插件包内的脚本',
      type: 'local',
      actions: [
        {
          id: 'run',
          name: '执行检查',
          entry: 'bin/check.sh',
          args: ['{{target}}'],
          timeout_seconds: 30,
          fields: [{ key: 'target', label: '检查目标', default: 'all' }]
        }
      ]
    }, null, 2);
    openModal({
      title: 'OpsDeck 插件标准 v1.1',
      hideOk: true,
      cancelText: '关闭',
      xwide: true,
      body: '<div class="plugin-help">' +
        '<div class="plugin-help-section">' +
          '<h4>清单基本要求</h4>' +
          '<p>清单为单个 JSON 对象，字段名区分大小写。<code class="inline-code">id</code>、<code class="inline-code">name</code>、<code class="inline-code">version</code>、<code class="inline-code">type</code>、<code class="inline-code">actions</code> 为必填；<code class="inline-code">version</code> 必须符合 SemVer 2.0.0（如 <code class="inline-code">1.0.0</code>），<code class="inline-code">type</code> 必须显式填写 <code class="inline-code">remote</code> 或 <code class="inline-code">local</code>。出现未知字段、字段类型错误或多余内容将被拒绝安装。</p>' +
          '<p>插件 <code class="inline-code">id</code> 必须以小写字母开头，仅含小写字母、数字、<code class="inline-code">-</code>、<code class="inline-code">_</code>，长度 2-49；同一 id 再次上传视为升级。动作 id 以字母或数字开头，仅含字母、数字、<code class="inline-code">-</code>、<code class="inline-code">_</code>，长度 1-49 且在同一插件内唯一；单个插件 1-20 个动作。</p>' +
          '<p>参数 <code class="inline-code">key</code> 必须是小写 snake_case（小写字母开头，仅含小写字母、数字、下划线，长度 1-32），每个动作最多 20 个参数。参数类型仅支持 <code class="inline-code">text</code> / <code class="inline-code">select</code>；<code class="inline-code">select</code> 必须提供 1-100 个 <code class="inline-code">options</code>，默认值必须属于选项之一。超时 <code class="inline-code">timeout_seconds</code> 为 1-300 秒的整数，默认 60 秒。</p>' +
          '<p><code class="inline-code">description</code>（≤500 字符）、<code class="inline-code">author</code>（≤64 字符）、<code class="inline-code">icon</code>（平台内置图标名，默认 puzzle）、<code class="inline-code">ui</code> 为可选字段。完整规则见项目 <code class="inline-code">docs/PLUGIN_STANDARD.md</code> 与 <code class="inline-code">docs/plugin.schema.json</code>。</p>' +
        '</div>' +
        '<div class="plugin-help-section">' +
          '<h4>插件功能页（ui）</h4>' +
          '<p>插件中心只负责安装、升级、启停、卸载。已启用的插件会在左侧按插件名生成独立目录并拥有功能页：提供 <code class="inline-code">ui.entry</code> 时使用插件自带单文件 HTML 管理页面（ZIP 内必须存在，如 <code class="inline-code">ui/index.html</code>，≤2 MiB），否则平台自动生成通用动作页。自定义页面可内联 CSS/JS，并通过 <code class="inline-code">window.parent.OpsDeckPlugins.runAction(pluginId, actionId, params)</code> 调用本插件动作；纯 .json 清单不能提供 ui 页面。</p>' +
        '</div>' +
        '<div class="plugin-help-section">' +
          '<h4>远程插件（type: remote）</h4>' +
          '<p>动作必须定义 <code class="inline-code">command</code>，禁止定义 <code class="inline-code">entry</code> / <code class="inline-code">args</code>。在所选 SSH 主机上执行（自动走跳板路由，RDP 主机不可选）；单次 1-100 台主机、16 并发，超时时长由动作定义。命令中使用 <code class="inline-code">{{参数key}}</code> 引用已声明参数，平台自动做 POSIX Shell 单引号转义，<strong>不要自行加引号</strong>；引用未声明参数会被拒绝。单主机输出最多保留 100 KiB。</p>' +
          '<pre class="plugin-code">' + esc(remoteSample) + '</pre>' +
          '<p>仅需远程动作时可直接上传上述 <code class="inline-code">.json</code> 清单，或打包为 ZIP（推荐根目录放 <code class="inline-code">plugin.json</code>，也支持单个顶层目录）。</p>' +
        '</div>' +
        '<div class="plugin-help-section">' +
          '<h4>本地脚本插件（type: local）</h4>' +
          '<p>必须定义 <code class="inline-code">entry</code>（包内相对路径，不能是清单文件），禁止定义 <code class="inline-code">command</code>；可选 <code class="inline-code">args</code>（最多 20 项，每项 ≤1000 字符）。只能以 ZIP 上传，入口必须真实存在于包内，脚本需带 shebang 或为平台可执行二进制。平台直接执行入口文件，不经过 Shell，每个 args 元素作为一个独立参数；占位符按原值替换。参数 JSON 通过标准输入传入，同时提供 <code class="inline-code">PLUGIN_ID</code>、<code class="inline-code">PLUGIN_ACTION</code>、<code class="inline-code">PLUGIN_DIR</code>、<code class="inline-code">PLUGIN_PARAMS</code>（JSON）、<code class="inline-code">PLUGIN_PARAM_&lt;KEY&gt;</code>（参数名转大写）。仅管理员可执行本地插件，输出最多保留 256 KiB。</p>' +
          '<pre class="plugin-code">' + esc(localSample) + '</pre>' +
        '</div>' +
        '<div class="plugin-help-section">' +
          '<h4>插件包与运行约定</h4>' +
          '<ul>' +
            '<li>上传最大 20 MiB；ZIP 不允许符号链接、绝对路径、路径穿越或重复路径；安装文件（含清单）最多 200 个、解压后总计不超过 50 MiB、清单不超过 512 KiB。插件安装到 <code class="inline-code">OPS_PLUGIN_DIR/&lt;id&gt;/</code>。</li>' +
            '<li>纯 <code class="inline-code">.json</code> 仅支持 remote 插件；local 插件必须使用 ZIP 并包含入口文件。</li>' +
            '<li>新安装默认启用；同 id 升级保留启用状态与历史记录；卸载删除插件文件、记录与运行历史。停用插件不可运行，非管理员不可见。</li>' +
            '<li>权限：仅 admin 可上传 / 升级、启停、卸载；remote 动作 admin / operator 可运行，local 动作仅 admin 可运行。安装、升级、启停、卸载、运行均写审计日志。</li>' +
            '<li>运行记录会保存最终参数与输出（远程输出上限 100 KiB / 主机，本地输出上限 256 KiB），整体状态为 success / partial / failed；不要在插件参数或输出中传递密码、密钥等敏感信息。</li>' +
          '</ul>' +
        '</div>' +
      '</div>'
    });
  }

  /* ============================== 页面注册与启动 ============================== */

  const PAGES = {
    dashboard: { title: '工作台', sub: '平台运行概览与最近动态', nav: 'dashboard', render: renderDashboard },
    hosts: { title: '主机资产', sub: '维护被管理主机的连接信息与分组', nav: 'hosts', render: renderHosts },
    accounts: { title: '资产账号', sub: '集中管理可复用的主机登录账号与凭据', nav: 'accounts', render: renderAccounts },
    jumproutes: { title: '跳板路由', sub: '按主机、分组或网段为 SSH 连接配置跳板机路由', nav: 'jumproutes', render: renderJumpRoutes },
    terminal: { title: 'Web 终端', sub: '通过浏览器直接连接主机 SSH 交互终端', nav: 'terminal', render: renderTerminal, writeOnly: true },
    rdp: { title: 'RDP 远程桌面', sub: '在浏览器中远程连接 Windows 主机桌面', nav: 'rdp', render: renderRdp, writeOnly: true },
    deploy: { title: '一键部署', sub: '通过可复用模板在主机上按步骤一键执行部署', nav: 'deploy', render: renderDeploy },
    exec: { title: '批量执行', sub: '选择多台主机并发执行 Shell 命令', nav: 'exec', render: renderExec },
    cron: { title: '定时任务', sub: '按 Cron 表达式周期性执行命令', nav: 'cron', render: renderCron },
    plugins: { title: '插件中心', sub: '安装、升级、启停与卸载插件；插件功能入口按插件名显示在左侧独立目录', nav: 'plugins', render: renderPlugins },
    records: { title: '操作记录', sub: '记录 Web 终端命令与返回内容、RDP 远程桌面会话与画面录像', nav: 'records', render: renderRecords },
    audits: { title: '审计日志', sub: '记录登录与关键操作，便于追溯', nav: 'audits', render: renderAudits },
    users: { title: '用户管理', sub: '管理平台账号与角色权限', nav: 'users', render: renderUsers, adminOnly: true },
    permissions: { title: '权限管理', sub: '按角色配置资源权限矩阵（预览版，暂不参与实际鉴权）', nav: 'permissions', render: renderPermissionsPreview, adminOnly: true },
    settings: { title: '系统设置', sub: '配置平台运行参数', nav: 'settings', render: renderSettings, adminOnly: true }
  };

  // 提供给插件自带页面（HTML srcdoc iframe）调用插件动作的受控桥接。
  window.OpsDeckPlugins = {
    version: 1,
    runAction: function (pluginKey, actionId, params) {
      const plugin = pluginNavPlugins.find(function (p) { return p.key === pluginKey; }) ||
        pluginState.plugins.find(function (p) { return p.key === pluginKey && canUsePlugin(p); });
      if (!plugin) return Promise.reject(new Error('插件不存在或已停用'));
      return api('/plugins/' + plugin.id + '/run', {
        method: 'POST',
        body: { action_id: actionId, params: params || {} }
      });
    },
    openActionSocket: function (pluginKey, actionId, params) {
      const plugin = pluginNavPlugins.find(function (p) { return p.key === pluginKey; }) ||
        pluginState.plugins.find(function (p) { return p.key === pluginKey && canUsePlugin(p); });
      if (!plugin) throw new Error('插件不存在或已停用');
      const query = new URLSearchParams({
        action_id: actionId || '',
        params: JSON.stringify(params || {}),
        token: state.token || ''
      });
      const proto = location.protocol === 'https:' ? 'wss' : 'ws';
      return new WebSocket(proto + '://' + location.host + '/api/plugins/' + plugin.id + '/console?' + query.toString(), ['binary']);
    },
    refreshPlugins: async function () {
      await loadPluginNavPlugins();
      refreshPluginNavDom();
    },
    toast: function (message, type) {
      toast(message, type || 'info');
    }
  };

  async function boot() {
    window.addEventListener('hashchange', onHash);
    if (state.token) {
      try {
        const me = await api('/auth/me');
        state.user = me;
        saveAuth();
        await loadPluginNavPlugins();
        renderShell();
        await onHash();
        return;
      } catch (err) {
        if (err && err.silent) return;
        clearAuth();
        renderLogin();
        return;
      }
    }
    renderLogin();
  }

  document.addEventListener('click', function (e) {
    const dd = e.target.closest('.dropdown');
    $$('.dropdown-menu').forEach(function (m) {
      if (!m.hidden && (!dd || !dd.contains(m))) m.hidden = true;
    });
  });

  boot();
})();
