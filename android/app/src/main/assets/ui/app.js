(function () {
  var HOLD_MS = 2000;
  var MAX_HISTORY = 60;

  var currentState = null;
  var settingsWasOpen = false;
  var lastStatus = null;

  var powerTouchActive = false;
  var miniHoldTimer = null;
  var miniHoldStart = 0;
  var miniTouchActive = false;

  // In-memory sparkline history (cleared whenever leaving ONLINE)
  var cpuHistory = [];
  var gpuHistory = [];
  var lastMetricsState = null;

  // Cached disk DOM nodes to avoid rebuilding DOM on every tick
  var cachedDiskKey = "";
  var cachedDiskNodes = [];

  // Main elements
  var mainView = document.getElementById("main-view");
  var settingsView = document.getElementById("settings-view");
  var hostTitle = document.getElementById("host-title");
  var powerStage = document.getElementById("power-stage");
  var monitorStage = document.getElementById("monitor-stage");
  var bottomBar = document.getElementById("bottom-bar");

  var powerBtn = document.getElementById("power-btn");
  var powerLabel = document.getElementById("power-label");
  var powerSub = document.getElementById("power-sub");
  var ringSpin = document.getElementById("ring-spin");
  var errorBanner = document.getElementById("error-banner");
  var unconfiguredBox = document.getElementById("unconfigured-box");
  var footerStatus = document.getElementById("footer-status");

  var btnMiniShutdown = document.getElementById("btn-mini-shutdown");
  var miniShutdownFill = document.getElementById("mini-shutdown-fill");

  // Monitor elements
  var monitorAlert = document.getElementById("monitor-alert");
  var cardCpu = document.getElementById("card-cpu");
  var cpuNameEl = document.getElementById("cpu-name");
  var cpuUsageEl = document.getElementById("cpu-usage");
  var canvasCpu = document.getElementById("chart-cpu");

  var cardGpu = document.getElementById("card-gpu");
  var gpuNameEl = document.getElementById("gpu-name");
  var gpuTempEl = document.getElementById("gpu-temp");
  var gpuUsageEl = document.getElementById("gpu-usage");
  var gpuChartWrap = document.getElementById("gpu-chart-wrap");
  var canvasGpu = document.getElementById("chart-gpu");
  var gpuVramRow = document.getElementById("gpu-vram-row");
  var gpuVramText = document.getElementById("gpu-vram-text");
  var gpuVramFill = document.getElementById("gpu-vram-fill");

  var cardMem = document.getElementById("card-mem");
  var memTextEl = document.getElementById("mem-text");
  var memFillEl = document.getElementById("mem-fill");

  var cardDisks = document.getElementById("card-disks");
  var disksListEl = document.getElementById("disks-list");

  var rowBottom = document.getElementById("row-bottom");
  var cardNet = document.getElementById("card-net");
  var netRxEl = document.getElementById("net-rx");
  var netTxEl = document.getElementById("net-tx");

  var cardUptime = document.getElementById("card-uptime");
  var uptimeTextEl = document.getElementById("uptime-text");
  var monitorIpEl = document.getElementById("monitor-ip");

  // Settings elements
  var diagIp = document.getElementById("diag-ip");
  var diagHealth = document.getElementById("diag-health");
  var inputName = document.getElementById("input-name");
  var inputMac = document.getElementById("input-mac");
  var inputApiKey = document.getElementById("input-apikey");
  var inputFixedIp = document.getElementById("input-fixed-ip");
  var inputBroadcast = document.getElementById("input-broadcast");
  var inputTimeout = document.getElementById("input-timeout");

  var hintMac = document.getElementById("hint-mac");
  var hintApiKey = document.getElementById("hint-apikey");
  var hintFixedIp = document.getElementById("hint-fixed-ip");
  var hintBroadcast = document.getElementById("hint-broadcast");
  var hintTimeout = document.getElementById("hint-timeout");
  var btnSave = document.getElementById("btn-save");

  var confirmModal = document.getElementById("confirm-modal");
  var modalMessage = document.getElementById("modal-message");

  function bridge() {
    return window.AndroidBridge || null;
  }

  function vibrate(ms) {
    var b = bridge();
    if (b && b.vibrate) {
      b.vibrate(ms);
    }
  }

  function isFiniteNum(v) {
    return typeof v === "number" && isFinite(v);
  }

  function clamp(v, min, max) {
    if (v < min) return min;
    if (v > max) return max;
    return v;
  }

  function formatPercent(v) {
    return clamp(v, 0, 100).toFixed(1) + "%";
  }

  function formatMbToGb(mb) {
    return (mb / 1024).toFixed(1);
  }

  function formatRate(kbps) {
    if (kbps >= 1024) {
      return (kbps / 1024).toFixed(2) + " MB/s";
    }
    return kbps.toFixed(1) + " KB/s";
  }

  function formatUptime(totalSec) {
    var sec = Math.max(0, Math.floor(totalSec));
    var days = Math.floor(sec / 86400);
    var hours = Math.floor((sec % 86400) / 3600);
    var mins = Math.floor((sec % 3600) / 60);
    if (days > 0) {
      return days + " 天 " + hours + " 小時";
    }
    if (hours > 0) {
      return hours + " 小時 " + mins + " 分";
    }
    return mins + " 分";
  }

  function isValidMac(input) {
    var trimmed = (input || "").trim();
    return /^([0-9A-Fa-f]{1,2}:){5}[0-9A-Fa-f]{1,2}$/.test(trimmed) ||
      /^([0-9A-Fa-f]{1,2}-){5}[0-9A-Fa-f]{1,2}$/.test(trimmed);
  }

  function normalizeMac(input) {
    if (!isValidMac(input)) return null;
    var trimmed = input.trim();
    var sep = trimmed.indexOf(":") >= 0 ? ":" : "-";
    var parts = trimmed.split(sep);
    var out = [];
    for (var i = 0; i < parts.length; i++) {
      var hex = parts[i].toUpperCase();
      out.push(hex.length === 1 ? "0" + hex : hex);
    }
    return out.join(":");
  }

  function isValidIpv4(input) {
    var trimmed = (input || "").trim();
    var parts = trimmed.split(".");
    if (parts.length !== 4) return false;
    for (var i = 0; i < 4; i++) {
      var p = parts[i];
      if (!/^\d{1,3}$/.test(p)) return false;
      if (p.length > 1 && p.charAt(0) === "0") return false;
      var num = parseInt(p, 10);
      if (num < 0 || num > 255) return false;
    }
    return true;
  }

  function openConfirmModal() {
    var name = currentState ? currentState.hostName : "主機";
    modalMessage.textContent = "確定要關閉「" + name + "」嗎？主機將在 10 秒後關機。";
    confirmModal.classList.remove("hidden");
  }

  function closeConfirmModal() {
    confirmModal.classList.add("hidden");
  }

  // Big power button (OFF state only)
  function handlePowerTapStart() {
    if (!currentState || currentState.status !== "OFF") return;
    powerBtn.classList.add("pressed");
  }

  function handlePowerTapEnd(cancelled) {
    powerBtn.classList.remove("pressed");
    if (cancelled || !currentState || currentState.status !== "OFF") return;
    vibrate(60);
    var b = bridge();
    if (b && b.onPowerClick) {
      b.onPowerClick();
    }
  }

  powerBtn.addEventListener("touchstart", function (e) {
    e.preventDefault();
    powerTouchActive = true;
    handlePowerTapStart();
  }, false);

  powerBtn.addEventListener("touchend", function (e) {
    e.preventDefault();
    handlePowerTapEnd(false);
    setTimeout(function () { powerTouchActive = false; }, 250);
  }, false);

  powerBtn.addEventListener("touchcancel", function () {
    handlePowerTapEnd(true);
    powerTouchActive = false;
  }, false);

  powerBtn.addEventListener("mousedown", function () {
    if (powerTouchActive) return;
    handlePowerTapStart();
  }, false);

  powerBtn.addEventListener("mouseup", function () {
    if (powerTouchActive) return;
    handlePowerTapEnd(false);
  }, false);

  powerBtn.addEventListener("mouseleave", function () {
    if (powerTouchActive) return;
    handlePowerTapEnd(true);
  }, false);

  // Compact 2-second hold shutdown button (ONLINE state)
  function cancelMiniHold() {
    if (miniHoldTimer !== null) {
      clearInterval(miniHoldTimer);
      miniHoldTimer = null;
    }
    miniShutdownFill.style.width = "0%";
  }

  function startMiniHold() {
    if (!currentState || currentState.status !== "ONLINE") return;
    cancelMiniHold();
    miniHoldStart = Date.now();
    miniHoldTimer = setInterval(function () {
      var elapsed = Date.now() - miniHoldStart;
      var pct = clamp(elapsed / HOLD_MS * 100, 0, 100);
      miniShutdownFill.style.width = pct.toFixed(1) + "%";
      if (elapsed >= HOLD_MS) {
        cancelMiniHold();
        vibrate(65);
        openConfirmModal();
      }
    }, 25);
  }

  btnMiniShutdown.addEventListener("touchstart", function (e) {
    e.preventDefault();
    miniTouchActive = true;
    startMiniHold();
  }, false);

  btnMiniShutdown.addEventListener("touchend", function (e) {
    e.preventDefault();
    cancelMiniHold();
    setTimeout(function () { miniTouchActive = false; }, 250);
  }, false);

  btnMiniShutdown.addEventListener("touchcancel", function () {
    cancelMiniHold();
    miniTouchActive = false;
  }, false);

  btnMiniShutdown.addEventListener("mousedown", function () {
    if (miniTouchActive) return;
    startMiniHold();
  }, false);

  btnMiniShutdown.addEventListener("mouseup", function () {
    if (miniTouchActive) return;
    cancelMiniHold();
  }, false);

  btnMiniShutdown.addEventListener("mouseleave", function () {
    if (miniTouchActive) return;
    cancelMiniHold();
  }, false);

  // Native Canvas 2D sparkline chart
  function drawSparkline(canvas, history, strokeColor, fillColor) {
    var rectW = canvas.clientWidth;
    var rectH = canvas.clientHeight;
    if (rectW <= 0 || rectH <= 0) return;

    var dpr = window.devicePixelRatio || 1;
    var targetW = Math.round(rectW * dpr);
    var targetH = Math.round(rectH * dpr);
    if (canvas.width !== targetW || canvas.height !== targetH) {
      canvas.width = targetW;
      canvas.height = targetH;
    }

    var ctx = canvas.getContext("2d");
    if (!ctx) return;

    ctx.save();
    ctx.scale(dpr, dpr);
    ctx.clearRect(0, 0, rectW, rectH);

    // Subtle 50% horizontal guide line
    ctx.strokeStyle = "#e6e4dc";
    ctx.lineWidth = 1;
    ctx.beginPath();
    var midY = Math.round(rectH * 0.5) + 0.5;
    ctx.moveTo(0, midY);
    ctx.lineTo(rectW, midY);
    ctx.stroke();

    if (history.length === 0) {
      ctx.restore();
      return;
    }

    var padTop = 4;
    var padBottom = 3;
    var plotH = Math.max(4, rectH - padTop - padBottom);
    var stepX = rectW / (MAX_HISTORY - 1);
    var startIndex = MAX_HISTORY - history.length;

    // Area fill
    ctx.beginPath();
    for (var i = 0; i < history.length; i++) {
      var x = (startIndex + i) * stepX;
      var val = clamp(history[i], 0, 100);
      var y = padTop + plotH * (1 - val / 100);
      if (i === 0) {
        ctx.moveTo(x, y);
      } else {
        ctx.lineTo(x, y);
      }
    }
    var lastX = (startIndex + history.length - 1) * stepX;
    var firstX = startIndex * stepX;
    ctx.lineTo(lastX, rectH);
    ctx.lineTo(firstX, rectH);
    ctx.closePath();
    ctx.fillStyle = fillColor;
    ctx.fill();

    // Line stroke
    ctx.beginPath();
    for (var j = 0; j < history.length; j++) {
      var lx = (startIndex + j) * stepX;
      var lv = clamp(history[j], 0, 100);
      var ly = padTop + plotH * (1 - lv / 100);
      if (j === 0) {
        ctx.moveTo(lx, ly);
      } else {
        ctx.lineTo(lx, ly);
      }
    }
    ctx.strokeStyle = strokeColor;
    ctx.lineWidth = 1.8;
    ctx.lineJoin = "round";
    ctx.stroke();

    ctx.restore();
  }

  function redrawCharts() {
    drawSparkline(canvasCpu, cpuHistory, "#2563a6", "rgba(37, 99, 166, 0.12)");
    drawSparkline(canvasGpu, gpuHistory, "#267347", "rgba(38, 115, 71, 0.12)");
  }

  window.addEventListener("resize", function () {
    if (currentState && currentState.status === "ONLINE" && !currentState.isSettingsOpen) {
      redrawCharts();
    }
  });

  function pushHistory(arr, value) {
    arr.push(clamp(value, 0, 100));
    if (arr.length > MAX_HISTORY) {
      arr.shift();
    }
  }

  function clearMetricsHistory() {
    cpuHistory = [];
    gpuHistory = [];
    lastMetricsState = null;
    redrawCharts();
  }

  function updateDisksDom(disks) {
    if (!disks || !disks.length) {
      cardDisks.classList.add("hidden");
      return;
    }

    var valid = [];
    for (var i = 0; i < disks.length; i++) {
      var d = disks[i];
      if (d && d.name && isFiniteNum(d.usedGB) && isFiniteNum(d.totalGB) && d.totalGB > 0) {
        valid.push(d);
      }
    }

    if (valid.length === 0) {
      cardDisks.classList.add("hidden");
      return;
    }

    cardDisks.classList.remove("hidden");

    var keyParts = [];
    for (var k = 0; k < valid.length; k++) {
      keyParts.push(valid[k].name);
    }
    var newKey = keyParts.join("|");

    if (newKey !== cachedDiskKey) {
      cachedDiskKey = newKey;
      cachedDiskNodes = [];
      disksListEl.innerHTML = "";
      for (var c = 0; c < valid.length; c++) {
        var item = document.createElement("div");
        item.className = "disk-item";

        var meta = document.createElement("div");
        meta.className = "bar-meta";

        var nameSpan = document.createElement("span");
        nameSpan.className = "bar-name mono";

        var valSpan = document.createElement("span");
        valSpan.className = "bar-val mono";

        meta.appendChild(nameSpan);
        meta.appendChild(valSpan);

        var track = document.createElement("div");
        track.className = "bar-track";

        var fill = document.createElement("div");
        fill.className = "bar-fill fill-slate";
        track.appendChild(fill);

        item.appendChild(meta);
        item.appendChild(track);
        disksListEl.appendChild(item);

        cachedDiskNodes.push({
          nameEl: nameSpan,
          valEl: valSpan,
          fillEl: fill
        });
      }
    }

    for (var u = 0; u < valid.length; u++) {
      var disk = valid[u];
      var node = cachedDiskNodes[u];
      var pct = clamp(disk.usedGB / disk.totalGB * 100, 0, 100);
      node.nameEl.textContent = disk.name;
      node.valEl.textContent = disk.usedGB.toFixed(1) + " / " + disk.totalGB.toFixed(1) + " GB (" + Math.round(pct) + "%)";
      node.fillEl.style.width = pct.toFixed(1) + "%";
    }
  }

  function updateMonitorAlert() {
    var stateErr = currentState && currentState.errorMessage ? currentState.errorMessage : null;
    if (stateErr) {
      monitorAlert.textContent = stateErr;
      monitorAlert.className = "monitor-alert alert-error";
      return;
    }

    if (lastMetricsState && lastMetricsState.state === "unauthorized") {
      monitorAlert.textContent = lastMetricsState.message || "API Key 錯誤";
      monitorAlert.className = "monitor-alert alert-error";
      return;
    }

    if (lastMetricsState && lastMetricsState.state === "unavailable") {
      monitorAlert.textContent = lastMetricsState.message || "暫無資料";
      monitorAlert.className = "monitor-alert";
      return;
    }

    monitorAlert.className = "monitor-alert hidden";
  }

  function renderMetrics(payload) {
    lastMetricsState = payload;
    updateMonitorAlert();

    if (!payload || payload.state !== "ok" || !payload.data) {
      return;
    }

    var d = payload.data;

    // CPU
    var hasCpu = d.cpu && (isFiniteNum(d.cpu.usage) || d.cpu.name);
    if (hasCpu) {
      cardCpu.classList.remove("hidden");
      cpuNameEl.textContent = d.cpu.name || "";
      if (isFiniteNum(d.cpu.usage)) {
        cpuUsageEl.textContent = formatPercent(d.cpu.usage);
        pushHistory(cpuHistory, d.cpu.usage);
      } else {
        cpuUsageEl.textContent = "--";
      }
    } else {
      cardCpu.classList.add("hidden");
    }

    // GPU
    var g = d.gpu;
    var hasGpuUsage = g && isFiniteNum(g.usage);
    var hasGpuVram = g && isFiniteNum(g.vramUsedMB) && isFiniteNum(g.vramTotalMB) && g.vramTotalMB > 0;
    var hasGpuTemp = g && isFiniteNum(g.tempC);
    var hasGpu = g && (g.name || hasGpuUsage || hasGpuVram || hasGpuTemp);

    if (hasGpu) {
      cardGpu.classList.remove("hidden");
      gpuNameEl.textContent = g.name || "";

      if (hasGpuTemp) {
        gpuTempEl.textContent = Math.round(g.tempC) + "°C";
        gpuTempEl.classList.remove("hidden");
      } else {
        gpuTempEl.classList.add("hidden");
      }

      if (hasGpuUsage) {
        gpuUsageEl.textContent = formatPercent(g.usage);
        gpuChartWrap.classList.remove("hidden");
        pushHistory(gpuHistory, g.usage);
      } else {
        gpuUsageEl.textContent = "";
        gpuChartWrap.classList.add("hidden");
      }

      if (hasGpuVram) {
        var vramPct = clamp(g.vramUsedMB / g.vramTotalMB * 100, 0, 100);
        gpuVramRow.classList.remove("hidden");
        gpuVramText.textContent = formatMbToGb(g.vramUsedMB) + " / " + formatMbToGb(g.vramTotalMB) + " GB (" + Math.round(vramPct) + "%)";
        gpuVramFill.style.width = vramPct.toFixed(1) + "%";
      } else {
        gpuVramRow.classList.add("hidden");
      }
    } else {
      cardGpu.classList.add("hidden");
    }

    // Memory
    if (d.mem && isFiniteNum(d.mem.usedMB) && isFiniteNum(d.mem.totalMB) && d.mem.totalMB > 0) {
      var memPct = clamp(d.mem.usedMB / d.mem.totalMB * 100, 0, 100);
      cardMem.classList.remove("hidden");
      memTextEl.textContent = formatMbToGb(d.mem.usedMB) + " / " + formatMbToGb(d.mem.totalMB) + " GB (" + Math.round(memPct) + "%)";
      memFillEl.style.width = memPct.toFixed(1) + "%";
    } else {
      cardMem.classList.add("hidden");
    }

    // Disks
    updateDisksDom(d.disks);

    // Network
    var hasNet = d.net && isFiniteNum(d.net.rxKBps) && isFiniteNum(d.net.txKBps);
    if (hasNet) {
      cardNet.classList.remove("hidden");
      netRxEl.textContent = formatRate(Math.max(0, d.net.rxKBps));
      netTxEl.textContent = formatRate(Math.max(0, d.net.txKBps));
    } else {
      cardNet.classList.add("hidden");
    }

    // Uptime
    var hasUptime = isFiniteNum(d.uptimeSec);
    if (hasUptime) {
      cardUptime.classList.remove("hidden");
      uptimeTextEl.textContent = formatUptime(d.uptimeSec);
    } else {
      cardUptime.classList.add("hidden");
    }

    if (!hasNet && !hasUptime) {
      rowBottom.classList.add("hidden");
    } else {
      rowBottom.classList.remove("hidden");
    }

    redrawCharts();
  }

  // Settings navigation
  document.getElementById("btn-open-settings").addEventListener("click", function () {
    var b = bridge();
    if (b && b.onOpenSettings) b.onOpenSettings();
  });

  document.getElementById("btn-go-settings").addEventListener("click", function () {
    var b = bridge();
    if (b && b.onOpenSettings) b.onOpenSettings();
  });

  document.getElementById("btn-back").addEventListener("click", function () {
    var b = bridge();
    if (b && b.onCloseSettings) b.onCloseSettings();
  });

  document.getElementById("btn-cancel").addEventListener("click", function () {
    var b = bridge();
    if (b && b.onCloseSettings) b.onCloseSettings();
  });

  document.getElementById("btn-refresh-broadcast").addEventListener("click", function () {
    var b = bridge();
    if (b && b.onRefreshBroadcast) b.onRefreshBroadcast();
  });

  document.getElementById("btn-scan-qr").addEventListener("click", function () {
    var b = bridge();
    if (b && b.onScanQrCode) b.onScanQrCode();
  });

  document.getElementById("btn-modal-cancel").addEventListener("click", function () {
    closeConfirmModal();
  });

  document.getElementById("btn-modal-confirm").addEventListener("click", function () {
    closeConfirmModal();
    var b = bridge();
    if (b && b.onConfirmShutdown) b.onConfirmShutdown();
  });

  function validateForm() {
    var macRaw = inputMac.value.trim();
    var macOk = isValidMac(macRaw);
    if (!macRaw) {
      inputMac.classList.remove("invalid");
      hintMac.textContent = "請輸入 MAC 位址（例如 AA:BB:CC:DD:EE:FF）";
      hintMac.className = "field-hint";
    } else if (!macOk) {
      inputMac.classList.add("invalid");
      hintMac.textContent = "MAC 格式錯誤，需為 6 組 16 進位並以 : 或 - 分隔";
      hintMac.className = "field-hint error";
    } else {
      inputMac.classList.remove("invalid");
      hintMac.textContent = "正規化結果：" + normalizeMac(macRaw);
      hintMac.className = "field-hint ok";
    }

    var fixedIpRaw = inputFixedIp.value.trim();
    var fixedIpOk = fixedIpRaw === "" || isValidIpv4(fixedIpRaw);
    if (!fixedIpOk) {
      inputFixedIp.classList.add("invalid");
      hintFixedIp.textContent = "請輸入有效的 IPv4 位址，或留空改由 ARP 解析";
      hintFixedIp.className = "field-hint error";
    } else {
      inputFixedIp.classList.remove("invalid");
      hintFixedIp.textContent = "填寫後直接連線此 IP，不做 ARP 掃描";
      hintFixedIp.className = "field-hint";
    }

    var bcRaw = inputBroadcast.value.trim();
    var bcOk = bcRaw === "" || isValidIpv4(bcRaw);
    var autoBc = (currentState && currentState.detectedBroadcast)
      ? currentState.detectedBroadcast
      : "尚未偵測（預設 255.255.255.255）";
    if (!bcOk) {
      inputBroadcast.classList.add("invalid");
      hintBroadcast.textContent = "請輸入有效的 IPv4 廣播位址，或留空自動推算";
      hintBroadcast.className = "field-hint error";
    } else {
      inputBroadcast.classList.remove("invalid");
      hintBroadcast.textContent = "目前自動推算：" + autoBc;
      hintBroadcast.className = "field-hint";
    }

    var timeoutNum = parseInt(inputTimeout.value.trim(), 10);
    var timeoutOk = !isNaN(timeoutNum) && timeoutNum >= 10 && timeoutNum <= 600;
    if (!timeoutOk) {
      inputTimeout.classList.add("invalid");
      hintTimeout.textContent = "請輸入 10 到 600 之間的秒數";
      hintTimeout.className = "field-hint error";
    } else {
      inputTimeout.classList.remove("invalid");
      hintTimeout.textContent = "預設 120 秒";
      hintTimeout.className = "field-hint";
    }

    btnSave.disabled = !(macOk && fixedIpOk && bcOk && timeoutOk);
  }

  inputMac.addEventListener("input", validateForm);
  inputFixedIp.addEventListener("input", validateForm);
  inputBroadcast.addEventListener("input", validateForm);
  inputTimeout.addEventListener("input", validateForm);

  btnSave.addEventListener("click", function () {
    validateForm();
    if (btnSave.disabled) return;
    var payload = {
      name: inputName.value.trim(),
      mac: inputMac.value.trim(),
      fixedIp: inputFixedIp.value.trim(),
      broadcastOverride: inputBroadcast.value.trim(),
      apiKey: inputApiKey.value.trim(),
      bootTimeoutSec: parseInt(inputTimeout.value.trim(), 10)
    };
    var b = bridge();
    if (b && b.onSaveSettings) {
      b.onSaveSettings(JSON.stringify(payload));
    }
  });

  function populateSettingsForm(state) {
    inputName.value = state.hostName || "";
    inputMac.value = state.mac || "";
    inputApiKey.value = state.apiKey || "";
    inputFixedIp.value = state.fixedIp || "";
    inputBroadcast.value = state.broadcastOverride || "";
    inputTimeout.value = String(state.bootTimeoutSec || 120);
    hintApiKey.textContent = "送出請求時帶入 X-API-Key Header";
    hintApiKey.className = "field-hint";
    validateForm();
  }

  window.renderAppState = function (state) {
    if (lastStatus === "ONLINE" && state.status !== "ONLINE") {
      clearMetricsHistory();
    }
    lastStatus = state.status;
    currentState = state;

    diagIp.textContent = state.resolvedIpDisplay || "尚未解析";
    diagHealth.textContent = state.lastHealthResultText || "尚未探測";

    if (state.isSettingsOpen) {
      mainView.classList.add("hidden");
      settingsView.classList.remove("hidden");
      closeConfirmModal();
      cancelMiniHold();
      if (!settingsWasOpen) {
        populateSettingsForm(state);
      } else {
        validateForm();
      }
      settingsWasOpen = true;
      return;
    }

    settingsWasOpen = false;
    settingsView.classList.add("hidden");
    mainView.classList.remove("hidden");

    hostTitle.textContent = state.hostName || "Windows 主機";

    if (state.status === "ONLINE") {
      powerStage.classList.add("hidden");
      bottomBar.classList.add("hidden");
      monitorStage.classList.remove("hidden");
      btnMiniShutdown.classList.remove("hidden");
      monitorIpEl.textContent = state.resolvedIp || "";
      updateMonitorAlert();
      redrawCharts();
      return;
    }

    // Non-ONLINE states: show centered single big power button
    closeConfirmModal();
    cancelMiniHold();
    monitorStage.classList.add("hidden");
    btnMiniShutdown.classList.add("hidden");
    powerStage.classList.remove("hidden");
    bottomBar.classList.remove("hidden");

    powerBtn.className = "power-btn";
    ringSpin.className = "ring-spin";

    if (state.status === "OFF") {
      powerBtn.classList.add(state.isHostConfigured ? "state-off" : "state-unconfigured");
      powerLabel.textContent = "開機";
      powerSub.textContent = "";
    } else if (state.status === "BOOTING") {
      powerBtn.classList.add("state-booting");
      ringSpin.classList.add("active-booting");
      powerLabel.textContent = "開機中…";
      powerSub.textContent = state.transitionElapsedSec + " 秒";
    } else if (state.status === "SHUTTING_DOWN") {
      powerBtn.classList.add("state-shutting-down");
      ringSpin.classList.add("active-shutdown");
      powerLabel.textContent = "關機中…";
      powerSub.textContent = state.transitionElapsedSec + " 秒";
    }

    if (state.errorMessage) {
      errorBanner.textContent = state.errorMessage;
      errorBanner.classList.remove("hidden");
      unconfiguredBox.classList.add("hidden");
    } else if (!state.isHostConfigured) {
      errorBanner.classList.add("hidden");
      unconfiguredBox.classList.remove("hidden");
    } else {
      errorBanner.classList.add("hidden");
      unconfiguredBox.classList.add("hidden");
    }

    footerStatus.textContent = "";
  };

  window.onMetrics = function (payload) {
    renderMetrics(payload);
  };

  window.onQrScanned = function (data) {
    if (!data || !data.apiKey) {
      hintApiKey.textContent = "QR Code 無法解析為有效 API Key";
      hintApiKey.className = "field-hint error";
      return;
    }

    inputApiKey.value = data.apiKey;
    var filled = ["API Key"];

    if (data.mac && isValidMac(data.mac)) {
      inputMac.value = normalizeMac(data.mac);
      filled.push("MAC");
    }
    if (data.hostname && (!inputName.value.trim() || inputName.value.trim() === "Windows 主機")) {
      inputName.value = data.hostname;
      filled.push("主機名稱");
    }

    hintApiKey.textContent = "已掃描填入：" + filled.join("、") + "（請記得按儲存）";
    hintApiKey.className = "field-hint ok";
    validateForm();
  };

  window.onQrScanError = function (msg) {
    hintApiKey.textContent = msg || "QR Code 格式不正確";
    hintApiKey.className = "field-hint error";
  };

  var b = bridge();
  if (b && b.onUiReady) {
    b.onUiReady();
  }
})();
