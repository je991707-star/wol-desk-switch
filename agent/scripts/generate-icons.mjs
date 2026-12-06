import { spawn } from 'node:child_process';
import fs from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import { fileURLToPath } from 'node:url';

const __filename = fileURLToPath(import.meta.url);
const __dirname = path.dirname(__filename);
const AGENT_DIR = path.resolve(__dirname, '..');
const REPO_DIR = path.resolve(AGENT_DIR, '..');

const SVG_DIR = path.join(AGENT_DIR, 'assets', 'icons');
const TRAY_OUT = path.join(AGENT_DIR, 'internal', 'tray', 'assets');
const WINRES_OUT = path.join(AGENT_DIR, 'cmd', 'rouse-host', 'winres');
const INSTALLER_OUT = path.join(AGENT_DIR, 'installer');
const ANDROID_RES_DIR = path.join(REPO_DIR, 'android', 'app', 'src', 'main', 'res');
const PREVIEW_OUT = path.join(REPO_DIR, 'docs', 'design', 'compare-windows');

const TRAY_SIZES = [16, 20, 24, 32, 48];
const APP_SIZES = [16, 20, 24, 32, 48, 256];
const ANDROID_MIPMAPS = [
  { dir: 'mipmap-mdpi', size: 48 },
  { dir: 'mipmap-hdpi', size: 72 },
  { dir: 'mipmap-xhdpi', size: 96 },
  { dir: 'mipmap-xxhdpi', size: 144 },
  { dir: 'mipmap-xxxhdpi', size: 192 }
];

const CHROME_CANDIDATES = [
  process.env.CHROME_PATH,
  'C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe',
  'C:\\Program Files (x86)\\Google\\Chrome\\Application\\chrome.exe',
  'C:\\Program Files (x86)\\Microsoft\\Edge\\Application\\msedge.exe',
  'C:\\Program Files\\Microsoft\\Edge\\Application\\msedge.exe'
].filter(Boolean);

const CHROME_PATH = CHROME_CANDIDATES.find(p => fs.existsSync(p));
if (!CHROME_PATH) {
  throw new Error('Could not find Chrome or Edge executable. Set CHROME_PATH env var.');
}

fs.mkdirSync(TRAY_OUT, { recursive: true });
fs.mkdirSync(WINRES_OUT, { recursive: true });
fs.mkdirSync(INSTALLER_OUT, { recursive: true });
fs.mkdirSync(PREVIEW_OUT, { recursive: true });

// Pack PNG frames into a standard multi-resolution Windows ICO container.
function packIco(frames) {
  const count = frames.length;
  const headerSize = 6 + count * 16;
  let offset = headerSize;
  const header = Buffer.alloc(headerSize);
  header.writeUInt16LE(0, 0);     // Reserved
  header.writeUInt16LE(1, 2);     // Type: 1 = ICO
  header.writeUInt16LE(count, 4); // Image count

  const chunks = [header];
  for (let i = 0; i < count; i++) {
    const { size, png } = frames[i];
    const entryOffset = 6 + i * 16;
    header.writeUInt8(size >= 256 ? 0 : size, entryOffset + 0); // Width (0 = 256)
    header.writeUInt8(size >= 256 ? 0 : size, entryOffset + 1); // Height (0 = 256)
    header.writeUInt8(0, entryOffset + 2);                      // Color palette
    header.writeUInt8(0, entryOffset + 3);                      // Reserved
    header.writeUInt16LE(1, entryOffset + 4);                   // Color planes
    header.writeUInt16LE(32, entryOffset + 6);                  // Bits per pixel
    header.writeUInt32LE(png.length, entryOffset + 8);          // Byte size
    header.writeUInt32LE(offset, entryOffset + 12);             // Data offset
    offset += png.length;
    chunks.push(png);
  }
  return Buffer.concat(chunks);
}

const userDataDir = fs.mkdtempSync(path.join(os.tmpdir(), 'wol-ico-'));
const port = 9450 + Math.floor(Math.random() * 400);

const chrome = spawn(CHROME_PATH, [
  '--headless=new',
  '--disable-gpu',
  '--no-sandbox',
  '--disable-extensions',
  `--remote-debugging-port=${port}`,
  `--user-data-dir=${userDataDir}`,
  'about:blank'
], { stdio: 'ignore' });

