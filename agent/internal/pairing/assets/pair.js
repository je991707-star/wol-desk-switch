(() => {
  const DIAG_GROUPS = [
    { key: 'power', title: 'Windows 電源', ids: ['fast_startup', 'ac_power'] },
    { key: 'nic', title: '網路卡', ids: ['wake_enabled', 'magic_only', 'wol_magic', 'wol_shutdown', 'eee'] },
    { key: 'network', title: '網路', ids: ['wired', 'mac_match', 'net_profile', 'firewall', 'firewall_https'] },
    { key: 'hardware', title: '硬體', ids: ['bios'] }
  ];

  const statusLed = document.getElementById('status-led');
  const statusLabel = document.getElementById('status-label');
  const pairQrPanel = document.getElementById('pair-qr-panel');
  const pairOfflinePanel = document.getElementById('pair-offline-panel');
  const offlineDesc = document.getElementById('offline-desc');
  const qrImg = document.getElementById('qr-img');
  const btnRefresh = document.getElementById('btn-refresh');

  const apiKeyDisplay = document.getElementById('api-key-display');
  const btnToggleKey = document.getElementById('btn-toggle-key');
  const btnCopyKey = document.getElementById('btn-copy-key');
  const btnRegenKey = document.getElementById('btn-regen-key');
  const keyRegenConfirm = document.getElementById('key-regen-confirm');
  const btnRegenCancel = document.getElementById('btn-regen-cancel');
  const btnRegenOk = document.getElementById('btn-regen-ok');
  const certFpDisplay = document.getElementById('cert-fp-display');
  const btnRegenCert = document.getElementById('btn-regen-cert');
  const certRegenConfirm = document.getElementById('cert-regen-confirm');
  const btnCertRegenCancel = document.getElementById('btn-cert-regen-cancel');
  const btnCertRegenOk = document.getElementById('btn-cert-regen-ok');
  const keyRegenFeedback = document.getElementById('key-regen-feedback');

  const phoneConnected = document.getElementById('phone-connected');
  const phoneEmpty = document.getElementById('phone-empty');
  const phoneMeta = document.getElementById('phone-meta');

  const diagSection = document.getElementById('diagnostics');
  const diagSummaryLed = document.getElementById('diag-summary-led');
  const diagSummaryText = document.getElementById('diag-summary-text');
  const diagFeedback = document.getElementById('diag-feedback');
  const diagConfirm = document.getElementById('diag-confirm');
  const diagConfirmMsg = document.getElementById('diag-confirm-msg');
  const btnConfirmCancel = document.getElementById('btn-confirm-cancel');
  const btnConfirmOk = document.getElementById('btn-confirm-ok');
  const diagGroupsEl = document.getElementById('diag-groups');
  const btnDiagRecheck = document.getElementById('btn-diag-recheck');
  const btnDiagFixAll = document.getElementById('btn-diag-fix-all');

  let keyVisible = false;
  let copyTimer = null;
  let regenBusy = false;
  let regenFeedbackTimer = null;
  let lastRunningState = null;

  let currentReport = null;
  let diagBusy = false;
  let pendingFixId = null;
  let feedbackTimer = null;
  const groupManualState = new Map(); // groupKey -> boolean (manual expand/collapse override)
  const expandedItemIds = new Set(['bios']);

  function renderApiKey() {
    const rawKey = apiKeyDisplay.dataset.key || '';
    if (keyVisible) {
      apiKeyDisplay.textContent = rawKey || '（未設定）';
      apiKeyDisplay.classList.remove('is-masked');
      btnToggleKey.textContent = '隱藏';
    } else {
      apiKeyDisplay.textContent = rawKey ? '••••••••' : '（未設定）';
      apiKeyDisplay.classList.toggle('is-masked', Boolean(rawKey));
      btnToggleKey.textContent = '顯示';
    }
  }

  function formatRelativeTime(isoString) {
    const ts = Date.parse(isoString);
    if (Number.isNaN(ts)) {
      return '—';
    }
    const diffSec = Math.max(0, Math.floor((Date.now() - ts) / 1000));
    if (diffSec < 60) {
      return `${diffSec} 秒前`;
    }
    const diffMin = Math.floor(diffSec / 60);
    if (diffMin < 60) {
      return `${diffMin} 分鐘前`;
    }
    const diffHr = Math.floor(diffMin / 60);
    if (diffHr < 24) {
      return `${diffHr} 小時前`;
    }
    const diffDay = Math.floor(diffHr / 24);
    return `${diffDay} 天前`;
  }

  function setStatusContent(isRunning, port, errText) {
    statusLed.className = `status-led ${isRunning ? 'led-online' : 'led-offline'}`;
    statusLabel.className = isRunning ? 'status-text' : 'status-text is-error';
    if (isRunning) {
      statusLabel.textContent = `執行中　port ${port}`;
    } else {
      statusLabel.textContent = `錯誤　${errText || `port ${port} 無法啟動`}`;
    }
  }

  function applyPairingStatus(status) {
    const running = Boolean(status && status.apiRunning);
    const port = (status && status.port) ? status.port : 47800;
    const errText = (status && status.error) ? status.error : '';

    setStatusContent(running, port, errText);

    if (running) {
      pairQrPanel.classList.remove('hidden');
      pairOfflinePanel.classList.add('hidden');
      if (lastRunningState === false) {
        qrImg.src = `/qr.png?t=${Date.now()}`;
      }
    } else {
      pairQrPanel.classList.add('hidden');
      pairOfflinePanel.classList.remove('hidden');
      offlineDesc.textContent =
        `API 服務未執行，目前無法產生配對 QR Code。請確認背景服務已啟動且 port ${port} 未被其他程式占用後重試。`;
    }
    lastRunningState = running;

    if (status && status.lastPhoneSeen) {
      phoneConnected.classList.remove('hidden');
      phoneEmpty.classList.add('hidden');
      const relTime = formatRelativeTime(status.lastPhoneSeen);
      const ip = status.lastPhoneIp || '—';
      phoneMeta.textContent = `${relTime}　${ip}`;
    } else {
      phoneConnected.classList.add('hidden');
      phoneEmpty.classList.remove('hidden');
    }
  }

  async function pollStatus() {
    try {
      const res = await fetch('/status', { cache: 'no-store' });
      if (!res.ok) {
        throw new Error(`HTTP ${res.status}`);
      }
      const data = await res.json();
      applyPairingStatus(data);
    } catch (_) {
      applyPairingStatus({
        apiRunning: false,
        port: 47800,
        error: '無法連線至本機服務',
        lastPhoneSeen: null,
        lastPhoneIp: ''
      });
    }
  }

  /* ==================== WOL 檢查分組與渲染 ==================== */

  function ledClassForStatus(status) {
    if (status === 'ok') return 'led-online';
    if (status === 'fail') return 'led-offline';
    return 'led-muted';
  }

  function createRightChevronSvg() {
    const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    svg.setAttribute('class', 'diag-chevron');
    svg.setAttribute('viewBox', '0 0 24 24');
    svg.setAttribute('fill', 'none');
    svg.setAttribute('stroke', 'currentColor');
    svg.setAttribute('stroke-width', '1.75');
    svg.setAttribute('stroke-linecap', 'round');
    svg.setAttribute('stroke-linejoin', 'round');
    svg.setAttribute('aria-hidden', 'true');
    const poly = document.createElementNS('http://www.w3.org/2000/svg', 'polyline');
    poly.setAttribute('points', '9 18 15 12 9 6');
    svg.appendChild(poly);
    return svg;
  }

  function showSummaryFeedback(text, kind, autoClearMs) {
    if (feedbackTimer !== null) {
      clearTimeout(feedbackTimer);
      feedbackTimer = null;
    }
    if (!text) {
      diagFeedback.textContent = '';
      diagFeedback.className = 'diag-feedback tabular hidden';
      return;
    }
    diagFeedback.textContent = `・${text}`;
    diagFeedback.className = 'diag-feedback tabular' + (kind === 'error' ? ' is-error' : '');
    if (autoClearMs > 0) {
      feedbackTimer = setTimeout(() => {
        diagFeedback.textContent = '';
        diagFeedback.className = 'diag-feedback tabular hidden';
        feedbackTimer = null;
      }, autoClearMs);
    }
  }

  function hideConfirm() {
    pendingFixId = null;
    diagConfirm.classList.add('hidden');
  }

  function setDiagControlsBusy(busy) {
    diagBusy = busy;
    btnDiagRecheck.disabled = busy;
    btnDiagFixAll.disabled = busy;
    const fixBtns = diagGroupsEl.querySelectorAll('.diag-fix-btn');
    for (const btn of fixBtns) {
      btn.disabled = busy;
    }
  }

  function buildGroups(items) {
    const byId = new Map();
    for (const it of items) {
      byId.set(it.id, it);
    }
    const usedIds = new Set();
    const groups = [];

    for (const def of DIAG_GROUPS) {
      const groupItems = [];
      for (const id of def.ids) {
        if (byId.has(id)) {
          groupItems.push(byId.get(id));
          usedIds.add(id);
        }
      }
      if (groupItems.length > 0) {
        groups.push({ key: def.key, title: def.title, items: groupItems });
      }
    }

    const extra = items.filter((it) => !usedIds.has(it.id));
    if (extra.length > 0) {
      groups.push({ key: 'other', title: '其他', items: extra });
    }
    return groups;
  }

  function isGroupExpanded(group) {
    if (groupManualState.has(group.key)) {
      return groupManualState.get(group.key);
    }
    return group.items.some((it) => it.status !== 'ok');
  }

  function groupSummaryMeta(group) {
    const fails = group.items.filter((it) => it.status === 'fail').length;
    const nonOk = group.items.filter((it) => it.status !== 'ok').length;
    if (fails > 0) {
      return { led: 'led-offline', text: `${fails} 項需要修正`, hasFail: true };
    }
    if (nonOk > 0) {
      return { led: 'led-muted', text: `${nonOk} 項需手動確認`, hasFail: false };
    }
    return { led: 'led-online', text: `${group.items.length} 項通過`, hasFail: false };
  }

  function createItemElement(item, muteOk) {
    const isExpanded = expandedItemIds.has(item.id);
    const wrap = document.createElement('div');
    wrap.className =
      'diag-item' +
      (isExpanded ? ' is-expanded' : '') +
      (muteOk && item.status === 'ok' ? ' is-ok-muted' : '');
    wrap.dataset.id = item.id;

    const main = document.createElement('div');
    main.className = 'diag-item-main';
    main.setAttribute('role', 'button');
    main.setAttribute('tabindex', '0');
    main.setAttribute('aria-expanded', isExpanded ? 'true' : 'false');

    const left = document.createElement('div');
    left.className = 'diag-item-left';

    const led = document.createElement('span');
    led.className = `status-led ${ledClassForStatus(item.status)}`;
    led.setAttribute('aria-hidden', 'true');

    const title = document.createElement('span');
    title.className = 'diag-item-title';
    title.textContent = item.title;

    left.appendChild(led);
    left.appendChild(title);

    const right = document.createElement('div');
    right.className = 'diag-item-right';

    const cur = document.createElement('span');
    cur.className = 'diag-item-current tabular';
    cur.textContent = item.current || '—';
    right.appendChild(cur);

    if (item.status === 'fail' && item.fixable) {
      const fixBtn = document.createElement('button');
      fixBtn.type = 'button';
      fixBtn.className = 'outline-btn outline-btn-accent diag-fix-btn';
      fixBtn.textContent = '修正';
      fixBtn.disabled = diagBusy;
      fixBtn.addEventListener('click', (ev) => {
        ev.stopPropagation();
        requestFix(item.id, Boolean(item.disruptive));
      });
      right.appendChild(fixBtn);
    }

    right.appendChild(createRightChevronSvg());

    main.appendChild(left);
    main.appendChild(right);

    const toggleItem = () => {
      const nowExpanded = wrap.classList.toggle('is-expanded');
      if (nowExpanded) {
        expandedItemIds.add(item.id);
      } else {
        expandedItemIds.delete(item.id);
      }
      main.setAttribute('aria-expanded', nowExpanded ? 'true' : 'false');
    };

    main.addEventListener('click', toggleItem);
    main.addEventListener('keydown', (ev) => {
      if (ev.key === 'Enter' || ev.key === ' ') {
        ev.preventDefault();
        toggleItem();
      }
    });

    const detail = document.createElement('div');
    detail.className = 'diag-item-detail';
    detail.append(item.detail || '');
    if (item.recommended && item.id !== 'bios') {
      const rec = document.createElement('span');
      rec.className = 'diag-item-detail-rec tabular';
      rec.textContent = `建議：${item.recommended}`;
      detail.appendChild(rec);
    }

    wrap.appendChild(main);
    wrap.appendChild(detail);
    return wrap;
  }

  function renderDiagnostics(report) {
    currentReport = report;
    hideConfirm();

    if (!report || !report.supported) {
      diagSummaryLed.className = 'status-led led-muted';
      diagSummaryText.textContent = '不支援';
      diagSummaryText.className = 'diag-summary-text tabular';
      btnDiagFixAll.classList.add('hidden');
      diagGroupsEl.replaceChildren();
      const ph = document.createElement('div');
      ph.className = 'diag-placeholder';
      ph.textContent = (report && report.message) || '此平台不支援 Windows WOL 檢查。';
      diagGroupsEl.appendChild(ph);
      return;
    }

    const items = Array.isArray(report.items) ? report.items : [];
    const okCount = items.filter((it) => it.status === 'ok').length;
    const failCount = items.filter((it) => it.status === 'fail').length;
    const manualCount = items.filter((it) => it.status !== 'ok' && it.status !== 'fail').length;
    const fixableFails = items.filter((it) => it.status === 'fail' && it.fixable);

    if (failCount > 0) {
      diagSummaryLed.className = 'status-led led-offline';
      diagSummaryText.textContent = `${failCount} 項需要修正`;
      diagSummaryText.className = 'diag-summary-text tabular has-fail';
    } else if (manualCount > 0) {
      diagSummaryLed.className = 'status-led led-online';
      diagSummaryText.textContent = `${okCount} 項通過　${manualCount} 項需手動確認`;
      diagSummaryText.className = 'diag-summary-text tabular';
    } else {
      diagSummaryLed.className = 'status-led led-online';
      diagSummaryText.textContent = `${okCount} 項通過`;
      diagSummaryText.className = 'diag-summary-text tabular';
    }

    if (fixableFails.length > 0) {
      btnDiagFixAll.classList.remove('hidden');
    } else {
      btnDiagFixAll.classList.add('hidden');
    }

    const groups = buildGroups(items);
    diagGroupsEl.replaceChildren();

    for (const group of groups) {
      const groupEl = document.createElement('div');
      groupEl.className = 'diag-group';
      groupEl.dataset.group = group.key;

      const expanded = isGroupExpanded(group);
      const isAutoMixed = !groupManualState.has(group.key) && group.items.some((it) => it.status !== 'ok');

      if (!expanded) {
        const meta = groupSummaryMeta(group);
        const row = document.createElement('div');
        row.className = 'diag-group-collapsed';
        row.setAttribute('role', 'button');
        row.setAttribute('tabindex', '0');
        row.setAttribute('aria-expanded', 'false');

        const left = document.createElement('div');
        left.className = 'diag-group-collapsed-left';
        const led = document.createElement('span');
        led.className = `status-led ${meta.led}`;
        led.setAttribute('aria-hidden', 'true');
        const name = document.createElement('span');
        name.className = 'diag-group-name';
        name.textContent = group.title;
        left.appendChild(led);
        left.appendChild(name);

        const right = document.createElement('div');
        right.className = 'diag-group-collapsed-right';
        const cnt = document.createElement('span');
        cnt.className = 'diag-group-count tabular' + (meta.hasFail ? ' has-fail' : '');
        cnt.textContent = meta.text;
        right.appendChild(cnt);
        right.appendChild(createRightChevronSvg());

        row.appendChild(left);
        row.appendChild(right);

        const openGroup = () => {
          groupManualState.set(group.key, true);
          renderDiagnostics(currentReport);
        };
        row.addEventListener('click', openGroup);
        row.addEventListener('keydown', (ev) => {
          if (ev.key === 'Enter' || ev.key === ' ') {
            ev.preventDefault();
            openGroup();
          }
        });

        groupEl.appendChild(row);
      } else {
        const body = document.createElement('div');
        body.className = 'diag-group-expanded';

        const headerBtn = document.createElement('button');
        headerBtn.type = 'button';
        headerBtn.className = 'diag-group-header-btn';
        headerBtn.setAttribute('aria-expanded', 'true');
        const nameSpan = document.createElement('span');
        nameSpan.className = 'diag-group-name';
        nameSpan.textContent = group.title;
        headerBtn.appendChild(nameSpan);
        headerBtn.addEventListener('click', () => {
          groupManualState.set(group.key, false);
          renderDiagnostics(currentReport);
        });
        body.appendChild(headerBtn);

        if (group.key === 'nic' && report.adapterName) {
          const adapterEl = document.createElement('div');
          adapterEl.className = 'diag-adapter-line tabular';
          const macPart = report.adapterMac ? `（${report.adapterMac}）` : '';
          adapterEl.textContent = `檢查網卡：${report.adapterName}${macPart}`;
          body.appendChild(adapterEl);
        }

        // When a group has failures/warnings, show non-ok items first;
        // in auto-expanded multi-item groups (e.g. 網路卡), highlight non-ok items and mute ok items.
        const hasNonOk = group.items.some((it) => it.status !== 'ok');
        const ordered = hasNonOk
          ? [
              ...group.items.filter((it) => it.status === 'fail'),
              ...group.items.filter((it) => it.status !== 'fail' && it.status !== 'ok'),
              ...group.items.filter((it) => it.status === 'ok')
            ]
          : group.items;

        for (const item of ordered) {
          // For auto-expanded NIC group with failures, only highlight non-ok items (user can still re-toggle to inspect all)
          if (isAutoMixed && group.key === 'nic' && item.status === 'ok') {
            continue;
          }
          body.appendChild(createItemElement(item, hasNonOk));
        }

        groupEl.appendChild(body);
      }

      diagGroupsEl.appendChild(groupEl);
    }
  }

  async function fetchDiagnostics(resetManualState) {
    if (diagBusy) return;
    setDiagControlsBusy(true);
    if (resetManualState) {
      groupManualState.clear();
      expandedItemIds.clear();
      expandedItemIds.add('bios');
      showSummaryFeedback('檢查中…', '', 0);
    }
    try {
      const res = await fetch('/diagnostics', { cache: 'no-store' });
      if (!res.ok) {
        throw new Error(`HTTP ${res.status}`);
      }
      const rep = await res.json();
      renderDiagnostics(rep);
      if (resetManualState) {
        showSummaryFeedback('', '', 0);
      }
    } catch (err) {
      diagSummaryLed.className = 'status-led led-offline';
      diagSummaryText.textContent = '檢查失敗';
      diagSummaryText.className = 'diag-summary-text tabular has-fail';
      showSummaryFeedback(`無法取得檢查結果（${err.message || err}）`, 'error', 5000);
    } finally {
      setDiagControlsBusy(false);
    }
  }

  function hasDisruptiveFixableFail() {
    if (!currentReport || !Array.isArray(currentReport.items)) return false;
    return currentReport.items.some((it) => it.status === 'fail' && it.fixable && it.disruptive);
  }

  function requestFix(id, disruptive) {
    if (diagBusy) return;
    const needsWarn = disruptive || (id === 'all' && hasDisruptiveFixableFail());
    if (needsWarn) {
      pendingFixId = id;
      diagConfirmMsg.textContent = '修改網卡進階屬性會讓網卡中斷連線數秒，確定要繼續嗎？';
      diagConfirm.classList.remove('hidden');
      return;
    }
    executeFix(id);
  }

  async function executeFix(id) {
    const prevFailCount = currentReport ? Number(currentReport.failCount || 0) : 0;
    hideConfirm();
    setDiagControlsBusy(true);
    showSummaryFeedback('修正中…', '', 0);
    try {
      const res = await fetch('/diagnostics/fix', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ id })
      });
      const data = await res.json().catch(() => ({}));
      if (data.status === 'cancelled') {
        showSummaryFeedback(data.message || '已取消', '', 5000);
        return;
      }
      if (data.report) {
        groupManualState.clear();
        expandedItemIds.clear();
        expandedItemIds.add('bios');
        renderDiagnostics(data.report);
      }
      if (!res.ok || data.status === 'error') {
        showSummaryFeedback(data.message || `修正失敗（HTTP ${res.status}）`, 'error', 5000);
        return;
      }
      const nextFailCount = data.report ? Number(data.report.failCount || 0) : 0;
      const fixedDelta = prevFailCount - nextFailCount;
      const msg = fixedDelta > 0 ? `已修正 ${fixedDelta} 項` : '已修正';
      showSummaryFeedback(msg, '', 5000);
    } catch (err) {
      showSummaryFeedback(`修正失敗（${err.message || err}）`, 'error', 5000);
    } finally {
      setDiagControlsBusy(false);
    }
  }

  function focusDiagnosticsIfHashed() {
    if (window.location.hash === '#diagnostics' && diagSection) {
      diagSection.scrollIntoView({ behavior: 'smooth', block: 'start' });
      try {
        diagSection.focus({ preventScroll: true });
      } catch (_) {}
    }
  }

  btnDiagRecheck.addEventListener('click', () => {
    fetchDiagnostics(true);
  });

  btnDiagFixAll.addEventListener('click', () => {
    requestFix('all', false);
  });

  btnConfirmCancel.addEventListener('click', () => {
    hideConfirm();
    showSummaryFeedback('已取消', '', 5000);
  });

  btnConfirmOk.addEventListener('click', () => {
    if (pendingFixId) {
      executeFix(pendingFixId);
    }
  });

  window.addEventListener('hashchange', focusDiagnosticsIfHashed);

  /* ==================== API Key 與重整 ==================== */

  function fallbackCopy(text) {
    const ta = document.createElement('textarea');
    ta.value = text;
    ta.setAttribute('readonly', 'readonly');
    ta.style.position = 'fixed';
    ta.style.top = '-9999px';
    ta.style.left = '-9999px';
    document.body.appendChild(ta);
    ta.select();
    ta.setSelectionRange(0, text.length);
    let ok = false;
    try {
      ok = document.execCommand('copy');
    } catch (_) {
      ok = false;
    }
    document.body.removeChild(ta);
    return ok;
  }

  function showCopiedFeedback() {
    btnCopyKey.textContent = '已複製';
    if (copyTimer !== null) {
      clearTimeout(copyTimer);
    }
    copyTimer = setTimeout(() => {
      btnCopyKey.textContent = '複製';
      copyTimer = null;
    }, 2000);
  }

  btnToggleKey.addEventListener('click', () => {
    keyVisible = !keyVisible;
    renderApiKey();
  });

  btnCopyKey.addEventListener('click', async () => {
    const rawKey = apiKeyDisplay.dataset.key || '';
    if (!rawKey) return;
    let copied = false;
    if (navigator.clipboard && navigator.clipboard.writeText) {
      try {
        await navigator.clipboard.writeText(rawKey);
        copied = true;
      } catch (_) {
        copied = fallbackCopy(rawKey);
      }
    } else {
      copied = fallbackCopy(rawKey);
    }
    if (copied) {
      showCopiedFeedback();
    }
  });

  btnRefresh.addEventListener('click', () => {
    pollStatus();
  });

  function showRegenFeedback(text, isError, autoClearMs) {
    if (regenFeedbackTimer !== null) {
      clearTimeout(regenFeedbackTimer);
      regenFeedbackTimer = null;
    }
    if (!text) {
      keyRegenFeedback.textContent = '';
      keyRegenFeedback.className = 'key-regen-feedback hidden';
      return;
    }
    keyRegenFeedback.textContent = text;
    keyRegenFeedback.className = 'key-regen-feedback' + (isError ? ' is-error' : '');
    if (autoClearMs > 0) {
      regenFeedbackTimer = setTimeout(() => {
        keyRegenFeedback.textContent = '';
        keyRegenFeedback.className = 'key-regen-feedback hidden';
        regenFeedbackTimer = null;
      }, autoClearMs);
    }
  }

  function setRegenBusy(busy) {
    regenBusy = busy;
    btnRegenKey.disabled = busy;
    btnRegenOk.disabled = busy;
    btnRegenCancel.disabled = busy;
    if (btnRegenCert) btnRegenCert.disabled = busy;
    if (btnCertRegenOk) btnCertRegenOk.disabled = busy;
    if (btnCertRegenCancel) btnCertRegenCancel.disabled = busy;
  }

  function openRegenConfirm() {
    if (regenBusy) return;
    closeCertRegenConfirm();
    showRegenFeedback('', false, 0);
    keyRegenConfirm.classList.remove('hidden');
  }

  function closeRegenConfirm() {
    keyRegenConfirm.classList.add('hidden');
  }

  function openCertRegenConfirm() {
    if (regenBusy) return;
    closeRegenConfirm();
    showRegenFeedback('', false, 0);
    if (certRegenConfirm) certRegenConfirm.classList.remove('hidden');
  }

  function closeCertRegenConfirm() {
    if (certRegenConfirm) certRegenConfirm.classList.add('hidden');
  }

  async function executeRegenKey() {
    if (regenBusy) return;
    setRegenBusy(true);
    showRegenFeedback('正在重新產生 API Key…', false, 0);
    try {
      const res = await fetch('/api-key/regenerate', { method: 'POST' });
      const data = await res.json().catch(() => ({}));
      if (data.status === 'cancelled') {
        closeRegenConfirm();
        showRegenFeedback(data.message || '已取消', false, 5000);
        return;
      }
      if (!res.ok || data.status !== 'ok' || !data.apiKey) {
        showRegenFeedback(data.message || `重新產生失敗（HTTP ${res.status}）`, true, 6000);
        return;
      }
      apiKeyDisplay.dataset.key = data.apiKey;
      renderApiKey();
      qrImg.src = `/qr.png?t=${Date.now()}`;
      closeRegenConfirm();
      showRegenFeedback(data.message || '已重新產生，請用手機重新掃描 QR Code', false, 8000);
    } catch (err) {
      showRegenFeedback(`重新產生失敗（${err.message || err}）`, true, 6000);
    } finally {
      setRegenBusy(false);
    }
  }

  async function executeRegenCert() {
    if (regenBusy) return;
    setRegenBusy(true);
    showRegenFeedback('正在重新產生憑證…', false, 0);
    try {
      const res = await fetch('/cert/regenerate', { method: 'POST' });
      const data = await res.json().catch(() => ({}));
      if (data.status === 'cancelled') {
        closeCertRegenConfirm();
        showRegenFeedback(data.message || '已取消', false, 5000);
        return;
      }
      if (!res.ok || data.status !== 'ok' || !data.cert_sha256) {
        showRegenFeedback(data.message || `重新產生憑證失敗（HTTP ${res.status}）`, true, 6000);
        return;
      }
      if (certFpDisplay) {
        certFpDisplay.dataset.fp = data.cert_sha256;
        certFpDisplay.title = data.cert_sha256;
        certFpDisplay.textContent = data.certShort || data.cert_sha256;
      }
      qrImg.src = `/qr.png?t=${Date.now()}`;
      closeCertRegenConfirm();
      showRegenFeedback(data.message || '已重新產生憑證，請用手機重新掃描 QR Code', false, 8000);
    } catch (err) {
      showRegenFeedback(`重新產生憑證失敗（${err.message || err}）`, true, 6000);
    } finally {
      setRegenBusy(false);
    }
  }

  btnRegenKey.addEventListener('click', openRegenConfirm);
  btnRegenCancel.addEventListener('click', () => {
    closeRegenConfirm();
    showRegenFeedback('', false, 0);
  });
  btnRegenOk.addEventListener('click', executeRegenKey);

  if (btnRegenCert) {
    btnRegenCert.addEventListener('click', openCertRegenConfirm);
  }
  if (btnCertRegenCancel) {
    btnCertRegenCancel.addEventListener('click', () => {
      closeCertRegenConfirm();
      showRegenFeedback('', false, 0);
    });
  }
  if (btnCertRegenOk) {
    btnCertRegenOk.addEventListener('click', executeRegenCert);
  }

  window.applyPairingStatus = applyPairingStatus;
  window.renderDiagnosticsReport = renderDiagnostics;
  window.showDiagnosticsFeedback = showSummaryFeedback;

  renderApiKey();
  pollStatus();
  setInterval(pollStatus, 2000);

  try {
    const params = new URLSearchParams(window.location.search);
    if (params.get('regen') === '1') {
      openRegenConfirm();
      keyRegenConfirm.scrollIntoView({ behavior: 'smooth', block: 'center' });
    }
  } catch (_) {}

  fetchDiagnostics(false).then(() => {
    focusDiagnosticsIfHashed();
  });
})();
