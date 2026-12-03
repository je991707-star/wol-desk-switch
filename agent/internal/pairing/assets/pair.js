(() => {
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

  let keyVisible = false;
  let copyTimer = null;
  let lastRunningState = null;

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

  renderApiKey();
  pollStatus();
  setInterval(pollStatus, 2000);
})();
