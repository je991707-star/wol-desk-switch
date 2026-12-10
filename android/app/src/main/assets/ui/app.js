(function () {
  var SVG_NS = "http://www.w3.org/2000/svg";
  var HOLD_MS = 2000;
  var ERROR_AUTO_DISMISS_MS = 5000;
  var TOAST_MS = 2400;
  var TILE_RING_R = 26;
  var TILE_RING_C = 2 * Math.PI * TILE_RING_R;

  var appState = null;
  var metricsByHost = {};
  var listTileRefs = {};

  var lastScreen = null;
  var lastSettingsHostId = null;
  var lastDetailHostId = null;
  var lastToastSeq = -1;

  var advancedExpanded = false;
  var toastTimer = null;

  // Per-host error auto-dismiss tracking: hostId -> { text, timer, dismissed }
  var hostErrorTrack = {};

  // Detail monitor caches
  var lastCpuSegCount = -1;
  var lastGpuSegCount = -1;
  var cachedDiskKey = "";
  var cachedDiskNodes = [];
  var detailHasMetrics = false;
  var detailAuthErrorDismissed = false;

  // Power tap & hold shutdown state
  var powerTouchActive = false;
  var holdTouchActive = false;
  var holdTimer = null;
  var holdStart = 0;

  // Boot ring segment nodes for Detail screen (16 segments)
  var detailBootSegs = [];

  // Screen containers
  var viewList = document.getElementById("view-list");
  var viewDetail = document.getElementById("view-detail");
  var viewSettings = document.getElementById("view-settings");
  var viewAdd = document.getElementById("view-add");

  // List elements
  var listWifiWarning = document.getElementById("list-wifi-warning");
  var hostGrid = document.getElementById("host-grid");
  var listEmpty = document.getElementById("list-empty");

  // Detail elements
  var detailWifiWarning = document.getElementById("detail-wifi-warning");
  var btnDetailBack = document.getElementById("btn-detail-back");
  var btnHostSwitcher = document.getElementById("btn-host-switcher");
  var detailHostName = document.getElementById("detail-host-name");
  var detailHostChevron = document.getElementById("detail-host-chevron");
  var detailHostIp = document.getElementById("detail-host-ip");
  var btnDetailSettings = document.getElementById("btn-detail-settings");

  var detailPowerStage = document.getElementById("detail-power-stage");
  var detailBootRing = document.getElementById("detail-boot-ring");
  var btnDetailPower = document.getElementById("btn-detail-power");
  var detailPowerCaption = document.getElementById("detail-power-caption");

  var detailMonitorStage = document.getElementById("detail-monitor-stage");
  var panelSpecs = document.getElementById("panel-specs");
  var blockCpu = document.getElementById("block-cpu");
  var computeDivider = document.getElementById("compute-divider");
  var blockGpu = document.getElementById("block-gpu");
  var cpuVal = document.getElementById("cpu-val");
  var cpuName = document.getElementById("cpu-name");
  var cpuSegs = document.getElementById("cpu-segs").getElementsByTagName("span");
  var gpuVal = document.getElementById("gpu-val");
  var gpuName = document.getElementById("gpu-name");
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

  var detailErrorCard = document.getElementById("detail-error-card");
  var detailErrorText = document.getElementById("detail-error-text");
  var btnDetailErrorClose = document.getElementById("btn-detail-error-close");

  var detailHoldWrap = document.getElementById("detail-hold-wrap");
  var btnHoldShutdown = document.getElementById("btn-hold-shutdown");
  var holdFill = document.getElementById("hold-fill");
  var holdBtnLabel = document.getElementById("hold-btn-label");
  var detailStatusLed = document.getElementById("detail-status-led");
  var detailStatusText = document.getElementById("detail-status-text");

  // Settings elements
  var settingsTitle = document.getElementById("settings-title");
  var setName = document.getElementById("set-name");
  var setMac = document.getElementById("set-mac");
  var setApiKey = document.getElementById("set-apikey");
  var setApiKeyPill = document.getElementById("set-apikey-pill");
  var setApiKeyMasked = document.getElementById("set-apikey-masked");
  var setApiKeyDots = document.getElementById("set-apikey-dots");
  var setApiKeyTail = document.getElementById("set-apikey-tail");
  var setBtnEye = document.getElementById("set-btn-eye");
  var setEyeOpen = document.getElementById("set-eye-open");
  var setEyeOff = document.getElementById("set-eye-off");
  var setBtnCopy = document.getElementById("set-btn-copy");
  var setIconCopy = document.getElementById("set-icon-copy");
  var setIconCheck = document.getElementById("set-icon-check");
  var setFixedIp = document.getElementById("set-fixed-ip");
  var setBroadcast = document.getElementById("set-broadcast");
  var setTimeoutInput = document.getElementById("set-timeout");

  var setErrName = document.getElementById("set-err-name");
  var setErrMac = document.getElementById("set-err-mac");
  var setErrApiKey = document.getElementById("set-err-apikey");
  var setErrFixedIp = document.getElementById("set-err-fixed-ip");
  var setErrBroadcast = document.getElementById("set-err-broadcast");
  var setErrTimeout = document.getElementById("set-err-timeout");

  var settingsHttpsHint = document.getElementById("settings-https-hint");
  var settingsErrorCard = document.getElementById("settings-error-card");
  var settingsErrorText = document.getElementById("settings-error-text");
  var pendingAddCertSha256 = "";
  var pendingSettingsCertSha256 = "";

  var advPanel = document.getElementById("adv-panel");
  var advBody = document.getElementById("adv-body");
  var diagIp = document.getElementById("diag-ip");
  var diagPing = document.getElementById("diag-ping");
  var diagHealth = document.getElementById("diag-health");

  // Add Host elements
  var addName = document.getElementById("add-name");
  var addMac = document.getElementById("add-mac");
  var addRowApiKey = document.getElementById("add-row-apikey");
  var addApiKey = document.getElementById("add-apikey");
  var addApiKeyPill = document.getElementById("add-apikey-pill");
  var addApiKeyMasked = document.getElementById("add-apikey-masked");
  var addApiKeyDots = document.getElementById("add-apikey-dots");
  var addApiKeyTail = document.getElementById("add-apikey-tail");
  var addBtnEye = document.getElementById("add-btn-eye");
  var addEyeOpen = document.getElementById("add-eye-open");
  var addEyeOff = document.getElementById("add-eye-off");
  var addBtnCopy = document.getElementById("add-btn-copy");
  var addIconCopy = document.getElementById("add-icon-copy");
  var addIconCheck = document.getElementById("add-icon-check");
  var addFixedIp = document.getElementById("add-fixed-ip");
  var addBroadcast = document.getElementById("add-broadcast");
  var addTimeoutInput = document.getElementById("add-timeout");

  var addErrName = document.getElementById("add-err-name");
  var addErrMac = document.getElementById("add-err-mac");
  var addErrApiKey = document.getElementById("add-err-apikey");
  var addErrFixedIp = document.getElementById("add-err-fixed-ip");
  var addErrBroadcast = document.getElementById("add-err-broadcast");
  var addErrTimeout = document.getElementById("add-err-timeout");
  var addErrorCard = document.getElementById("add-error-card");
  var addErrorText = document.getElementById("add-error-text");
  var btnAddSubmit = document.getElementById("btn-add-submit");

  // Bottom sheets & Toast
  var sheetSwitchMask = document.getElementById("sheet-switch-mask");
  var sheetSwitchList = document.getElementById("sheet-switch-list");
  var sheetShutdownMask = document.getElementById("sheet-shutdown-mask");
  var sheetDeleteMask = document.getElementById("sheet-delete-mask");
  var sheetDeleteTitle = document.getElementById("sheet-delete-title");
  var toastEl = document.getElementById("toast");

  // ==================== 工具函式 ====================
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
    var s = Math.max(0, Math.floor(totalSec || 0));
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
    var sec = Math.max(0, Math.floor(totalSec || 0));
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

  function formatErrorMessage(raw) {
    if (!raw) return "";
    if (raw === "開機失敗") return "開機失敗，再按一次";
    return raw;
  }

  function statusShortText(status) {
    if (status === "ONLINE") return "已開機";
    if (status === "BOOTING") return "開機中";
    if (status === "WAITING_LOGIN") return "等待登入";
    if (status === "SHUTTING_DOWN") return "關機中";
    return "關機";
  }

  function statusLedClass(status) {
    if (status === "ONLINE" || status === "WAITING_LOGIN") return "led led-green";
    if (status === "BOOTING") return "led led-green led-blink";
    if (status === "SHUTTING_DOWN") return "led led-red led-blink";
    return "led led-red";
  }

  function findHostById(hostId) {
    if (!appState || !appState.hosts || !hostId) return null;
    for (var i = 0; i < appState.hosts.length; i++) {
      if (appState.hosts[i].id === hostId) return appState.hosts[i];
    }
    return null;
  }

  function findHostByMac(mac) {
    var norm = normalizeMac(mac);
    if (!norm || !appState || !appState.hosts) return null;
    for (var i = 0; i < appState.hosts.length; i++) {
      if (normalizeMac(appState.hosts[i].mac) === norm) {
        return appState.hosts[i];
      }
    }
    return null;
  }

  function selectedHost() {
    if (!appState || !appState.hosts || !appState.hosts.length) return null;
    var found = findHostById(appState.selectedHostId);
    return found || appState.hosts[0];
  }

  function showToast(msg) {
    if (!msg) return;
    if (toastTimer !== null) {
      clearTimeout(toastTimer);
      toastTimer = null;
    }
    toastEl.textContent = msg;
    toastEl.classList.remove("hidden");
    toastTimer = setTimeout(function () {
      toastEl.classList.add("hidden");
      toastTimer = null;
    }, TOAST_MS);
  }

  function createSvgEl(tag, attrs) {
    var el = document.createElementNS(SVG_NS, tag);
    if (attrs) {
      for (var k in attrs) {
        if (attrs.hasOwnProperty(k)) {
          el.setAttribute(k, String(attrs[k]));
        }
      }
    }
    return el;
  }

  function polarToCartesian(cx, cy, r, angleDeg) {
    var rad = (angleDeg - 90) * Math.PI / 180.0;
    return {
      x: cx + r * Math.cos(rad),
      y: cy + r * Math.sin(rad)
    };
  }

  function describeArc(cx, cy, r, startDeg, endDeg) {
    var start = polarToCartesian(cx, cy, r, endDeg);
    var end = polarToCartesian(cx, cy, r, startDeg);
    var largeArc = (endDeg - startDeg) <= 180 ? "0" : "1";
    return "M " + start.x.toFixed(2) + " " + start.y.toFixed(2) +
      " A " + r + " " + r + " 0 " + largeArc + " 0 " +
      end.x.toFixed(2) + " " + end.y.toFixed(2);
  }

  function buildSegmentedRing(svgEl, cx, cy, r, count, gapDeg, strokeWidth) {
    while (svgEl.firstChild) {
      svgEl.removeChild(svgEl.firstChild);
    }
    var segs = [];
    var step = 360 / count;
    var span = step - gapDeg;
    for (var i = 0; i < count; i++) {
      var startDeg = i * step - span / 2;
      var endDeg = startDeg + span;
      var path = createSvgEl("path", {
        d: describeArc(cx, cy, r, startDeg, endDeg),
        fill: "none",
        stroke: "#C8C6BF",
        "stroke-width": strokeWidth,
        "stroke-linecap": "butt"
      });
      svgEl.appendChild(path);
      segs.push(path);
    }
    return segs;
  }

  function updateSegmentedRing(segs, elapsedSec, timeoutSec) {
    var count = segs.length;
    var safeTimeout = Math.max(10, timeoutSec || 90);
    var ratio = clamp((elapsedSec || 0) / safeTimeout, 0, 1);
    var active = Math.max(1, Math.min(count, Math.round(ratio * count)));
    for (var i = 0; i < count; i++) {
      segs[i].setAttribute("stroke", i < active ? "#1A1A18" : "#C8C6BF");
    }
  }

  // Build Detail 16-segment ring once (184x184)
  detailBootSegs = buildSegmentedRing(detailBootRing, 92, 92, 85, 16, 6, 6);

  // ==================== Per-host 錯誤卡片 5 秒自動消失 ====================
  var API_KEY_INVALID_TEXT = "API Key 已失效，請重新掃描";
  var CERT_MISMATCH_TEXT = "主機憑證已變更，請重新掃描";

  function isPersistentAuthError(host) {
    return !!(host && (host.certMismatch || host.apiKeyInvalid));
  }

  function syncHostErrorTimers(hosts) {
    var activeIds = {};
    for (var i = 0; i < hosts.length; i++) {
      var h = hosts[i];
      activeIds[h.id] = true;
      var entry = hostErrorTrack[h.id];

      // 401 API Key invalid / TLS cert mismatch errors stay visible until rescan recovery (no 5s auto-dismiss)
      if (isPersistentAuthError(h)) {
        if (entry) {
          if (entry.timer !== null) clearTimeout(entry.timer);
          delete hostErrorTrack[h.id];
        }
        continue;
      }

      var text = formatErrorMessage(h.errorMessage);
      if (!text) {
        if (entry) {
          if (entry.timer !== null) clearTimeout(entry.timer);
          delete hostErrorTrack[h.id];
        }
        continue;
      }

      if (!entry || entry.text !== text) {
        if (entry && entry.timer !== null) {
          clearTimeout(entry.timer);
        }
        (function (hid, errText) {
          var rec = {
            text: errText,
            dismissed: false,
            timer: setTimeout(function () {
              rec.dismissed = true;
              rec.timer = null;
              var b = bridge();
              if (b && b.onDismissError) {
                b.onDismissError(hid);
              } else if (appState) {
                renderCurrentView();
              }
            }, ERROR_AUTO_DISMISS_MS)
          };
          hostErrorTrack[hid] = rec;
        })(h.id, text);
      }
    }

    for (var id in hostErrorTrack) {
      if (hostErrorTrack.hasOwnProperty(id) && !activeIds[id]) {
        if (hostErrorTrack[id].timer !== null) {
          clearTimeout(hostErrorTrack[id].timer);
        }
        delete hostErrorTrack[id];
      }
    }
  }

  function activeErrorForHost(host) {
    if (!host) return "";
    if (host.certMismatch) return CERT_MISMATCH_TEXT;
    if (host.apiKeyInvalid) return API_KEY_INVALID_TEXT;
    if (!host.errorMessage) return "";
    var entry = hostErrorTrack[host.id];
    if (entry && entry.dismissed) return "";
    return formatErrorMessage(host.errorMessage);
  }

  function dismissHostError(hostId) {
    var entry = hostErrorTrack[hostId];
    if (entry) {
      if (entry.timer !== null) {
        clearTimeout(entry.timer);
        entry.timer = null;
      }
      entry.dismissed = true;
    }
    var b = bridge();
    if (b && b.onDismissError) {
      b.onDismissError(hostId);
    } else if (appState) {
      renderCurrentView();
    }
  }

  // ==================== Inline SVG Icons Builder ====================
  function createArrowNeSvg() {
    var svg = createSvgEl("svg", { viewBox: "0 0 24 24", "aria-hidden": "true" });
    svg.appendChild(createSvgEl("line", { x1: "7", y1: "17", x2: "17", y2: "7" }));
    svg.appendChild(createSvgEl("polyline", { points: "9 7 17 7 17 15" }));
    return svg;
  }

  function createPowerSvg() {
    var svg = createSvgEl("svg", { viewBox: "0 0 24 24", "aria-hidden": "true" });
    svg.appendChild(createSvgEl("line", { x1: "12", y1: "3.5", x2: "12", y2: "11" }));
    svg.appendChild(createSvgEl("path", { d: "M17 7a7.2 7.2 0 1 1-10 0" }));
    return svg;
  }

  function createCheckSvg() {
    var svg = createSvgEl("svg", { viewBox: "0 0 24 24", "class": "svg-icon-md sheet-host-check", "aria-hidden": "true" });
    svg.appendChild(createSvgEl("polyline", { points: "20 6 9 17 4 12" }));
    return svg;
  }

  // ==================== 1. 主機列表渲染 ====================
  function buildTileRing(host) {
    var wrap = document.createElement("div");
    wrap.className = "tile-ring-wrap";

    var svg = createSvgEl("svg", {
      viewBox: "0 0 58 58",
      "class": "tile-ring-svg",
      "aria-hidden": "true"
    });
    wrap.appendChild(svg);

    var center = document.createElement("div");
    center.className = "tile-ring-center";
    wrap.appendChild(center);

    var ref = {
      status: host.status,
      arcEl: null,
      centerEl: center,
      bootSegs: null
    };

    if (host.status === "BOOTING") {
      center.className = "tile-ring-center";
      ref.bootSegs = buildSegmentedRing(svg, 29, 29, 26, 12, 10, 6);
      updateSegmentedRing(ref.bootSegs, host.transitionElapsedSec, host.bootTimeoutSec);
      var timeSpan = document.createElement("span");
      timeSpan.className = "tile-ring-time tabular";
      timeSpan.textContent = formatMmSs(host.transitionElapsedSec);
      center.appendChild(timeSpan);
    } else {
      var track = createSvgEl("circle", {
        cx: "29",
        cy: "29",
        r: String(TILE_RING_R),
        fill: "none",
        stroke: "#C8C6BF",
        "stroke-width": "6"
      });
      svg.appendChild(track);

      var arc = createSvgEl("circle", {
        cx: "29",
        cy: "29",
        r: String(TILE_RING_R),
        fill: "none",
        stroke: "#1A1A18",
        "stroke-width": "6",
        "stroke-linecap": "round",
        "stroke-dasharray": TILE_RING_C.toFixed(2),
        "stroke-dashoffset": TILE_RING_C.toFixed(2),
        transform: "rotate(-90 29 29)"
      });
      if (host.status !== "ONLINE") {
        arc.setAttribute("opacity", "0");
      }
      svg.appendChild(arc);
      ref.arcEl = arc;

      applyTileCpuRing(ref, host.id);
    }

    return { el: wrap, ref: ref };
  }

  function applyTileCpuRing(ref, hostId) {
    if (!ref || ref.status !== "ONLINE" || !ref.arcEl) {
      if (ref && ref.status !== "BOOTING" && ref.centerEl) {
        ref.centerEl.className = "tile-ring-center";
        ref.centerEl.innerHTML = "<span class=\"tile-ring-dash\">\u2014</span>";
      }
      return;
    }

    var payload = metricsByHost[hostId];
    var cpuUsage = (payload && payload.state === "ok" && payload.data && payload.data.cpu && isFiniteNum(payload.data.cpu.usage))
      ? clamp(payload.data.cpu.usage, 0, 100)
      : null;

    if (cpuUsage === null) {
      ref.arcEl.setAttribute("opacity", "0");
      ref.arcEl.setAttribute("stroke-dashoffset", TILE_RING_C.toFixed(2));
      ref.centerEl.className = "tile-ring-center";
      ref.centerEl.innerHTML = "<span class=\"tile-ring-dash\">\u2014</span>";
      return;
    }

    var pct = Math.round(cpuUsage);
    var offset = TILE_RING_C * (1 - pct / 100);
    ref.arcEl.setAttribute("opacity", pct > 0 ? "1" : "0");
    ref.arcEl.setAttribute("stroke-dashoffset", offset.toFixed(2));
    ref.centerEl.className = "tile-ring-center";
    ref.centerEl.innerHTML =
      "<span class=\"tile-ring-val-group\">" +
      "<span class=\"tile-ring-num tabular\">" + pct + "</span>" +
      "<span class=\"tile-ring-pct\">%</span>" +
      "</span>";
  }

  function buildHostTile(host) {
    var col = document.createElement("div");
    col.className = "host-col";

    var box = document.createElement("div");
    box.className = "host-tile-box";

    var canOpenDetail = host.status === "ONLINE";
    var tile = document.createElement("div");
    tile.className = canOpenDetail ? "host-tile is-clickable" : "host-tile";

    // Top row
    var top = document.createElement("div");
    top.className = "tile-top";

    var meta = document.createElement("div");
    meta.className = "tile-meta";

    var nameEl = document.createElement("div");
    nameEl.className = "tile-name";
    nameEl.textContent = host.name || "Windows 主機";

    var statusRow = document.createElement("div");
    statusRow.className = "tile-status-row";

    var led = document.createElement("span");
    led.className = statusLedClass(host.status);

    var statusText = document.createElement("span");
    statusText.className = "tile-status-text";
    statusText.textContent = statusShortText(host.status);

    statusRow.appendChild(led);
    statusRow.appendChild(statusText);
    meta.appendChild(nameEl);
    meta.appendChild(statusRow);

    var actionBtn = document.createElement("button");
    actionBtn.type = "button";
    actionBtn.className = "tile-action-btn";

    if (host.status === "ONLINE") {
      actionBtn.setAttribute("aria-label", "查看詳情");
      actionBtn.appendChild(createArrowNeSvg());
    } else if (host.status === "OFF") {
      actionBtn.className = "tile-action-btn is-power is-off";
      actionBtn.setAttribute("aria-label", "開機");
      actionBtn.appendChild(createPowerSvg());
      actionBtn.addEventListener("click", function (e) {
        e.stopPropagation();
        vibrate(60);
        var b = bridge();
        if (b && b.onPowerClick) {
          b.onPowerClick(host.id);
        }
      });
    } else if (host.status === "BOOTING") {
      actionBtn.className = "tile-action-btn is-power is-disabled";
      actionBtn.disabled = true;
      actionBtn.setAttribute("aria-label", "開機中");
      actionBtn.appendChild(createPowerSvg());
    } else {
      // WAITING_LOGIN or SHUTTING_DOWN
      actionBtn.className = "tile-action-btn is-disabled";
      actionBtn.disabled = true;
      actionBtn.setAttribute("aria-label", statusShortText(host.status));
      actionBtn.appendChild(createArrowNeSvg());
    }

    top.appendChild(meta);
    top.appendChild(actionBtn);

    // Bottom ring
    var bottom = document.createElement("div");
    bottom.className = "tile-bottom";
    var ringBuilt = buildTileRing(host);
    listTileRefs[host.id] = ringBuilt.ref;
    bottom.appendChild(ringBuilt.el);

    tile.appendChild(top);
    tile.appendChild(bottom);

    if (canOpenDetail) {
      tile.addEventListener("click", function () {
        var b = bridge();
        if (b && b.onSelectHost) {
          b.onSelectHost(host.id);
        }
      });
    }

    box.appendChild(tile);
    col.appendChild(box);
    return col;
  }

  function buildListErrorCard(host, errText) {
    var card = document.createElement("div");
    card.className = "error-card";

    var span = document.createElement("span");
    span.className = "error-card-text";
    span.textContent = (host.name || "主機") + "\u3000" + errText;

    var closeBtn = document.createElement("button");
    closeBtn.type = "button";
    closeBtn.className = "error-card-close";
    if (isPersistentAuthError(host)) {
      closeBtn.textContent = "重新掃描";
      closeBtn.addEventListener("click", function () {
        var b = bridge();
        if (b && b.onScanQrCode) {
          b.onScanQrCode("rescan", host.id);
        }
      });
    } else {
      closeBtn.textContent = "關閉";
      closeBtn.addEventListener("click", function () {
        dismissHostError(host.id);
      });
    }

    card.appendChild(span);
    card.appendChild(closeBtn);
    return card;
  }

  function renderListScreen(state) {
    var hosts = state.hosts || [];
    listTileRefs = {};
    hostGrid.innerHTML = "";

    if (hosts.length === 0) {
      hostGrid.classList.add("hidden");
      listEmpty.classList.remove("hidden");
      return;
    }

    listEmpty.classList.add("hidden");
    hostGrid.classList.remove("hidden");

    for (var i = 0; i < hosts.length; i += 2) {
      var row = document.createElement("div");
      row.className = "host-row";

      var first = hosts[i];
      row.appendChild(buildHostTile(first));

      var second = (i + 1 < hosts.length) ? hosts[i + 1] : null;
      if (second) {
        row.appendChild(buildHostTile(second));
      }

      hostGrid.appendChild(row);

      var firstErr = activeErrorForHost(first);
      if (firstErr) {
        hostGrid.appendChild(buildListErrorCard(first, firstErr));
      }
      if (second) {
        var secondErr = activeErrorForHost(second);
        if (secondErr) {
          hostGrid.appendChild(buildListErrorCard(second, secondErr));
        }
      }
    }
  }

  // ==================== 2. 主機詳情渲染 ====================
  function updateSegments(segNodes, pct, prevCount) {
    var active = Math.round(clamp(pct, 0, 100) / 5);
    if (active === prevCount) return prevCount;
    for (var i = 0; i < segNodes.length; i++) {
      segNodes[i].className = i < active ? "seg on" : "seg";
    }
    return active;
  }

  function updateDisksDom(disks) {
    if (!disks || !disks.length) {
      rowDisks.classList.add("hidden");
      return;
    }
    var valid = [];
    for (var i = 0; i < disks.length; i++) {
      var d = disks[i];
      if (d && d.name && isFiniteNum(d.usedGB) && isFiniteNum(d.totalGB) && d.totalGB > 0) {
        valid.push(d);
      }
    }
    if (!valid.length) {
      rowDisks.classList.add("hidden");
      return;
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

  function resetDetailMonitorCaches() {
    lastCpuSegCount = -1;
    lastGpuSegCount = -1;
    cachedDiskKey = "";
    cachedDiskNodes = [];
    detailHasMetrics = false;
    detailAuthErrorDismissed = false;
    disksList.innerHTML = "";
    cpuVal.textContent = "--";
    gpuVal.textContent = "--";
    cpuName.textContent = "";
    gpuName.textContent = "";
    updateSegments(cpuSegs, 0, -1);
    updateSegments(gpuSegs, 0, -1);
    hideAllSpecRows();
    panelSpecs.classList.remove("hidden");
    metricsEmptyHint.textContent = "讀取監控資料中…";
    metricsEmptyHint.classList.remove("hidden");
  }

  function renderDetailErrorCard(host) {
    if (isPersistentAuthError(host)) {
      detailErrorText.textContent = host.certMismatch ? CERT_MISMATCH_TEXT : API_KEY_INVALID_TEXT;
      btnDetailErrorClose.textContent = "重新掃描";
      detailErrorCard.classList.remove("hidden");
      return;
    }

    var hostErr = activeErrorForHost(host);
    var metrics = host ? metricsByHost[host.id] : null;
    var authErr = (!detailAuthErrorDismissed && metrics && metrics.state === "unauthorized")
      ? (metrics.message || API_KEY_INVALID_TEXT)
      : "";

    var msg = hostErr || authErr;
    if (!msg) {
      detailErrorCard.classList.add("hidden");
      detailErrorText.textContent = "";
      return;
    }

    btnDetailErrorClose.textContent = "關閉";
    detailErrorText.textContent = msg;
    detailErrorCard.classList.remove("hidden");
  }

  function renderDetailMetrics(host) {
    if (!host) return;
    if (isPersistentAuthError(host)) {
      if (!detailHasMetrics) {
        hideAllSpecRows();
        panelSpecs.classList.add("hidden");
      }
      renderDetailErrorCard(host);
      return;
    }

    panelSpecs.classList.remove("hidden");
    var payload = metricsByHost[host.id];
    if (!payload || payload.state === "idle") {
      if (!detailHasMetrics) {
        hideAllSpecRows();
        metricsEmptyHint.textContent = "讀取監控資料中…";
        metricsEmptyHint.classList.remove("hidden");
      }
      renderDetailErrorCard(host);
      return;
    }

    if (payload.state === "unauthorized") {
      if (!detailHasMetrics) {
        hideAllSpecRows();
        metricsEmptyHint.textContent = payload.message || API_KEY_INVALID_TEXT;
        metricsEmptyHint.classList.remove("hidden");
      }
      renderDetailErrorCard(host);
      return;
    }

    if (payload.state === "unavailable") {
      if (!detailHasMetrics) {
        hideAllSpecRows();
        metricsEmptyHint.textContent = payload.message || "暫無資料";
        metricsEmptyHint.classList.remove("hidden");
      }
      renderDetailErrorCard(host);
      return;
    }

    if (payload.state !== "ok" || !payload.data) {
      return;
    }

    detailHasMetrics = true;
    detailAuthErrorDismissed = false;
    metricsEmptyHint.classList.add("hidden");

    var d = payload.data;

    // CPU
    var hasCpu = !!(d.cpu && (isFiniteNum(d.cpu.usage) || d.cpu.name));
    if (hasCpu) {
      blockCpu.classList.remove("hidden");
      cpuName.textContent = d.cpu.name || "";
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

    // GPU
    var g = d.gpu;
    var hasGpu = !!(g && (isFiniteNum(g.usage) || g.name));
    if (hasGpu) {
      blockGpu.classList.remove("hidden");
      gpuName.textContent = g.name || "";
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

    if (hasCpu && hasGpu) {
      computeDivider.classList.remove("hidden");
    } else {
      computeDivider.classList.add("hidden");
    }

    // Memory
    if (d.mem && isFiniteNum(d.mem.usedMB) && isFiniteNum(d.mem.totalMB) && d.mem.totalMB > 0) {
      rowMem.classList.remove("hidden");
      valMem.textContent = formatMbToGb(d.mem.usedMB) + " / " + formatMbToGb(d.mem.totalMB) + " GB";
    } else {
      rowMem.classList.add("hidden");
    }

    // VRAM
    if (g && isFiniteNum(g.vramUsedMB) && isFiniteNum(g.vramTotalMB) && g.vramTotalMB > 0) {
      rowVram.classList.remove("hidden");
      valVram.textContent = formatMbToGb(g.vramUsedMB) + " / " + formatMbToGb(g.vramTotalMB) + " GB";
    } else {
      rowVram.classList.add("hidden");
    }

    // Disks
    updateDisksDom(d.disks);

    // Network
    if (d.net && isFiniteNum(d.net.rxKBps) && isFiniteNum(d.net.txKBps)) {
      rowNet.classList.remove("hidden");
      valNet.textContent = formatRate(Math.max(0, d.net.rxKBps)) + " / " + formatRate(Math.max(0, d.net.txKBps));
    } else {
      rowNet.classList.add("hidden");
    }

    // Uptime
    if (isFiniteNum(d.uptimeSec)) {
      rowUptime.classList.remove("hidden");
      valUptime.textContent = formatUptime(d.uptimeSec);
    } else {
      rowUptime.classList.add("hidden");
    }

    refreshLastVisibleSpecRow();
    renderDetailErrorCard(host);
    syncAllScrollFades();
  }

  function renderDetailScreen(state) {
    var host = selectedHost();
    if (!host) return;

    var hostSwitched = lastDetailHostId !== host.id || lastScreen !== "DETAIL";
    if (hostSwitched) {
      lastDetailHostId = host.id;
      closeAllSheets();
      cancelHoldShutdown();
      resetDetailMonitorCaches();
    }

    var multi = (state.hosts || []).length >= 2;
    if (multi) {
      detailHostChevron.classList.remove("hidden");
      btnHostSwitcher.classList.remove("is-static");
      btnHostSwitcher.disabled = false;
    } else {
      detailHostChevron.classList.add("hidden");
      btnHostSwitcher.classList.add("is-static");
      btnHostSwitcher.disabled = true;
    }

    detailHostName.textContent = host.name || "Windows 主機";
    detailHostIp.textContent = host.resolvedIpDisplay || "尚未解析";

    var st = host.status;
    if (st === "ONLINE" || st === "SHUTTING_DOWN") {
      detailPowerStage.classList.add("hidden");
      detailMonitorStage.classList.remove("hidden");
      detailHoldWrap.classList.remove("hidden");

      if (st === "SHUTTING_DOWN") {
        cancelHoldShutdown();
        detailMonitorStage.classList.add("is-dimmed");
        btnHoldShutdown.classList.add("is-disabled");
        btnHoldShutdown.disabled = true;
        holdBtnLabel.textContent = "關機中…";
        detailStatusLed.className = "led led-red led-blink";
        detailStatusText.textContent = "關機中";
      } else if (isPersistentAuthError(host)) {
        cancelHoldShutdown();
        detailMonitorStage.classList.remove("is-dimmed");
        btnHoldShutdown.classList.add("is-disabled");
        btnHoldShutdown.disabled = true;
        holdBtnLabel.textContent = "長按關機";
        detailStatusLed.className = "led led-green";
        detailStatusText.textContent = "已開機";
      } else {
        detailMonitorStage.classList.remove("is-dimmed");
        btnHoldShutdown.classList.remove("is-disabled");
        btnHoldShutdown.disabled = false;
        holdBtnLabel.textContent = "長按關機";
        detailStatusLed.className = "led led-green";
        detailStatusText.textContent = "已開機";
      }

      renderDetailMetrics(host);
    } else {
      cancelHoldShutdown();
      detailMonitorStage.classList.add("hidden");
      detailHoldWrap.classList.add("hidden");
      detailPowerStage.classList.remove("hidden");

      if (st === "OFF") {
        detailBootRing.classList.add("hidden");
        btnDetailPower.classList.remove("is-disabled");
        btnDetailPower.disabled = false;
        detailPowerCaption.classList.add("hidden");
        detailStatusLed.className = "led led-red";
        detailStatusText.textContent = "關機";
      } else if (st === "BOOTING") {
        detailBootRing.classList.remove("hidden");
        updateSegmentedRing(detailBootSegs, host.transitionElapsedSec, host.bootTimeoutSec);
        btnDetailPower.classList.add("is-disabled");
        btnDetailPower.disabled = true;
        detailPowerCaption.classList.add("hidden");
        detailStatusLed.className = "led led-green led-blink";
        detailStatusText.textContent = "開機中\u3000" + formatMmSs(host.transitionElapsedSec);
      } else {
        // WAITING_LOGIN
        detailBootRing.classList.add("hidden");
        btnDetailPower.classList.add("is-disabled");
        btnDetailPower.disabled = true;
        detailPowerCaption.classList.remove("hidden");
        detailStatusLed.className = "led led-green";
        detailStatusText.textContent = "已開機・等待登入";
      }

      renderDetailErrorCard(host);
    }
  }

  // ==================== API Key 控制元件（設定頁與新增頁共用邏輯） ====================
  function splitApiKeyMask(val) {
    var trimmed = (val || "").trim();
    if (!trimmed) return { dots: "", tail: "" };
    var tail = trimmed.length <= 4 ? trimmed : trimmed.slice(-4);
    var dotCount = trimmed.length <= 4 ? 5 : 9;
    var dots = "";
    for (var i = 0; i < dotCount; i++) {
      dots += "\u2022";
    }
    return { dots: dots, tail: tail };
  }

  function createApiKeyWidget(cfg) {
    var state = {
      visible: false,
      editing: false,
      copyTimer: null
    };

    function render() {
      var val = cfg.input.value.trim();
      var hasVal = val.length > 0;

      if (cfg.plainWhenEmpty && !hasVal && !state.editing && !state.visible) {
        cfg.pill.className = "apikey-pill apikey-pill-plain";
        if (cfg.rowEl) cfg.rowEl.classList.remove("form-row-apikey-pill");
        cfg.masked.classList.add("hidden");
        cfg.input.classList.remove("hidden");
        cfg.btnEye.classList.add("hidden");
        cfg.btnCopy.classList.add("hidden");
        return;
      }

      if (cfg.rowEl) cfg.rowEl.classList.add("form-row-apikey-pill");
      cfg.btnEye.classList.remove("hidden");
      cfg.btnCopy.classList.remove("hidden");

      if (state.visible || state.editing || !hasVal) {
        cfg.pill.className = "apikey-pill is-editing";
        cfg.masked.classList.add("hidden");
        cfg.input.classList.remove("hidden");
      } else {
        cfg.pill.className = "apikey-pill";
        cfg.input.classList.add("hidden");
        var parts = splitApiKeyMask(val);
        cfg.dotsEl.textContent = parts.dots;
        cfg.tailEl.textContent = parts.tail;
        cfg.masked.classList.remove("hidden");
      }

      if (state.visible) {
        cfg.eyeOpen.classList.add("hidden");
        cfg.eyeOff.classList.remove("hidden");
      } else {
        cfg.eyeOpen.classList.remove("hidden");
        cfg.eyeOff.classList.add("hidden");
      }
    }

    cfg.pill.addEventListener("click", function () {
      if (!state.editing && !state.visible) {
        state.editing = true;
        render();
        cfg.input.focus();
      }
    });

    cfg.input.addEventListener("focus", function () {
      state.editing = true;
      render();
    });

    cfg.input.addEventListener("blur", function () {
      state.editing = false;
      render();
      if (cfg.onChange) cfg.onChange();
    });

    cfg.input.addEventListener("input", function () {
      if (cfg.onChange) cfg.onChange();
    });

    cfg.btnEye.addEventListener("click", function () {
      state.visible = !state.visible;
      render();
    });

    cfg.btnCopy.addEventListener("click", function () {
      var val = cfg.input.value.trim();
      if (!val) return;
      var b = bridge();
      if (b && b.copyToClipboard) {
        b.copyToClipboard(val);
      }
      if (state.copyTimer !== null) {
        clearTimeout(state.copyTimer);
      }
      cfg.iconCopy.classList.add("hidden");
      cfg.iconCheck.classList.remove("hidden");
      showToast("已複製");
      state.copyTimer = setTimeout(function () {
        cfg.iconCheck.classList.add("hidden");
        cfg.iconCopy.classList.remove("hidden");
        state.copyTimer = null;
      }, 1500);
    });

    return {
      reset: function (value) {
        cfg.input.value = value || "";
        state.visible = false;
        state.editing = false;
        if (state.copyTimer !== null) {
          clearTimeout(state.copyTimer);
          state.copyTimer = null;
        }
        cfg.iconCheck.classList.add("hidden");
        cfg.iconCopy.classList.remove("hidden");
        render();
      },
      render: render
    };
  }

  var setApiKeyWidget = createApiKeyWidget({
    pill: setApiKeyPill,
    masked: setApiKeyMasked,
    dotsEl: setApiKeyDots,
    tailEl: setApiKeyTail,
    input: setApiKey,
    btnEye: setBtnEye,
    eyeOpen: setEyeOpen,
    eyeOff: setEyeOff,
    btnCopy: setBtnCopy,
    iconCopy: setIconCopy,
    iconCheck: setIconCheck,
    plainWhenEmpty: false
  });

  var addApiKeyWidget = createApiKeyWidget({
    rowEl: addRowApiKey,
    pill: addApiKeyPill,
    masked: addApiKeyMasked,
    dotsEl: addApiKeyDots,
    tailEl: addApiKeyTail,
    input: addApiKey,
    btnEye: addBtnEye,
    eyeOpen: addEyeOpen,
    eyeOff: addEyeOff,
    btnCopy: addBtnCopy,
    iconCopy: addIconCopy,
    iconCheck: addIconCheck,
    plainWhenEmpty: true,
    onChange: function () {
      validateAddForm(false);
    }
  });

  // ==================== 3. 主機設定渲染與驗證 ====================
  function setFieldError(el, msg) {
    var row = el.parentNode;
    if (msg) {
      el.textContent = msg;
      el.classList.remove("hidden");
      if (row && row.classList) row.classList.add("has-error");
    } else {
      el.textContent = "";
      el.classList.add("hidden");
      if (row && row.classList) row.classList.remove("has-error");
    }
  }

  function clearSettingsErrors() {
    setFieldError(setErrName, "");
    setFieldError(setErrMac, "");
    setFieldError(setErrApiKey, "");
    setFieldError(setErrFixedIp, "");
    setFieldError(setErrBroadcast, "");
    setFieldError(setErrTimeout, "");
    settingsErrorCard.classList.add("hidden");
    settingsErrorText.textContent = "";
  }

  function setAdvancedOpen(open) {
    advancedExpanded = !!open;
    if (advancedExpanded) {
      advPanel.classList.add("is-open");
      advBody.classList.remove("hidden");
    } else {
      advPanel.classList.remove("is-open");
      advBody.classList.add("hidden");
    }
  }

  function renderSettingsScreen(state) {
    var host = selectedHost();
    if (!host) return;

    var entering = lastScreen !== "SETTINGS" || lastSettingsHostId !== host.id;
    if (entering) {
      lastSettingsHostId = host.id;
      pendingSettingsCertSha256 = "";
      setName.value = host.name || "";
      setMac.value = host.mac || "";
      setApiKeyWidget.reset(host.apiKey || "");
      setFixedIp.value = host.fixedIp || "";
      setBroadcast.value = host.broadcastOverride || "";
      setTimeoutInput.value = String(host.bootTimeoutSec || 90);
      clearSettingsErrors();
      setAdvancedOpen(false);
    }

    if (host.hasCertPin) {
      settingsHttpsHint.classList.add("hidden");
    } else {
      settingsHttpsHint.classList.remove("hidden");
    }

    settingsTitle.textContent = host.name || "主機設定";
    diagIp.textContent = host.resolvedIpDisplay || "尚未解析";
    diagPing.textContent = host.lastPingText || "尚未探測";
    diagHealth.textContent = host.lastHealthResultText || "尚未探測";
  }

  function validateAndSaveSettings() {
    var host = selectedHost();
    if (!host) return;

    var name = setName.value.trim();
    var mac = setMac.value.trim();
    var apiKey = setApiKey.value.trim();
    var fixedIp = setFixedIp.value.trim();
    var broadcast = setBroadcast.value.trim();
    var timeoutRaw = parseInt(setTimeoutInput.value.trim(), 10);

    var ok = true;

    if (!name) {
      setFieldError(setErrName, "請輸入主機名稱");
      ok = false;
    } else {
      setFieldError(setErrName, "");
    }

    if (!mac) {
      setFieldError(setErrMac, "請輸入 MAC 位址");
      ok = false;
    } else if (!isValidMac(mac)) {
      setFieldError(setErrMac, "MAC 位址格式不正確");
      ok = false;
    } else {
      setFieldError(setErrMac, "");
    }

    if (!apiKey) {
      setFieldError(setErrApiKey, "請輸入 API Key");
      ok = false;
    } else {
      setFieldError(setErrApiKey, "");
    }

    if (fixedIp && !isValidIpv4(fixedIp)) {
      setFieldError(setErrFixedIp, "固定 IP 格式不正確");
      ok = false;
    } else {
      setFieldError(setErrFixedIp, "");
    }

    if (broadcast && !isValidIpv4(broadcast)) {
      setFieldError(setErrBroadcast, "廣播位址格式不正確");
      ok = false;
    } else {
      setFieldError(setErrBroadcast, "");
    }

    if (isNaN(timeoutRaw) || timeoutRaw < 10 || timeoutRaw > 600) {
      setFieldError(setErrTimeout, "開機逾時需介於 10 到 600 秒");
      ok = false;
    } else {
      setFieldError(setErrTimeout, "");
    }

    if (!ok) return;

    var payload = JSON.stringify({
      name: name,
      mac: normalizeMac(mac),
      fixedIp: fixedIp,
      broadcastOverride: broadcast,
      apiKey: apiKey,
      certSha256: pendingSettingsCertSha256,
      bootTimeoutSec: timeoutRaw
    });

    var b = bridge();
    if (b && b.onSaveHost) {
      b.onSaveHost(host.id, payload);
    }
    if (b && b.onNavigateBack) {
      b.onNavigateBack();
    }
  }

  // ==================== 4. 新增主機渲染與驗證 ====================
  function clearAddErrors() {
    setFieldError(addErrName, "");
    setFieldError(addErrMac, "");
    setFieldError(addErrApiKey, "");
    setFieldError(addErrFixedIp, "");
    setFieldError(addErrBroadcast, "");
    setFieldError(addErrTimeout, "");
    addErrorCard.classList.add("hidden");
    addErrorText.textContent = "";
  }

  function resetAddForm() {
    pendingAddCertSha256 = "";
    addName.value = "";
    addMac.value = "";
    addApiKeyWidget.reset("");
    addFixedIp.value = "";
    addBroadcast.value = "";
    addTimeoutInput.value = "90";
    clearAddErrors();
    btnAddSubmit.disabled = true;
  }

  function validateAddForm(showMissingRequired) {
    var name = addName.value.trim();
    var mac = addMac.value.trim();
    var apiKey = addApiKey.value.trim();
    var fixedIp = addFixedIp.value.trim();
    var broadcast = addBroadcast.value.trim();
    var timeoutStr = addTimeoutInput.value.trim();
    var timeoutVal = parseInt(timeoutStr, 10);

    var valid = true;

    if (!name) {
      valid = false;
      setFieldError(addErrName, showMissingRequired ? "請輸入主機名稱" : "");
    } else {
      setFieldError(addErrName, "");
    }

    if (!mac) {
      valid = false;
      setFieldError(addErrMac, showMissingRequired ? "請輸入 MAC 位址" : "");
    } else if (!isValidMac(mac)) {
      valid = false;
      setFieldError(addErrMac, "MAC 位址格式不正確");
    } else {
      setFieldError(addErrMac, "");
    }

    if (!apiKey) {
      valid = false;
      setFieldError(addErrApiKey, showMissingRequired ? "請輸入 API Key" : "");
    } else {
      setFieldError(addErrApiKey, "");
    }

    if (fixedIp && !isValidIpv4(fixedIp)) {
      valid = false;
      setFieldError(addErrFixedIp, "固定 IP 格式不正確");
    } else {
      setFieldError(addErrFixedIp, "");
    }

    if (broadcast && !isValidIpv4(broadcast)) {
      valid = false;
      setFieldError(addErrBroadcast, "廣播位址格式不正確");
    } else {
      setFieldError(addErrBroadcast, "");
    }

    if (!timeoutStr || isNaN(timeoutVal) || timeoutVal < 10 || timeoutVal > 600) {
      valid = false;
      setFieldError(addErrTimeout, "開機逾時需介於 10 到 600 秒");
    } else {
      setFieldError(addErrTimeout, "");
    }

    btnAddSubmit.disabled = !valid;
    return valid;
  }

  function renderAddScreen() {
    if (lastScreen !== "ADD_HOST") {
      resetAddForm();
    }
  }

  function submitAddHost() {
    if (!validateAddForm(true)) return;
    var payload = JSON.stringify({
      name: addName.value.trim(),
      mac: normalizeMac(addMac.value.trim()),
      fixedIp: addFixedIp.value.trim(),
      broadcastOverride: addBroadcast.value.trim(),
      apiKey: addApiKey.value.trim(),
      certSha256: pendingAddCertSha256,
      bootTimeoutSec: parseInt(addTimeoutInput.value.trim(), 10)
    });
    var b = bridge();
    if (b && b.onAddHost) {
      b.onAddHost(payload);
    }
  }

  // ==================== 底部面板 ====================
  function openSwitchSheet() {
    if (!appState || !appState.hosts || appState.hosts.length < 2) return;
    closeAllSheets();
    var cur = selectedHost();
    sheetSwitchList.innerHTML = "";

    for (var i = 0; i < appState.hosts.length; i++) {
      (function (h) {
        var row = document.createElement("button");
        row.type = "button";
        row.className = "sheet-host-row";

        var left = document.createElement("span");
        left.className = "sheet-host-left";

        var led = document.createElement("span");
        led.className = statusLedClass(h.status);

        var name = document.createElement("span");
        name.className = "sheet-host-name";
        name.textContent = h.name || "Windows 主機";

        var st = document.createElement("span");
        st.className = "sheet-host-status";
        st.textContent = statusShortText(h.status);

        left.appendChild(led);
        left.appendChild(name);
        left.appendChild(st);
        row.appendChild(left);

        if (cur && cur.id === h.id) {
          row.appendChild(createCheckSvg());
        }

        if (h.status === "ONLINE") {
          row.addEventListener("click", function () {
            closeAllSheets();
            var b = bridge();
            if (b && b.onSelectHost) {
              b.onSelectHost(h.id);
            }
          });
        } else {
          row.disabled = true;
          row.className = "sheet-host-row is-disabled";
        }

        sheetSwitchList.appendChild(row);
      })(appState.hosts[i]);
    }

    sheetSwitchMask.classList.remove("hidden");
  }

  function openShutdownSheet() {
    closeAllSheets();
    sheetShutdownMask.classList.remove("hidden");
  }

  function openDeleteSheet() {
    closeAllSheets();
    var host = selectedHost();
    var name = host && host.name ? host.name : "此主機";
    sheetDeleteTitle.textContent = "刪除「" + name + "」？";
    sheetDeleteMask.classList.remove("hidden");
  }

  function closeAllSheets() {
    sheetSwitchMask.classList.add("hidden");
    sheetShutdownMask.classList.add("hidden");
    sheetDeleteMask.classList.add("hidden");
  }

  // ==================== 詳細畫面互動：OFF 開機 & ONLINE 長按 2 秒關機 ====================
  function onDetailPowerStart() {
    var host = selectedHost();
    if (!host || host.status !== "OFF") return;
    btnDetailPower.classList.add("pressed");
  }

  function onDetailPowerEnd(cancelled) {
    btnDetailPower.classList.remove("pressed");
    var host = selectedHost();
    if (cancelled || !host || host.status !== "OFF") return;
    vibrate(60);
    var b = bridge();
    if (b && b.onPowerClick) {
      b.onPowerClick(host.id);
    }
  }

  btnDetailPower.addEventListener("touchstart", function (e) {
    e.preventDefault();
    powerTouchActive = true;
    onDetailPowerStart();
  }, false);

  btnDetailPower.addEventListener("touchend", function (e) {
    e.preventDefault();
    onDetailPowerEnd(false);
    setTimeout(function () { powerTouchActive = false; }, 250);
  }, false);

  btnDetailPower.addEventListener("touchcancel", function () {
    onDetailPowerEnd(true);
    powerTouchActive = false;
  }, false);

  btnDetailPower.addEventListener("mousedown", function () {
    if (powerTouchActive) return;
    onDetailPowerStart();
  }, false);

  btnDetailPower.addEventListener("mouseup", function () {
    if (powerTouchActive) return;
    onDetailPowerEnd(false);
  }, false);

  btnDetailPower.addEventListener("mouseleave", function () {
    if (powerTouchActive) return;
    onDetailPowerEnd(true);
  }, false);

  function cancelHoldShutdown() {
    if (holdTimer !== null) {
      clearInterval(holdTimer);
      holdTimer = null;
    }
    holdFill.style.width = "0%";
  }

  function startHoldShutdown() {
    var host = selectedHost();
    if (!host || host.status !== "ONLINE" || btnHoldShutdown.disabled) return;
    cancelHoldShutdown();
    holdStart = Date.now();
    holdTimer = setInterval(function () {
      var elapsed = Date.now() - holdStart;
      var pct = clamp(elapsed / HOLD_MS * 100, 0, 100);
      holdFill.style.width = pct.toFixed(1) + "%";
      if (elapsed >= HOLD_MS) {
        cancelHoldShutdown();
        vibrate(65);
        openShutdownSheet();
      }
    }, 25);
  }

  btnHoldShutdown.addEventListener("touchstart", function (e) {
    e.preventDefault();
    holdTouchActive = true;
    startHoldShutdown();
  }, false);

  btnHoldShutdown.addEventListener("touchend", function (e) {
    e.preventDefault();
    cancelHoldShutdown();
    setTimeout(function () { holdTouchActive = false; }, 250);
  }, false);

  btnHoldShutdown.addEventListener("touchcancel", function () {
    cancelHoldShutdown();
    holdTouchActive = false;
  }, false);

  btnHoldShutdown.addEventListener("mousedown", function () {
    if (holdTouchActive) return;
    startHoldShutdown();
  }, false);

  btnHoldShutdown.addEventListener("mouseup", function () {
    if (holdTouchActive) return;
    cancelHoldShutdown();
  }, false);

  btnHoldShutdown.addEventListener("mouseleave", function () {
    if (holdTouchActive) return;
    cancelHoldShutdown();
  }, false);

  // ==================== 捲動邊緣柔化指示（避免頁首／頁尾方形硬切） ====================
  var scrollPairs = [
    { screen: viewList, body: viewList.querySelector(".screen-body") },
    { screen: viewDetail, body: viewDetail.querySelector(".screen-body") },
    { screen: viewSettings, body: viewSettings.querySelector(".screen-body") },
    { screen: viewAdd, body: viewAdd.querySelector(".screen-body") }
  ];

  function updatePairScrollFade(pair) {
    if (!pair || !pair.screen || !pair.body) return;
    if (pair.screen.classList.contains("hidden")) return;
    var el = pair.body;
    var hasTop = el.scrollTop > 2;
    var hasBottom = (el.scrollHeight - el.clientHeight - el.scrollTop) > 4;
    if (hasTop) {
      pair.screen.classList.add("has-scroll-top");
    } else {
      pair.screen.classList.remove("has-scroll-top");
    }
    if (hasBottom) {
      pair.screen.classList.add("has-scroll-bottom");
    } else {
      pair.screen.classList.remove("has-scroll-bottom");
    }
  }

  function syncAllScrollFades() {
    for (var i = 0; i < scrollPairs.length; i++) {
      updatePairScrollFade(scrollPairs[i]);
    }
  }

  for (var si = 0; si < scrollPairs.length; si++) {
    (function (pair) {
      if (pair.body) {
        pair.body.addEventListener("scroll", function () {
          updatePairScrollFade(pair);
        }, false);
      }
    })(scrollPairs[si]);
  }

  // ==================== 畫面切換與主渲染 ====================
  function showOnlyScreen(screenName) {
    viewList.classList.add("hidden");
    viewDetail.classList.add("hidden");
    viewSettings.classList.add("hidden");
    viewAdd.classList.add("hidden");

    if (screenName === "DETAIL") {
      viewDetail.classList.remove("hidden");
    } else if (screenName === "SETTINGS") {
      viewSettings.classList.remove("hidden");
    } else if (screenName === "ADD_HOST") {
      viewAdd.classList.remove("hidden");
    } else {
      viewList.classList.remove("hidden");
    }
  }

  function renderCurrentView() {
    if (!appState) return;
    var screen = appState.screen || "LIST";
    if (screen !== lastScreen) {
      closeAllSheets();
      cancelHoldShutdown();
    }

    showOnlyScreen(screen);

    var wifiDown = appState.wifiConnected === false;
    if (listWifiWarning) {
      if (wifiDown) listWifiWarning.classList.remove("hidden");
      else listWifiWarning.classList.add("hidden");
    }
    if (detailWifiWarning) {
      if (wifiDown) detailWifiWarning.classList.remove("hidden");
      else detailWifiWarning.classList.add("hidden");
    }

    if (screen === "DETAIL") {
      renderDetailScreen(appState);
    } else if (screen === "SETTINGS") {
      renderSettingsScreen(appState);
    } else if (screen === "ADD_HOST") {
      renderAddScreen();
    } else {
      renderListScreen(appState);
    }

    lastScreen = screen;
    syncAllScrollFades();
  }

  // ==================== 綁定靜態事件 ====================
  var btnListReload = document.getElementById("btn-list-reload");
  var reloadSpinTimer = null;
  if (btnListReload) {
    btnListReload.addEventListener("click", function () {
      btnListReload.classList.remove("is-spinning");
      void btnListReload.offsetWidth;
      btnListReload.classList.add("is-spinning");
      if (reloadSpinTimer) {
        clearTimeout(reloadSpinTimer);
      }
      reloadSpinTimer = setTimeout(function () {
        btnListReload.classList.remove("is-spinning");
        reloadSpinTimer = null;
      }, 520);
      var b = bridge();
      if (b && b.onRefreshAll) b.onRefreshAll();
    });
  }

  document.getElementById("btn-list-add").addEventListener("click", function () {
    var b = bridge();
    if (b && b.onOpenAddHost) b.onOpenAddHost();
  });

  document.getElementById("btn-empty-add").addEventListener("click", function () {
    var b = bridge();
    if (b && b.onOpenAddHost) b.onOpenAddHost();
  });

  btnDetailBack.addEventListener("click", function () {
    var b = bridge();
    if (b && b.onOpenList) b.onOpenList();
  });

  btnHostSwitcher.addEventListener("click", function () {
    if (appState && appState.hosts && appState.hosts.length >= 2) {
      openSwitchSheet();
    }
  });

  btnDetailSettings.addEventListener("click", function () {
    var host = selectedHost();
    var b = bridge();
    if (host && b && b.onOpenSettings) {
      b.onOpenSettings(host.id);
    }
  });

  btnDetailErrorClose.addEventListener("click", function () {
    var host = selectedHost();
    if (!host) return;
    if (isPersistentAuthError(host)) {
      var b = bridge();
      if (b && b.onScanQrCode) {
        b.onScanQrCode("rescan", host.id);
      }
      return;
    }
    if (activeErrorForHost(host)) {
      dismissHostError(host.id);
    } else {
      detailAuthErrorDismissed = true;
      renderDetailErrorCard(host);
    }
  });

  document.getElementById("btn-settings-back").addEventListener("click", function () {
    var b = bridge();
    if (b && b.onNavigateBack) b.onNavigateBack();
  });

  document.getElementById("btn-settings-save").addEventListener("click", function () {
    validateAndSaveSettings();
  });

  document.getElementById("btn-settings-rescan").addEventListener("click", function () {
    var host = selectedHost();
    var b = bridge();
    if (host && b && b.onScanQrCode) {
      b.onScanQrCode("rescan", host.id);
    }
  });

  document.getElementById("btn-settings-error-close").addEventListener("click", function () {
    settingsErrorCard.classList.add("hidden");
    settingsErrorText.textContent = "";
  });

  document.getElementById("btn-toggle-adv").addEventListener("click", function () {
    setAdvancedOpen(!advancedExpanded);
    syncAllScrollFades();
  });

  document.getElementById("btn-delete-host").addEventListener("click", function () {
    openDeleteSheet();
  });

  document.getElementById("btn-add-back").addEventListener("click", function () {
    var b = bridge();
    if (b && b.onNavigateBack) b.onNavigateBack();
  });

  document.getElementById("btn-add-scan").addEventListener("click", function () {
    var b = bridge();
    if (b && b.onScanQrCode) {
      b.onScanQrCode("add", "");
    }
  });

  document.getElementById("btn-add-error-close").addEventListener("click", function () {
    addErrorCard.classList.add("hidden");
    addErrorText.textContent = "";
  });

  btnAddSubmit.addEventListener("click", function () {
    submitAddHost();
  });

  // Add Host live validation
  var addInputs = [addName, addMac, addFixedIp, addBroadcast, addTimeoutInput];
  for (var ai = 0; ai < addInputs.length; ai++) {
    addInputs[ai].addEventListener("input", function () {
      validateAddForm(false);
    });
    addInputs[ai].addEventListener("blur", function () {
      validateAddForm(false);
    });
  }

  // Bottom sheet dismiss & actions
  sheetSwitchMask.addEventListener("click", function (e) {
    if (e.target === sheetSwitchMask) closeAllSheets();
  });

  sheetShutdownMask.addEventListener("click", function (e) {
    if (e.target === sheetShutdownMask) closeAllSheets();
  });

  document.getElementById("btn-shutdown-cancel").addEventListener("click", function () {
    closeAllSheets();
  });

  document.getElementById("btn-shutdown-confirm").addEventListener("click", function () {
    closeAllSheets();
    var host = selectedHost();
    var b = bridge();
    if (host && b && b.onConfirmShutdown) {
      b.onConfirmShutdown(host.id);
    }
  });

  sheetDeleteMask.addEventListener("click", function (e) {
    if (e.target === sheetDeleteMask) closeAllSheets();
  });

  document.getElementById("btn-delete-cancel").addEventListener("click", function () {
    closeAllSheets();
  });

  document.getElementById("btn-delete-confirm").addEventListener("click", function () {
    closeAllSheets();
    var host = selectedHost();
    var b = bridge();
    if (host && b && b.onDeleteHost) {
      b.onDeleteHost(host.id);
    }
  });

  // ==================== Kotlin -> JS 公開介面 ====================
  window.renderAppState = function (state) {
    if (!state) return;
    appState = state;
    syncHostErrorTimers(state.hosts || []);
    renderCurrentView();

    if (state.toast && state.toastSeq !== lastToastSeq) {
      lastToastSeq = state.toastSeq;
      showToast(state.toast);
    }
  };

  window.onHostMetrics = function (metricsMap) {
    if (!metricsMap) return;
    metricsByHost = metricsMap;

    if (!appState) return;
    if (appState.screen === "LIST") {
      for (var hostId in listTileRefs) {
        if (listTileRefs.hasOwnProperty(hostId)) {
          applyTileCpuRing(listTileRefs[hostId], hostId);
        }
      }
    } else if (appState.screen === "DETAIL") {
      var host = selectedHost();
      if (host && (host.status === "ONLINE" || host.status === "SHUTTING_DOWN")) {
        renderDetailMetrics(host);
      }
    }
  };

  window.onQrScanned = function (res) {
    if (!res) return;

    if (res.mode === "rescan") {
      var host = findHostById(res.hostId) || selectedHost();
      if (!host) return;
      var scannedMac = res.mac ? normalizeMac(res.mac) : null;
      var currentMac = normalizeMac(host.mac);

      if (scannedMac && currentMac && scannedMac !== currentMac) {
        if (appState && appState.screen === "SETTINGS") {
          settingsErrorText.textContent = "這個 QR Code 屬於另一台主機";
          settingsErrorCard.classList.remove("hidden");
        } else {
          showToast("這個 QR Code 屬於另一台主機");
        }
        return;
      }

      settingsErrorCard.classList.add("hidden");
      settingsErrorText.textContent = "";

      var nextName = (res.hostname && res.hostname.trim()) ? res.hostname.trim() : (host.name || "Windows 主機");
      var nextApiKey = (res.apiKey && res.apiKey.trim()) ? res.apiKey.trim() : (host.apiKey || "");
      var nextCertSha256 = (res.certSha256 && res.certSha256.trim()) ? res.certSha256.trim() : "";
      var onSettings = !!(appState && appState.screen === "SETTINGS");
      var nextFixedIp = onSettings ? setFixedIp.value.trim() : (host.fixedIp || "");
      var nextBroadcast = onSettings ? setBroadcast.value.trim() : (host.broadcastOverride || "");
      var parsedTimeout = onSettings ? parseInt(setTimeoutInput.value.trim(), 10) : (host.bootTimeoutSec || 90);
      var nextTimeout = (isNaN(parsedTimeout) || parsedTimeout < 10 || parsedTimeout > 600)
        ? (host.bootTimeoutSec || 90)
        : parsedTimeout;

      if (onSettings) {
        pendingSettingsCertSha256 = nextCertSha256;
        setName.value = nextName;
        setApiKeyWidget.reset(nextApiKey);
      }

      if (nextApiKey) {
        var savePayload = JSON.stringify({
          name: nextName,
          mac: currentMac || scannedMac || host.mac,
          fixedIp: nextFixedIp,
          broadcastOverride: nextBroadcast,
          apiKey: nextApiKey,
          certSha256: nextCertSha256,
          bootTimeoutSec: nextTimeout
        });
        var rb = bridge();
        if (rb && rb.onSaveHost) {
          rb.onSaveHost(host.id, savePayload);
        }
      }
      return;
    }

    // mode === "add"
    var scannedCertSha256 = (res.certSha256 && res.certSha256.trim()) ? res.certSha256.trim() : "";
    var existing = res.mac ? findHostByMac(res.mac) : null;
    if (existing) {
      var updatePayload = JSON.stringify({
        name: (res.hostname && res.hostname.trim()) ? res.hostname.trim() : existing.name,
        mac: normalizeMac(res.mac) || existing.mac,
        fixedIp: existing.fixedIp || "",
        broadcastOverride: existing.broadcastOverride || "",
        apiKey: res.apiKey || existing.apiKey || "",
        certSha256: scannedCertSha256,
        bootTimeoutSec: existing.bootTimeoutSec || 90
      });
      var b = bridge();
      if (b && b.onAddHost) {
        b.onAddHost(updatePayload);
      }
      return;
    }

    addErrorCard.classList.add("hidden");
    addErrorText.textContent = "";
    pendingAddCertSha256 = scannedCertSha256;
    if (res.hostname) {
      addName.value = res.hostname;
    }
    if (res.mac) {
      addMac.value = normalizeMac(res.mac) || res.mac;
    }
    if (res.apiKey) {
      addApiKeyWidget.reset(res.apiKey);
    }
    validateAddForm(false);
  };

  window.onQrScanError = function (msg) {
    var text = msg || "QR Code 無法辨識為配對資訊";
    if (appState && appState.screen === "SETTINGS") {
      settingsErrorText.textContent = text;
      settingsErrorCard.classList.remove("hidden");
    } else if (appState && appState.screen === "ADD_HOST") {
      addErrorText.textContent = text;
      addErrorCard.classList.remove("hidden");
    } else {
      showToast(text);
    }
  };

  // Notify native side once DOM & scripts are ready
  var initBridge = bridge();
  if (initBridge && initBridge.onUiReady) {
    initBridge.onUiReady();
  }
})();
