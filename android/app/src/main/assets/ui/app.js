(function () {
  var HOLD_MS = 2000;
  var ERROR_FADE_MS = 5000;
  var BOOT_RING_CIRCUMFERENCE = 678.58;

  var currentState = null;
  var settingsWasOpen = false;

  var powerTouchActive = false;
  var holdTimer = null;
  var holdStart = 0;
  var activeHoldBtn = null;
  var activeHoldFill = null;
  var holdTouchActive = false;

  var lastErrorDisplayed = null;
  var lastStateError = null;
  var lastMetricsAuthError = false;
  var errorFadeTimer = null;
  var errorHideTimer = null;

  var lastCpuSegCount = -1;
  var lastGpuSegCount = -1;
  var cachedDiskKey = "";
  var cachedDiskNodes = [];
  var hasMetricsData = false;

  // Views & header
  var mainView = document.getElementById("main-view");
  var settingsView = document.getElementById("settings-view");
  var hostTitle = document.getElementById("host-title");
  var hostIp = document.getElementById("host-ip");

  var statusFooter = document.getElementById("status-footer");
  var statusLedLand = document.getElementById("status-led-land");
  var statusLineLand = document.getElementById("status-line-land");
  var statusLed = document.getElementById("status-led");
  var statusLine = document.getElementById("status-line");
  var errorLine = document.getElementById("error-line");

  // Power stage
  var powerStage = document.getElementById("power-stage");
  var bootRing = document.getElementById("boot-ring");
  var bootMaskArc = document.getElementById("boot-mask-arc");
  var powerBtn = document.getElementById("power-btn");
  var powerLabel = document.getElementById("power-label");
  var powerCaption = document.getElementById("power-caption");

  // Monitor stage
  var monitorStage = document.getElementById("monitor-stage");
  var blockCpu = document.getElementById("block-cpu");
  var cpuVal = document.getElementById("cpu-val");
  var cpuName = document.getElementById("cpu-name");
  var cpuNameLand = document.getElementById("cpu-name-land");
  var cpuSegs = document.getElementById("cpu-segs").getElementsByTagName("span");

  var blockGpu = document.getElementById("block-gpu");
  var gpuVal = document.getElementById("gpu-val");
  var gpuName = document.getElementById("gpu-name");
  var gpuNameLand = document.getElementById("gpu-name-land");
  var gpuSegs = document.getElementById("gpu-segs").getElementsByTagName("span");

  var rowMem = document.getElementById("row-mem");
  var valMem = document.getElementById("val-mem");
  var rowVram = document.getElementById("row-vram");
  var valVram = document.getElementById("val-vram");
  var rowDisks = document.getElementById("row-disks");
  var disksList = document.getElementById("disks-list");
  var rowNet = document.getElementById("row-net");
  var valNet = document.getElementById("val-net");
  var rowUptime = document.getElementById("row-uptime");
  var valUptime = document.getElementById("val-uptime");
  var metricsEmptyHint = document.getElementById("metrics-empty-hint");

  var holdBtnPort = document.getElementById("hold-shutdown-port");
  var holdFillPort = document.getElementById("hold-fill-port");
  var holdLabelPort = document.getElementById("hold-label-port");
  var holdBtnLand = document.getElementById("hold-shutdown-land");
  var holdFillLand = document.getElementById("hold-fill-land");
  var holdLabelLand = document.getElementById("hold-label-land");

  // Bottom sheet confirmation
  var sheetMask = document.getElementById("shutdown-sheet-mask");

  // Settings elements
  var btnSave = document.getElementById("btn-save");
  var inputName = document.getElementById("input-name");
  var inputMac = document.getElementById("input-mac");
  var inputFixedIp = document.getElementById("input-fixed-ip");
  var inputBroadcast = document.getElementById("input-broadcast");
  var inputApiKey = document.getElementById("input-apikey");
  var apikeyPill = document.getElementById("apikey-pill");
  var apikeyMasked = document.getElementById("apikey-masked");
  var apikeyDots = document.getElementById("apikey-dots");
  var apikeyTail = document.getElementById("apikey-tail");
  var btnToggleApiKey = document.getElementById("btn-toggle-apikey");
  var iconEyeOpen = document.getElementById("icon-eye-open");
  var iconEyeOff = document.getElementById("icon-eye-off");
  var btnCopyApiKey = document.getElementById("btn-copy-apikey");
  var iconCopy = document.getElementById("icon-copy");
  var iconCopied = document.getElementById("icon-copied");
  var inputTimeout = document.getElementById("input-timeout");

  var apiKeyVisible = false;
  var apiKeyEditing = false;
  var copyResetTimer = null;

  var errMac = document.getElementById("err-mac");
  var errFixedIp = document.getElementById("err-fixed-ip");
  var errBroadcast = document.getElementById("err-broadcast");
  var errTimeout = document.getElementById("err-timeout");
  var qrFeedback = document.getElementById("qr-feedback");

  var advSection = document.getElementById("adv-section");
  var btnToggleAdv = document.getElementById("btn-toggle-adv");
  var diagList = document.getElementById("diag-list");
  var diagIp = document.getElementById("diag-ip");
  var diagPing = document.getElementById("diag-ping");
  var diagHealth = document.getElementById("diag-health");

  var advancedExpanded = false;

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

  function pad2(n) {
    return n < 10 ? "0" + n : String(n);
  }

  function formatMmSs(totalSec) {
    var s = Math.max(0, Math.floor(totalSec));
    var mm = Math.floor(s / 60);
    var ss = s % 60;
    return pad2(mm) + ":" + pad2(ss);
  }

  function formatMbToGb(mb) {
    return (mb / 1024).toFixed(1);
  }

  function formatRate(kbps) {
    if (kbps >= 1024) {
      return (kbps / 1024).toFixed(1) + " MB/s";
    }
    return Math.round(kbps) + " KB/s";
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

  function formatErrorText(raw) {
    if (!raw) return "";
    if (raw === "開機失敗") return "開機失敗　再按一次";
    return raw;
  }

  function showTransientError(msg) {
    var text = formatErrorText(msg);
    if (!text) return;
    if (text === lastErrorDisplayed && errorLine.className.indexOf("visible") >= 0) {
      return;
    }
    lastErrorDisplayed = text;
    if (errorFadeTimer !== null) {
      clearTimeout(errorFadeTimer);
      errorFadeTimer = null;
    }
    if (errorHideTimer !== null) {
      clearTimeout(errorHideTimer);
      errorHideTimer = null;
    }
    errorLine.textContent = text;
    errorLine.className = "error-line visible";
    errorFadeTimer = setTimeout(function () {
      errorLine.className = "error-line";
      errorFadeTimer = null;
      errorHideTimer = setTimeout(function () {
        errorLine.className = "error-line hidden";
        errorHideTimer = null;
      }, 360);
    }, ERROR_FADE_MS);
  }

  function clearErrorLine() {
    if (errorFadeTimer !== null) {
      clearTimeout(errorFadeTimer);
      errorFadeTimer = null;
    }
    if (errorHideTimer !== null) {
      clearTimeout(errorHideTimer);
      errorHideTimer = null;
    }
    lastErrorDisplayed = null;
    errorLine.className = "error-line hidden";
    errorLine.textContent = "";
  }

  function updateSegments(segNodes, pct, prevCount) {
    var active = Math.round(clamp(pct, 0, 100) / 5);
    if (active === prevCount) {
      return prevCount;
    }
    for (var i = 0; i < segNodes.length; i++) {
      segNodes[i].className = i < active ? "seg on" : "seg";
    }
    return active;
  }

  function setStatusLed(ledClass, text) {
    statusLed.className = "status-led " + ledClass;
    statusLine.textContent = text;
    statusLedLand.className = "status-led " + ledClass;
    statusLineLand.textContent = text;
  }

  function openShutdownSheet() {
    sheetMask.classList.remove("hidden");
  }

  function closeShutdownSheet() {
    sheetMask.classList.add("hidden");
  }

  // ==================== OFF 圓形開機鍵 ====================
  function onPowerTouchStart() {
    if (!currentState || currentState.status !== "OFF") return;
    powerBtn.classList.add("pressed");
  }

  function onPowerTouchEnd(cancelled) {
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
    onPowerTouchStart();
  }, false);

  powerBtn.addEventListener("touchend", function (e) {
    e.preventDefault();
    onPowerTouchEnd(false);
    setTimeout(function () { powerTouchActive = false; }, 250);
  }, false);

  powerBtn.addEventListener("touchcancel", function () {
    onPowerTouchEnd(true);
    powerTouchActive = false;
  }, false);

  powerBtn.addEventListener("mousedown", function () {
    if (powerTouchActive) return;
    onPowerTouchStart();
  }, false);

  powerBtn.addEventListener("mouseup", function () {
    if (powerTouchActive) return;
    onPowerTouchEnd(false);
  }, false);

  powerBtn.addEventListener("mouseleave", function () {
    if (powerTouchActive) return;
    onPowerTouchEnd(true);
  }, false);

  // ==================== ONLINE 長按 2 秒關機 ====================
  function cancelHoldShutdown() {
    if (holdTimer !== null) {
      clearInterval(holdTimer);
      holdTimer = null;
    }
    if (activeHoldFill) {
      activeHoldFill.style.width = "0%";
    }
    if (activeHoldBtn) {
      activeHoldBtn.classList.remove("holding");
    }
    activeHoldBtn = null;
    activeHoldFill = null;
  }

  function startHoldShutdown(btn, fill) {
    if (!currentState || currentState.status !== "ONLINE" || btn.disabled) return;
    cancelHoldShutdown();
    activeHoldBtn = btn;
    activeHoldFill = fill;
    holdStart = Date.now();
    btn.classList.add("holding");

    holdTimer = setInterval(function () {
      var elapsed = Date.now() - holdStart;
      var pct = clamp(elapsed / HOLD_MS * 100, 0, 100);
      fill.style.width = pct.toFixed(1) + "%";
      if (elapsed >= HOLD_MS) {
        cancelHoldShutdown();
        vibrate(65);
        openShutdownSheet();
      }
    }, 25);
  }

  function bindHoldButton(btn, fill) {
    btn.addEventListener("touchstart", function (e) {
      e.preventDefault();
      holdTouchActive = true;
      startHoldShutdown(btn, fill);
    }, false);

    btn.addEventListener("touchend", function (e) {
      e.preventDefault();
      cancelHoldShutdown();
      setTimeout(function () { holdTouchActive = false; }, 250);
    }, false);

    btn.addEventListener("touchcancel", function () {
      cancelHoldShutdown();
      holdTouchActive = false;
    }, false);

    btn.addEventListener("mousedown", function () {
      if (holdTouchActive) return;
      startHoldShutdown(btn, fill);
    }, false);

    btn.addEventListener("mouseup", function () {
      if (holdTouchActive) return;
      cancelHoldShutdown();
    }, false);

    btn.addEventListener("mouseleave", function () {
      if (holdTouchActive) return;
      cancelHoldShutdown();
    }, false);
  }

  bindHoldButton(holdBtnPort, holdFillPort);
  bindHoldButton(holdBtnLand, holdFillLand);

  document.getElementById("btn-sheet-cancel").addEventListener("click", function () {
    closeShutdownSheet();
  });

  document.getElementById("btn-sheet-confirm").addEventListener("click", function () {
    closeShutdownSheet();
    var b = bridge();
    if (b && b.onConfirmShutdown) {
      b.onConfirmShutdown();
    }
  });

  sheetMask.addEventListener("click", function (e) {
    if (e.target === sheetMask) {
      closeShutdownSheet();
    }
  });

  // ==================== 磁碟剩餘增量 DOM 更新（單位 GiB，Agent 以 1024 為底） ====================
  function updateDisksDom(disks) {
    if (!disks || !disks.length) {
      rowDisks.classList.add("hidden");
      return false;
    }

    var valid = [];
    for (var i = 0; i < disks.length; i++) {
      var d = disks[i];
      if (d && d.name && isFiniteNum(d.usedGB) && isFiniteNum(d.totalGB) && d.totalGB > 0) {
        valid.push(d);
      }
    }

    if (valid.length === 0) {
      rowDisks.classList.add("hidden");
      return false;
    }

    rowDisks.classList.remove("hidden");

    var keyParts = [];
    for (var k = 0; k < valid.length; k++) {
      keyParts.push(valid[k].name);
    }
    var newKey = keyParts.join("|");

    if (newKey !== cachedDiskKey) {
      cachedDiskKey = newKey;
      cachedDiskNodes = [];
      disksList.innerHTML = "";
      for (var c = 0; c < valid.length; c++) {
        var item = document.createElement("div");
        item.className = "disk-item";

        var meta = document.createElement("div");
        meta.className = "disk-meta";

        var nameSpan = document.createElement("span");
        nameSpan.className = "disk-name";

        var valSpan = document.createElement("span");
        valSpan.className = "disk-val tabular";

        meta.appendChild(nameSpan);
        meta.appendChild(valSpan);

        var track = document.createElement("div");
        track.className = "disk-track";

        var fill = document.createElement("div");
        fill.className = "disk-fill";
        track.appendChild(fill);

        item.appendChild(meta);
        item.appendChild(track);
        disksList.appendChild(item);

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
      var freeGiB = Math.max(0, disk.totalGB - disk.usedGB);
      var usedPct = clamp(disk.usedGB / disk.totalGB * 100, 0, 100);
      node.nameEl.textContent = disk.name;
      node.valEl.textContent = "剩餘 " + freeGiB.toFixed(1) + " / " + disk.totalGB.toFixed(1) + " GiB";
      node.fillEl.style.width = usedPct.toFixed(1) + "%";
    }

    return true;
  }

  function refreshLastVisibleSpecRow() {
    var rows = [rowMem, rowVram, rowDisks, rowNet, rowUptime];
    var last = null;
    for (var i = 0; i < rows.length; i++) {
      rows[i].classList.remove("last-visible");
      if (!rows[i].classList.contains("hidden")) {
        last = rows[i];
      }
    }
    if (last) {
      last.classList.add("last-visible");
    }
  }

  function hideAllSpecRows() {
    rowMem.classList.add("hidden");
    rowVram.classList.add("hidden");
    rowDisks.classList.add("hidden");
    rowNet.classList.add("hidden");
    rowUptime.classList.add("hidden");
  }

  function renderMetrics(payload) {
    if (!payload || payload.state === "idle") {
      hasMetricsData = false;
      lastMetricsAuthError = false;
      metricsEmptyHint.classList.add("hidden");
      return;
    }

    if (payload.state === "unauthorized") {
      if (!lastMetricsAuthError) {
        lastMetricsAuthError = true;
        showTransientError(payload.message || "API Key 錯誤");
      }
      if (!hasMetricsData) {
        hideAllSpecRows();
        metricsEmptyHint.textContent = payload.message || "API Key 錯誤";
        metricsEmptyHint.classList.remove("hidden");
      }
      return;
    }

    lastMetricsAuthError = false;

    if (payload.state === "unavailable") {
      if (!hasMetricsData) {
        hideAllSpecRows();
      }
      metricsEmptyHint.textContent = payload.message || "暫無資料";
      metricsEmptyHint.classList.remove("hidden");
      return;
    }

    if (payload.state !== "ok" || !payload.data) {
      return;
    }

    hasMetricsData = true;
    metricsEmptyHint.classList.add("hidden");
    var d = payload.data;

    // CPU
    if (d.cpu && (isFiniteNum(d.cpu.usage) || d.cpu.name)) {
      blockCpu.classList.remove("hidden");
      var cname = d.cpu.name || "";
      cpuName.textContent = cname;
      cpuNameLand.textContent = cname;
      if (isFiniteNum(d.cpu.usage)) {
        cpuVal.textContent = String(Math.round(clamp(d.cpu.usage, 0, 100)));
        lastCpuSegCount = updateSegments(cpuSegs, d.cpu.usage, lastCpuSegCount);
      } else {
        cpuVal.textContent = "--";
        lastCpuSegCount = updateSegments(cpuSegs, 0, lastCpuSegCount);
      }
    } else {
      blockCpu.classList.add("hidden");
    }

    // GPU（忽略 tempC）
    var g = d.gpu;
    if (g && (isFiniteNum(g.usage) || g.name)) {
      blockGpu.classList.remove("hidden");
      var gname = g.name || "";
      gpuName.textContent = gname;
      gpuNameLand.textContent = gname;
      if (isFiniteNum(g.usage)) {
        gpuVal.textContent = String(Math.round(clamp(g.usage, 0, 100)));
        lastGpuSegCount = updateSegments(gpuSegs, g.usage, lastGpuSegCount);
      } else {
        gpuVal.textContent = "--";
        lastGpuSegCount = updateSegments(gpuSegs, 0, lastGpuSegCount);
      }
    } else {
      blockGpu.classList.add("hidden");
    }

    // 記憶體（依 PNG 標示 GB）
    if (d.mem && isFiniteNum(d.mem.usedMB) && isFiniteNum(d.mem.totalMB) && d.mem.totalMB > 0) {
      rowMem.classList.remove("hidden");
      valMem.textContent = formatMbToGb(d.mem.usedMB) + " / " + formatMbToGb(d.mem.totalMB) + " GB";
    } else {
      rowMem.classList.add("hidden");
    }

    // 顯示記憶體（依 PNG 標示 GB）
    if (g && isFiniteNum(g.vramUsedMB) && isFiniteNum(g.vramTotalMB) && g.vramTotalMB > 0) {
      rowVram.classList.remove("hidden");
      valVram.textContent = formatMbToGb(g.vramUsedMB) + " / " + formatMbToGb(g.vramTotalMB) + " GB";
    } else {
      rowVram.classList.add("hidden");
    }

    // 磁碟剩餘（依 PNG 與 1024 進位標示 GiB）
    updateDisksDom(d.disks);

    // 下載 / 上傳
    if (d.net && isFiniteNum(d.net.rxKBps) && isFiniteNum(d.net.txKBps)) {
      rowNet.classList.remove("hidden");
      valNet.textContent = formatRate(Math.max(0, d.net.rxKBps)) + " / " + formatRate(Math.max(0, d.net.txKBps));
    } else {
      rowNet.classList.add("hidden");
    }

    // 開機時間
    if (isFiniteNum(d.uptimeSec)) {
      rowUptime.classList.remove("hidden");
      valUptime.textContent = formatUptime(d.uptimeSec);
    } else {
      rowUptime.classList.add("hidden");
    }

    refreshLastVisibleSpecRow();
  }

  // ==================== 設定頁（常駐可編輯欄位） ====================
  function buildMaskDots(count) {
    var dots = "";
    for (var i = 0; i < count; i++) {
      dots += "\u2022";
    }
    return dots;
  }

  function renderApiKeyDisplay() {
    var val = inputApiKey.value.trim();
    var showInput = apiKeyVisible || apiKeyEditing;

    if (showInput) {
      apikeyPill.classList.add("is-editing");
      apikeyMasked.classList.add("hidden");
      inputApiKey.classList.remove("hidden");
    } else {
      apikeyPill.classList.remove("is-editing");
      inputApiKey.classList.add("hidden");
      apikeyMasked.classList.remove("hidden");
      if (!val) {
        apikeyDots.textContent = "";
        apikeyTail.textContent = "未設定";
        apikeyMasked.classList.add("is-empty");
      } else if (val.length <= 4) {
        apikeyDots.textContent = buildMaskDots(val.length);
        apikeyTail.textContent = "";
        apikeyMasked.classList.remove("is-empty");
      } else {
        var dotCount = Math.min(12, Math.max(8, val.length - 4));
        apikeyDots.textContent = buildMaskDots(dotCount);
        apikeyTail.textContent = val.slice(-4);
        apikeyMasked.classList.remove("is-empty");
      }
    }

    if (apiKeyVisible) {
      iconEyeOpen.classList.add("hidden");
      iconEyeOff.classList.remove("hidden");
    } else {
      iconEyeOpen.classList.remove("hidden");
      iconEyeOff.classList.add("hidden");
    }

    btnCopyApiKey.disabled = !val;
  }

  function copyApiKeyToClipboard(text) {
    if (!text) return false;
    var ok = false;
    try {
      var ta = document.createElement("textarea");
      ta.value = text;
      ta.setAttribute("readonly", "readonly");
      ta.style.position = "fixed";
      ta.style.top = "-9999px";
      ta.style.left = "-9999px";
      document.body.appendChild(ta);
      ta.select();
      ta.setSelectionRange(0, text.length);
      ok = document.execCommand("copy");
      document.body.removeChild(ta);
    } catch (e) {
      ok = false;
    }
    return ok;
  }

  apikeyMasked.addEventListener("click", function () {
    apiKeyEditing = true;
    renderApiKeyDisplay();
    setTimeout(function () {
      inputApiKey.focus();
    }, 20);
  });

  inputApiKey.addEventListener("blur", function () {
    apiKeyEditing = false;
    renderApiKeyDisplay();
  });

  btnToggleApiKey.addEventListener("click", function () {
    apiKeyVisible = !apiKeyVisible;
    apiKeyEditing = false;
    renderApiKeyDisplay();
  });

  btnCopyApiKey.addEventListener("click", function () {
    var val = inputApiKey.value.trim();
    if (!val) return;
    copyApiKeyToClipboard(val);
    vibrate(25);
    iconCopy.classList.add("hidden");
    iconCopied.classList.remove("hidden");
    if (copyResetTimer !== null) {
      clearTimeout(copyResetTimer);
    }
    copyResetTimer = setTimeout(function () {
      iconCopied.classList.add("hidden");
      iconCopy.classList.remove("hidden");
      copyResetTimer = null;
    }, 1500);
  });

  function validateSettingsForm() {
    var macRaw = inputMac.value.trim();
    var macOk = isValidMac(macRaw);
    if (!macRaw) {
      errMac.textContent = "請輸入 MAC 位址（例如 AA:BB:CC:DD:EE:FF）";
      errMac.classList.remove("hidden");
    } else if (!macOk) {
      errMac.textContent = "MAC 格式錯誤，需為 6 組 16 進位並以 : 或 - 分隔";
      errMac.classList.remove("hidden");
    } else {
      errMac.classList.add("hidden");
    }

    var fixedRaw = inputFixedIp.value.trim();
    var fixedOk = fixedRaw === "" || isValidIpv4(fixedRaw);
    if (!fixedOk) {
      errFixedIp.textContent = "請輸入有效的 IPv4 位址，或留空改由 ARP 解析";
      errFixedIp.classList.remove("hidden");
    } else {
      errFixedIp.classList.add("hidden");
    }

    var bcRaw = inputBroadcast.value.trim();
    var bcOk = bcRaw === "" || isValidIpv4(bcRaw);
    if (!bcOk) {
      errBroadcast.textContent = "請輸入有效的 IPv4 廣播位址，或留空自動推算";
      errBroadcast.classList.remove("hidden");
    } else {
      errBroadcast.classList.add("hidden");
    }

    var timeoutNum = parseInt(inputTimeout.value.trim(), 10);
    var timeoutOk = !isNaN(timeoutNum) && timeoutNum >= 10 && timeoutNum <= 600;
    if (!timeoutOk) {
      errTimeout.textContent = "請輸入 10 到 600 之間的秒數";
      errTimeout.classList.remove("hidden");
    } else {
      errTimeout.classList.add("hidden");
    }

    btnSave.disabled = !(macOk && fixedOk && bcOk && timeoutOk);
  }

  inputName.addEventListener("input", validateSettingsForm);
  inputMac.addEventListener("input", validateSettingsForm);
  inputFixedIp.addEventListener("input", validateSettingsForm);
  inputBroadcast.addEventListener("input", validateSettingsForm);
  inputApiKey.addEventListener("input", function () {
    btnCopyApiKey.disabled = !inputApiKey.value.trim();
    validateSettingsForm();
  });
  inputTimeout.addEventListener("input", validateSettingsForm);

  function renderAdvancedSection() {
    if (advancedExpanded) {
      advSection.classList.add("is-expanded");
      diagList.classList.remove("hidden");
      btnToggleAdv.setAttribute("aria-expanded", "true");
    } else {
      advSection.classList.remove("is-expanded");
      diagList.classList.add("hidden");
      btnToggleAdv.setAttribute("aria-expanded", "false");
    }
  }

  btnToggleAdv.addEventListener("click", function () {
    advancedExpanded = !advancedExpanded;
    renderAdvancedSection();
  });

  function populateSettingsForm(state) {
    inputName.value = state.hostName || "";
    inputMac.value = state.mac || "";
    inputFixedIp.value = state.fixedIp || "";
    inputBroadcast.value = state.broadcastOverride || "";
    inputBroadcast.placeholder = state.detectedBroadcast || "未設定";
    inputApiKey.value = state.apiKey || "";
    apiKeyVisible = false;
    apiKeyEditing = false;
    renderApiKeyDisplay();
    advancedExpanded = false;
    renderAdvancedSection();
    inputTimeout.value = String(state.bootTimeoutSec || 120);
    qrFeedback.className = "qr-feedback hidden";
    qrFeedback.textContent = "";
    validateSettingsForm();
  }

  document.getElementById("btn-open-settings").addEventListener("click", function () {
    var b = bridge();
    if (b && b.onOpenSettings) b.onOpenSettings();
  });

  document.getElementById("btn-back").addEventListener("click", function () {
    var b = bridge();
    if (b && b.onCloseSettings) b.onCloseSettings();
  });

  document.getElementById("btn-scan-qr").addEventListener("click", function () {
    var b = bridge();
    if (b && b.onScanQrCode) b.onScanQrCode();
  });

  btnSave.addEventListener("click", function () {
    validateSettingsForm();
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

  // ==================== Kotlin -> JS 主狀態渲染 ====================
  window.renderAppState = function (state) {
    var prevStatus = currentState ? currentState.status : null;
    currentState = state;

    diagIp.textContent = state.resolvedIpDisplay || "—";
    diagPing.textContent = state.lastPingText || "—";
    diagHealth.textContent = state.lastHealthResultText || "尚未探測";

    if (state.isSettingsOpen) {
      mainView.classList.add("hidden");
      settingsView.classList.remove("hidden");
      closeShutdownSheet();
      cancelHoldShutdown();
      if (!settingsWasOpen) {
        populateSettingsForm(state);
      } else {
        inputBroadcast.placeholder = state.detectedBroadcast || "未設定";
        validateSettingsForm();
      }
      settingsWasOpen = true;
      return;
    }

    settingsWasOpen = false;
    settingsView.classList.add("hidden");
    mainView.classList.remove("hidden");

    hostTitle.textContent = state.hostName || "主力機";
    hostIp.textContent = state.resolvedIp || "—";

    if (state.errorMessage) {
      if (state.errorMessage !== lastStateError) {
        lastStateError = state.errorMessage;
        showTransientError(state.errorMessage);
      }
    } else {
      lastStateError = null;
      if (prevStatus !== state.status && (state.status === "BOOTING" || state.status === "ONLINE")) {
        clearErrorLine();
      }
    }

    var st = state.status;
    if (st === "ONLINE" || st === "SHUTTING_DOWN") {
      powerStage.classList.add("hidden");
      monitorStage.classList.remove("hidden");
      statusFooter.classList.add("is-monitor");

      if (st === "SHUTTING_DOWN") {
        closeShutdownSheet();
        cancelHoldShutdown();
        monitorStage.classList.add("is-shutting-down");
        holdBtnPort.disabled = true;
        holdBtnLand.disabled = true;
        holdLabelPort.textContent = "關機中";
        holdLabelLand.textContent = "關機中";
        setStatusLed("led-offline led-blink", "狀態　關機中");
      } else {
        monitorStage.classList.remove("is-shutting-down");
        holdBtnPort.disabled = false;
        holdBtnLand.disabled = false;
        holdLabelPort.textContent = "長按關機";
        holdLabelLand.textContent = "長按關機";
        setStatusLed("led-online", "狀態　已開機");
      }
      return;
    }

    // OFF / BOOTING / WAITING_LOGIN
    closeShutdownSheet();
    cancelHoldShutdown();
    monitorStage.classList.remove("is-shutting-down");
    statusFooter.classList.remove("is-monitor");
    monitorStage.classList.add("hidden");
    powerStage.classList.remove("hidden");

    if (st === "OFF") {
      bootRing.classList.add("hidden");
      powerBtn.disabled = false;
      powerBtn.className = "power-btn state-off";
      powerLabel.textContent = "開機";
      if (!state.isHostConfigured) {
        powerCaption.textContent = "請先點右上角設定配對主機";
        powerCaption.classList.remove("is-hidden-opacity");
      } else {
        powerCaption.textContent = "登入 Windows 後可監控與關機";
        powerCaption.classList.add("is-hidden-opacity");
      }
      setStatusLed("led-offline", "狀態　關機");
    } else if (st === "BOOTING") {
      bootRing.classList.remove("hidden");
      powerBtn.disabled = true;
      powerBtn.className = "power-btn state-booting";
      powerLabel.textContent = "開機中";
      powerCaption.textContent = "登入 Windows 後可監控與關機";
      powerCaption.classList.add("is-hidden-opacity");

      var elapsed = state.transitionElapsedSec || 0;
      var timeout = state.bootTimeoutSec || 120;
      var frac = clamp(elapsed / Math.max(1, timeout), 0.06, 1);
      var filledLen = (BOOT_RING_CIRCUMFERENCE * frac).toFixed(1);
      bootMaskArc.setAttribute("stroke-dasharray", filledLen + " " + BOOT_RING_CIRCUMFERENCE);

      setStatusLed("led-online led-blink", "狀態　開機中　" + formatMmSs(elapsed));
    } else if (st === "WAITING_LOGIN") {
      bootRing.classList.add("hidden");
      powerBtn.disabled = true;
      powerBtn.className = "power-btn state-waiting";
      powerLabel.textContent = "等待登入";
      powerCaption.textContent = "登入 Windows 後可監控與關機";
      powerCaption.classList.remove("is-hidden-opacity");
      setStatusLed("led-online", "狀態　已開機・等待登入");
    }
  };

  window.onMetrics = function (payload) {
    renderMetrics(payload);
  };

  window.onQrScanned = function (data) {
    if (!data || !data.apiKey) {
      qrFeedback.textContent = "QR Code 無法解析為有效 API Key";
      qrFeedback.className = "qr-feedback is-error";
      return;
    }

    inputApiKey.value = data.apiKey;
    apiKeyEditing = false;
    renderApiKeyDisplay();
    var filled = ["API Key"];
    if (data.mac && isValidMac(data.mac)) {
      inputMac.value = normalizeMac(data.mac);
      filled.push("MAC");
    }
    if (data.hostname && (!inputName.value.trim() || inputName.value.trim() === "Windows 主機" || inputName.value.trim() === "主力機")) {
      inputName.value = data.hostname;
      filled.push("主機名稱");
    }

    qrFeedback.textContent = "已掃描填入：" + filled.join("、") + "，請按右上角儲存";
    qrFeedback.className = "qr-feedback";
    validateSettingsForm();
  };

  window.onQrScanError = function (msg) {
    qrFeedback.textContent = msg || "QR Code 格式不正確";
    qrFeedback.className = "qr-feedback is-error";
  };

  var b = bridge();
  if (b && b.onUiReady) {
    b.onUiReady();
  }
})();