async function waitForEndpoint(url, timeoutMs = 15000) {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    try {
      const res = await fetch(url);
      if (res.ok) return await res.json();
    } catch (_) {}
    await new Promise(r => setTimeout(r, 150));
  }
  throw new Error('Timed out waiting for Chrome DevTools endpoint');
}

class CdpClient {
  constructor(wsUrl) {
    this.ws = new WebSocket(wsUrl);
    this.id = 0;
    this.pending = new Map();
    this.ready = new Promise((resolve, reject) => {
      this.ws.addEventListener('open', resolve);
      this.ws.addEventListener('error', reject);
    });
    this.ws.addEventListener('message', (ev) => {
      const msg = JSON.parse(ev.data.toString());
      if (msg.id && this.pending.has(msg.id)) {
        const { resolve, reject } = this.pending.get(msg.id);
        this.pending.delete(msg.id);
        if (msg.error) reject(new Error(msg.error.message));
        else resolve(msg.result);
      }
    });
  }
  async send(method, params = {}) {
    await this.ready;
    const id = ++this.id;
    return new Promise((resolve, reject) => {
      this.pending.set(id, { resolve, reject });
      this.ws.send(JSON.stringify({ id, method, params }));
    });
  }
  close() {
    this.ws.close();
  }
}

async function renderSvgToPng(cdp, svgText, size) {
  await cdp.send('Emulation.setDefaultBackgroundColorOverride', {
    color: { r: 0, g: 0, b: 0, a: 0 }
  });
  await cdp.send('Emulation.setDeviceMetricsOverride', {
    width: size,
    height: size,
    deviceScaleFactor: 1,
    mobile: false
  });
  const html = `<!DOCTYPE html><html><head><style>
    html,body{margin:0;padding:0;width:${size}px;height:${size}px;background:transparent;overflow:hidden;}
    svg{display:block;width:${size}px;height:${size}px;}
  </style></head><body>${svgText}</body></html>`;
  await cdp.send('Page.setDocumentContent', { frameId: mainFrameId, html });
  await new Promise(r => setTimeout(r, 40));
  const res = await cdp.send('Page.captureScreenshot', { format: 'png', omitBackground: true });
  return Buffer.from(res.data, 'base64');
}

let mainFrameId = null;

