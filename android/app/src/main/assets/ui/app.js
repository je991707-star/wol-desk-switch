(function () {
  var HOLD_MS = 2000;
  var RING_CIRCUMFERENCE = 729;

  var currentState = null;
  var settingsWasOpen = false;
  var holdTimer = null;
  var holdStart = 0;
  var holdTriggered = false;
  var touchActive = false;

  // Elements
  var mainView = document.getElementById("main-view");
  var settingsView = document.getElementById("settings-view");
  var hostTitle = document.getElementById("host-title");
  var powerBtn = document.getElementById("power-btn");
  var powerLabel = document.getElementById("power-label");
  var powerSub = document.getElementById("power-sub");
  var ringSpin = document.getElementById("ring-spin");
  var ringHold = document.getElementById("ring-hold");
  var errorBanner = document.getElementById("error-banner");
  var unconfiguredBox = document.getElementById("unconfigured-box");
  var footerStatus = document.getElementById("footer-status");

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

  function setHoldProgress(ratio) {
    var clamped = Math.max(0, Math.min(1, ratio));
    ringHold.style.strokeDashoffset = String(RING_CIRCUMFERENCE * (1 - clamped));
  }

  function cancelHold() {
    if (holdTimer !== null) {
      clearInterval(holdTimer);
      holdTimer = null;
    }
    setHoldProgress(0);
    powerBtn.classList.remove("pressed");
  }

  function openConfirmModal() {
    var name = currentState ? currentState.hostName : "主機";
    modalMessage.textContent = "確定要關閉「" + name + "」嗎？主機將在 10 秒後關機。";
    confirmModal.classList.remove("hidden");
  }

  function closeConfirmModal() {
    confirmModal.classList.add("hidden");
  }

  function handlePressStart() {
    if (!currentState) return;
    holdTriggered = false;
    powerBtn.classList.add("pressed");

    if (currentState.status === "ONLINE") {
      holdStart = Date.now();
      holdTimer = setInterval(function () {
        var elapsed = Date.now() - holdStart;
        var ratio = elapsed / HOLD_MS;
        setHoldProgress(ratio);
        if (elapsed >= HOLD_MS) {
          holdTriggered = true;
          cancelHold();
          vibrate(65);
          openConfirmModal();
        }
      }, 25);
    }
  }

  function handlePressEnd(isCancel) {
    var wasHolding = holdTimer !== null;
    cancelHold();
    if (isCancel || holdTriggered || !currentState) return;

    if (currentState.status === "OFF" && !wasHolding) {
      vibrate(60);
      var b = bridge();
      if (b && b.onPowerClick) {
        b.onPowerClick();
      }
    }
  }

  powerBtn.addEventListener("touchstart", function (e) {
    e.preventDefault();
    touchActive = true;
    handlePressStart();
  }, false);

  powerBtn.addEventListener("touchend", function (e) {
    e.preventDefault();
    handlePressEnd(false);
    setTimeout(function () { touchActive = false; }, 250);
  }, false);

  powerBtn.addEventListener("touchcancel", function () {
    handlePressEnd(true);
    touchActive = false;
  }, false);

  powerBtn.addEventListener("mousedown", function () {
    if (touchActive) return;
    handlePressStart();
  }, false);

  powerBtn.addEventListener("mouseup", function () {
    if (touchActive) return;
    handlePressEnd(false);
  }, false);

  powerBtn.addEventListener("mouseleave", function () {
    if (touchActive) return;
    handlePressEnd(true);
  }, false);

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
    hintApiKey.textContent = "送出關機指令時帶入 X-API-Key Header";
    hintApiKey.className = "field-hint";
    validateForm();
  }

  window.renderAppState = function (state) {
    currentState = state;

    // Diagnostics always stay live
    diagIp.textContent = state.resolvedIpDisplay || "尚未解析";
    diagHealth.textContent = state.lastHealthResultText || "尚未探測";

    if (state.isSettingsOpen) {
      mainView.classList.add("hidden");
      settingsView.classList.remove("hidden");
      closeConfirmModal();
      cancelHold();
      if (!settingsWasOpen) {
        populateSettingsForm(state);
      } else {
        // Keep user edits intact; only refresh auto-detected broadcast hint
        validateForm();
      }
      settingsWasOpen = true;
      return;
    }

    settingsWasOpen = false;
    settingsView.classList.add("hidden");
    mainView.classList.remove("hidden");

    hostTitle.textContent = state.hostName || "Windows 主機";

    powerBtn.className = "power-btn";
    ringSpin.className = "ring-spin";

    if (state.status === "OFF") {
      closeConfirmModal();
      powerBtn.classList.add(state.isHostConfigured ? "state-off" : "state-unconfigured");
      powerLabel.textContent = "開機";
      powerSub.textContent = "";
    } else if (state.status === "BOOTING") {
      closeConfirmModal();
      powerBtn.classList.add("state-booting");
      ringSpin.classList.add("active-booting");
      powerLabel.textContent = "開機中…";
      powerSub.textContent = state.transitionElapsedSec + " 秒";
    } else if (state.status === "ONLINE") {
      powerBtn.classList.add("state-online");
      powerLabel.textContent = "已開機";
      powerSub.textContent = "長按關機";
    } else if (state.status === "SHUTTING_DOWN") {
      closeConfirmModal();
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

    footerStatus.textContent = state.status === "ONLINE" && state.resolvedIp
      ? state.resolvedIp
      : "";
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

  // Notify Kotlin that DOM & JS are ready
  var b = bridge();
  if (b && b.onUiReady) {
    b.onUiReady();
  }
})();
