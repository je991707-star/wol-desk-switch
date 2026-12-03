(() => {
  const firstFailBanner = document.getElementById('first-fail-banner');
  const firstBannerText = document.getElementById('first-banner-text');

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

  const phoneConnected = document.getElementById('phone-connected');
  const phoneEmpty = document.getElementById('phone-empty');
  const phoneLastSeen = document.getElementById('phone-last-seen');
  const phoneIp = document.getElementById('phone-ip');

  const diagSection = document.getElementById('diagnostics');
  const diagSummary = document.getElementById('diag-summary');
  const diagAdapter = document.getElementById('diag-adapter');
  const diagFeedback = document.getElementById('diag-feedback');
  const diagConfirm = document.getElementById('diag-confirm');
  const diagConfirmMsg = document.getElementById('diag-confirm-msg');
  const btnConfirmCancel = document.getElementById('btn-confirm-cancel');
  const btnConfirmOk = document.getElementById('btn-confirm-ok');
  const diagList = document.getElementById('diag-list');
  const btnDiagRecheck = document.getElementById('btn-diag-recheck');
  const btnDiagFixAll = document.getElementById('btn-diag-fix-all');

  const isFirstInstall = new URLSearchParams(window.location.search).get('first') === '1';

  let keyVisible = false;
  let copyTimer = null;
  let lastRunningState = null;

  let currentReport = null;
  let diagBusy = false;
  let pendingFixId = null;
  const expandedIds = new Set();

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
    statusLabel.replaceChildren();

    const s1 = document.createElement('span');
    s1.textContent = '狀態';
    const s2 = document.createElement('span');
    s2.textContent = isRunning ? '執行中' : '錯誤';
    const s3 = document.createElement('span');
    s3.textContent = isRunning ? `port ${port}` : (errText || `port ${port} 無法啟動`);

    statusLabel.appendChild(s1);
    statusLabel.appendChild(s2);
    statusLabel.appendChild(s3);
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
      phoneLastSeen.textContent = formatRelativeTime(status.lastPhoneSeen);
      phoneIp.textContent = status.lastPhoneIp || '—';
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

  /* ==================== WOL 檢查 ==================== */

  function ledClassForStatus(status) {
    if (status === 'ok') return 'led-online';
    if (status === 'fail') return 'led-offline';
    return 'led-muted';
  }

  function setDiagFeedback(text, kind) {
    if (!text) {
      diagFeedback.textContent = '';
      diagFeedback.className = 'diag-feedback hidden';
      return;
    }
    diagFeedback.textContent = text;
    diagFeedback.className = 'diag-feedback' + (kind ? ` is-${kind}` : '');
  }

  function hideConfirm() {
    pendingFixId = null;
    diagConfirm.classList.add('hidden');
  }

  function setDiagControlsBusy(busy) {
    diagBusy = busy;
    btnDiagRecheck.disabled = busy;
    btnDiagFixAll.disabled = busy;
    const fixBtns = diagList.querySelectorAll('.diag-fix-btn');
    for (const btn of fixBtns) {
      btn.disabled = busy;
    }
  }

  function createChevronSvg() {
    const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    svg.setAttribute('class', 'diag-chevron');
    svg.setAttribute('viewBox', '0 0 16 16');
    svg.setAttribute('fill', 'none');
    svg.setAttribute('stroke', 'currentColor');
    svg.setAttribute('stroke-width', '1.5');
    svg.setAttribute('stroke-linecap', 'round');
    svg.setAttribute('stroke-linejoin', 'round');
    svg.setAttribute('aria-hidden', 'true');
    const path = document.createElementNS('http://www.w3.org/2000/svg', 'path');
    path.setAttribute('d', 'M4 6l4 4 4-4');
    svg.appendChild(path);
    return svg;
  }

  function updateFirstBanner(report) {
    if (!isFirstInstall || !report || !report.supported || !report.failCount) {
      firstFailBanner.classList.add('hidden');
      return;
    }
    firstBannerText.textContent = `有 ${report.failCount} 項設定可能讓 WOL 無法運作`;
    firstFailBanner.classList.remove('hidden');
  }

  function renderDiagnostics(report) {
    currentReport = report;
    hideConfirm();
    updateFirstBanner(report);

    if (!report || !report.supported) {
      diagSummary.textContent = '不支援';
      diagSummary.className = 'diag-summary';
      diagAdapter.classList.add('hidden');
      btnDiagFixAll.classList.add('hidden');
      diagList.replaceChildren();
      const ph = document.createElement('div');
      ph.className = 'diag-placeholder';
      ph.textContent = (report && report.message) || '此平台不支援 Windows WOL 檢查。';
      diagList.appendChild(ph);
      return;
    }

    const items = Array.isArray(report.items) ? report.items : [];
    const failCount = Number(report.failCount || 0);
    const fixableFails = items.filter((it) => it.status === 'fail' && it.fixable);

    if (failCount > 0) {
      diagSummary.textContent = `${failCount} 項需要調整`;
      diagSummary.className = 'diag-summary tabular has-fail';
    } else {
      diagSummary.textContent = '檢查通過';
      diagSummary.className = 'diag-summary tabular';
    }

    if (report.adapterName) {
      const macPart = report.adapterMac ? `（${report.adapterMac}）` : '';
      diagAdapter.textContent = `檢查網卡：${report.adapterName}${macPart}`;
      diagAdapter.classList.remove('hidden');
    } else {
      diagAdapter.classList.add('hidden');
    }

    if (fixableFails.length > 0) {
      btnDiagFixAll.classList.remove('hidden');
    } else {
      btnDiagFixAll.classList.add('hidden');
    }

    diagList.replaceChildren();
    for (const item of items) {
      const row = document.createElement('div');
      row.className = 'diag-item' + (expandedIds.has(item.id) ? ' is-expanded' : '');
      row.dataset.id = item.id;

      const main = document.createElement('div');
      main.className = 'diag-row-main';
      main.setAttribute('role', 'button');
      main.setAttribute('tabindex', '0');
      main.setAttribute('aria-expanded', expandedIds.has(item.id) ? 'true' : 'false');

      const left = document.createElement('div');
      left.className = 'diag-left';

      const led = document.createElement('span');
      led.className = `status-led ${ledClassForStatus(item.status)}`;
      led.setAttribute('aria-hidden', 'true');

      const title = document.createElement('span');
      title.className = 'diag-item-title';
      title.textContent = item.title;

      left.appendChild(led);
      left.appendChild(title);

      const right = document.createElement('div');
      right.className = 'diag-right';

      const cur = document.createElement('span');
      cur.className = 'diag-current tabular' + (item.status === 'fail' ? ' is-fail' : '');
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

      right.appendChild(createChevronSvg());

      main.appendChild(left);
      main.appendChild(right);

      const toggleRow = () => {
        const nowExpanded = row.classList.toggle('is-expanded');
        if (nowExpanded) {
          expandedIds.add(item.id);
        } else {
          expandedIds.delete(item.id);
        }
        main.setAttribute('aria-expanded', nowExpanded ? 'true' : 'false');
      };

      main.addEventListener('click', toggleRow);
      main.addEventListener('keydown', (ev) => {
        if (ev.key === 'Enter' || ev.key === ' ') {
          ev.preventDefault();
          toggleRow();
        }
      });

      const detail = document.createElement('div');
      detail.className = 'diag-detail';

      const meta = document.createElement('div');
      meta.className = 'diag-detail-meta tabular';

      const curSpan = document.createElement('span');
      curSpan.append('目前：');
      const curStrong = document.createElement('strong');
      curStrong.textContent = item.current || '—';
      curSpan.appendChild(curStrong);

      const recSpan = document.createElement('span');
      recSpan.append('建議：');
      const recStrong = document.createElement('strong');
      recStrong.textContent = item.recommended || '—';
      recSpan.appendChild(recStrong);

      meta.appendChild(curSpan);
      meta.appendChild(recSpan);

      const desc = document.createElement('p');
      desc.className = 'diag-detail-text';
      desc.textContent = item.detail || '';

      detail.appendChild(meta);
      detail.appendChild(desc);

      row.appendChild(main);
      row.appendChild(detail);
      diagList.appendChild(row);
    }
  }

  async function fetchDiagnostics(showLoadingText) {
    if (diagBusy) return;
    setDiagControlsBusy(true);
    if (showLoadingText) {
      setDiagFeedback('正在重新檢查…', '');
    }
    try {
      const res = await fetch('/diagnostics', { cache: 'no-store' });
      if (!res.ok) {
        throw new Error(`HTTP ${res.status}`);
      }
      const rep = await res.json();
      renderDiagnostics(rep);
      setDiagFeedback('', '');
    } catch (err) {
      diagSummary.textContent = '檢查失敗';
      diagSummary.className = 'diag-summary has-fail';
      setDiagFeedback(`無法取得 WOL 檢查結果：${err.message || err}`, 'error');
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
    hideConfirm();
    setDiagControlsBusy(true);
    setDiagFeedback('正在要求系統管理員權限並執行修正…', '');
    try {
      const res = await fetch('/diagnostics/fix', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ id })
      });
      const data = await res.json().catch(() => ({}));
      if (data.status === 'cancelled') {
        setDiagFeedback(data.message || '已取消', '');
        return;
      }
      if (data.report) {
        renderDiagnostics(data.report);
      }
      if (!res.ok || data.status === 'error') {
        setDiagFeedback(data.message || `修正失敗（HTTP ${res.status}）`, 'error');
        return;
      }
      setDiagFeedback(data.message || '修正完成', 'ok');
    } catch (err) {
      setDiagFeedback(`修正請求失敗：${err.message || err}`, 'error');
    } finally {
      setDiagControlsBusy(false);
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
    setDiagFeedback('已取消', '');
  });

  btnConfirmOk.addEventListener('click', () => {
    if (pendingFixId) {
      executeFix(pendingFixId);
    }
  });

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

  window.applyPairingStatus = applyPairingStatus;
  window.renderDiagnosticsReport = renderDiagnostics;

  renderApiKey();
  pollStatus();
  setInterval(pollStatus, 2000);

  fetchDiagnostics(false).then(() => {
    if (window.location.hash === '#diagnostics' && diagSection) {
      diagSection.scrollIntoView({ behavior: 'smooth', block: 'start' });
    }
  });
})();