try {
  const targets = await waitForEndpoint(`http://127.0.0.1:${port}/json`);
  const pageTarget = targets.find(t => t.type === 'page') || targets[0];
  const cdp = new CdpClient(pageTarget.webSocketDebuggerUrl);
  await cdp.send('Page.enable');
  const tree = await cdp.send('Page.getFrameTree');
  mainFrameId = tree.frameTree.frame.id;

  const renderedPngs = {};

  // 1. Tray icons (dark & light taskbar x ok & err)
  const trayIcons = [
    { svg: 'tray_dark_ok.svg', outBase: 'icon_dark_ok' },
    { svg: 'tray_dark_err.svg', outBase: 'icon_dark_err' },
    { svg: 'tray_light_ok.svg', outBase: 'icon_light_ok' },
    { svg: 'tray_light_err.svg', outBase: 'icon_light_err' }
  ];

  for (const item of trayIcons) {
    const svgText = fs.readFileSync(path.join(SVG_DIR, item.svg), 'utf8');
    const frames = [];
    renderedPngs[item.outBase] = {};
    for (const size of TRAY_SIZES) {
      const png = await renderSvgToPng(cdp, svgText, size);
      frames.push({ size, png });
      renderedPngs[item.outBase][size] = png;
    }
    const ico = packIco(frames);
    fs.writeFileSync(path.join(TRAY_OUT, `${item.outBase}.ico`), ico);
    fs.writeFileSync(path.join(TRAY_OUT, `${item.outBase}.png`), renderedPngs[item.outBase][48]);
    console.log(`Generated ${item.outBase}.ico (${TRAY_SIZES.join(',')}px) + .png`);
  }

  // 2. Executable app icon (no LED)
  const appSvg = fs.readFileSync(path.join(SVG_DIR, 'app.svg'), 'utf8');
  const appFrames = [];
  renderedPngs.app = {};
  for (const size of APP_SIZES) {
    const png = await renderSvgToPng(cdp, appSvg, size);
    appFrames.push({ size, png });
    renderedPngs.app[size] = png;
  }
  fs.writeFileSync(path.join(WINRES_OUT, 'icon.png'), renderedPngs.app[256]);
  fs.writeFileSync(path.join(INSTALLER_OUT, 'rouse-host-setup.ico'), packIco(appFrames));
  console.log(`Generated winres/icon.png (256px) + installer/rouse-host-setup.ico (${APP_SIZES.join(',')}px)`);

  // 2b. Android launcher icons (from the same app.svg)
  if (fs.existsSync(ANDROID_RES_DIR)) {
    for (const m of ANDROID_MIPMAPS) {
      const outDir = path.join(ANDROID_RES_DIR, m.dir);
      fs.mkdirSync(outDir, { recursive: true });
      const png = renderedPngs.app[m.size] || await renderSvgToPng(cdp, appSvg, m.size);
      fs.writeFileSync(path.join(outDir, 'ic_launcher.png'), png);
    }
    console.log(`Generated Android mipmap ic_launcher.png (${ANDROID_MIPMAPS.map(m => m.size).join(',')}px)`);
  }

  // Remove obsolete legacy tray assets if present
  for (const oldFile of ['icon_ok.ico', 'icon_err.ico', 'icon_ok.png', 'icon_err.png']) {
    const p = path.join(TRAY_OUT, oldFile);
    if (fs.existsSync(p)) {
      fs.unlinkSync(p);
      console.log(`Removed obsolete ${oldFile}`);
    }
  }

  // 3. Generate 16px & 32px preview sheet on light and dark backgrounds
  const dataUri = (buf) => `data:image/png;base64,${buf.toString('base64')}`;
  const previewHtml = `<!DOCTYPE html><html lang="zh-Hant"><head><meta charset="UTF-8"><style>
    * { box-sizing: border-box; }
    body {
      margin: 0; padding: 28px;
      background: #EFEDE7; color: #1A1A18;
      font-family: "Noto Sans TC", "Microsoft JhengHei UI", "Segoe UI", sans-serif;
    }
    h1 { margin: 0 0 6px 0; font-size: 18px; font-weight: 700; }
    p { margin: 0 0 20px 0; font-size: 12px; color: #666560; }
    .grid { display: grid; grid-template-columns: 1fr 1fr; gap: 20px; }
    .panel { border-radius: 10px; padding: 20px; border: 1px solid #C8C6BF; }
    .panel.dark { background: #1C1C1C; color: #F5F4F0; border-color: #333; }
    .panel.light { background: #F3F3F3; color: #1A1A18; }
    .panel-title { font-size: 13px; font-weight: 700; margin: 0 0 14px 0; }
    .row { display: flex; align-items: center; justify-content: space-between; padding: 10px 0; border-top: 1px solid rgba(128,128,128,0.22); }
    .lbl { font-size: 12px; opacity: 0.85; }
    .icons { display: flex; align-items: center; gap: 18px; }
    .cell { display: flex; flex-direction: column; align-items: center; gap: 6px; }
    .cell span { font-size: 10px; opacity: 0.7; font-variant-numeric: tabular-nums; }
    .tray-strip { margin-top: 14px; padding: 8px 12px; border-radius: 6px; display: flex; align-items: center; justify-content: flex-end; gap: 12px; font-size: 11px; }
    .dark .tray-strip { background: #262626; }
    .light .tray-strip { background: #E7E7E7; }
    img { image-rendering: auto; display: block; }
  </style></head><body>
    <h1>Rouse Host 系統匣與執行檔圖示預覽（16px / 32px）</h1>
    <p>來源：agent/assets/icons/*.svg → 多尺寸 .ico（16 / 20 / 24 / 32 / 48 px）</p>
    <div class="grid">
      <div class="panel dark">
        <div class="panel-title">深色工作列（SystemUsesLightTheme = 0）</div>
        <div class="row">
          <div class="lbl">執行中（綠燈 #2E9E4F）</div>
          <div class="icons">
            <div class="cell"><img src="${dataUri(renderedPngs.icon_dark_ok[16])}" width="16" height="16"><span>16px</span></div>
            <div class="cell"><img src="${dataUri(renderedPngs.icon_dark_ok[32])}" width="32" height="32"><span>32px</span></div>
          </div>
        </div>
        <div class="row">
          <div class="lbl">錯誤（紅燈 #C62828）</div>
          <div class="icons">
            <div class="cell"><img src="${dataUri(renderedPngs.icon_dark_err[16])}" width="16" height="16"><span>16px</span></div>
            <div class="cell"><img src="${dataUri(renderedPngs.icon_dark_err[32])}" width="32" height="32"><span>32px</span></div>
          </div>
        </div>
        <div class="row">
          <div class="lbl">執行檔圖示（無 LED）</div>
          <div class="icons">
            <div class="cell"><img src="${dataUri(renderedPngs.app[16])}" width="16" height="16"><span>16px</span></div>
            <div class="cell"><img src="${dataUri(renderedPngs.app[32])}" width="32" height="32"><span>32px</span></div>
          </div>
        </div>
        <div class="tray-strip">
          <span>系統匣模擬：</span>
          <img src="${dataUri(renderedPngs.icon_dark_ok[16])}" width="16" height="16">
          <img src="${dataUri(renderedPngs.icon_dark_err[16])}" width="16" height="16">
          <span>19:30</span>
        </div>
      </div>

      <div class="panel light">
        <div class="panel-title">淺色工作列（SystemUsesLightTheme = 1）</div>
        <div class="row">
          <div class="lbl">執行中（綠燈 #2E9E4F）</div>
          <div class="icons">
            <div class="cell"><img src="${dataUri(renderedPngs.icon_light_ok[16])}" width="16" height="16"><span>16px</span></div>
            <div class="cell"><img src="${dataUri(renderedPngs.icon_light_ok[32])}" width="32" height="32"><span>32px</span></div>
          </div>
        </div>
        <div class="row">
          <div class="lbl">錯誤（紅燈 #C62828）</div>
          <div class="icons">
            <div class="cell"><img src="${dataUri(renderedPngs.icon_light_err[16])}" width="16" height="16"><span>16px</span></div>
            <div class="cell"><img src="${dataUri(renderedPngs.icon_light_err[32])}" width="32" height="32"><span>32px</span></div>
          </div>
        </div>
        <div class="row">
          <div class="lbl">執行檔圖示（無 LED）</div>
          <div class="icons">
            <div class="cell"><img src="${dataUri(renderedPngs.app[16])}" width="16" height="16"><span>16px</span></div>
            <div class="cell"><img src="${dataUri(renderedPngs.app[32])}" width="32" height="32"><span>32px</span></div>
          </div>
        </div>
        <div class="tray-strip">
          <span>系統匣模擬：</span>
          <img src="${dataUri(renderedPngs.icon_light_ok[16])}" width="16" height="16">
          <img src="${dataUri(renderedPngs.icon_light_err[16])}" width="16" height="16">
          <span>19:30</span>
        </div>
      </div>
    </div>
  </body></html>`;

  await cdp.send('Emulation.setDefaultBackgroundColorOverride', {
    color: { r: 239, g: 237, b: 231, a: 1 }
  });
  await cdp.send('Emulation.setDeviceMetricsOverride', {
    width: 780,
    height: 470,
    deviceScaleFactor: 2,
    mobile: false
  });
  await cdp.send('Page.setDocumentContent', { frameId: mainFrameId, html: previewHtml });
  await new Promise(r => setTimeout(r, 120));
  const previewShot = await cdp.send('Page.captureScreenshot', { format: 'png' });
  fs.writeFileSync(path.join(PREVIEW_OUT, 'tray-icons-preview.png'), Buffer.from(previewShot.data, 'base64'));
  console.log('Generated docs/design/compare-windows/tray-icons-preview.png');

  cdp.close();
} finally {
  chrome.kill();
  setTimeout(() => {
    try { fs.rmSync(userDataDir, { recursive: true, force: true }); } catch (_) {}
  }, 500);
}
