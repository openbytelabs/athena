const { app, BrowserWindow, desktopCapturer, dialog, ipcMain, screen, shell, systemPreferences } = require("electron");
const { spawn } = require("child_process");
const crypto = require("crypto");
const fs = require("fs");
const http = require("http");
const net = require("net");
const path = require("path");

let backend = null;
let backendPort = 0;
let mainWindow = null;
let captureServer = null;
let capturePort = 0;
const captureToken = crypto.randomBytes(24).toString("hex");

const permissionPanes = {
  screen: "x-apple.systempreferences:com.apple.preference.security?Privacy_ScreenCapture",
  accessibility: "x-apple.systempreferences:com.apple.preference.security?Privacy_Accessibility",
  automation: "x-apple.systempreferences:com.apple.preference.security?Privacy_Automation",
  microphone: "x-apple.systempreferences:com.apple.preference.security?Privacy_Microphone"
};

function permissionSnapshot() {
  if (process.platform !== "darwin") {
    return {
      platform: process.platform,
      accessibility: true,
      screen_recording: true,
      screen_status: "granted",
      microphone: true,
      microphone_status: "granted"
    };
  }
  const screenStatus = systemPreferences.getMediaAccessStatus("screen");
  const microphoneStatus = systemPreferences.getMediaAccessStatus("microphone");
  return {
    platform: process.platform,
    accessibility: systemPreferences.isTrustedAccessibilityClient(false),
    screen_recording: screenStatus === "granted",
    screen_status: screenStatus,
    microphone: microphoneStatus === "granted",
    microphone_status: microphoneStatus
  };
}

async function captureScreen(options) {
  const width = Math.max(240, Math.min(4096, Math.round(Number(options && options.width) || 960)));
  const quality = Math.max(30, Math.min(100, Math.round(Number(options && options.quality) || 65)));
  const format = String((options && options.format) || "jpeg").toLowerCase() === "png" ? "png" : "jpeg";
  const display = screen.getPrimaryDisplay();
  const size = display.size || { width: 1440, height: 900 };
  const nativeWidth = Math.max(1, Math.round(size.width * (display.scaleFactor || 1)));
  const targetWidth = Math.min(width, nativeWidth);
  const thumbHeight = Math.max(120, Math.round(targetWidth * size.height / Math.max(1, size.width)));
  const sources = await desktopCapturer.getSources({
    types: ["screen"],
    thumbnailSize: { width: targetWidth, height: thumbHeight },
    fetchWindowIcons: false
  });
  const source = sources.find((item) => String(item.display_id) === String(display.id)) || sources[0];
  if (!source || !source.thumbnail || source.thumbnail.isEmpty()) {
    throw new Error("screen recording permission required");
  }
  const image = source.thumbnail;
  const dims = image.getSize();
  return {
    data: format === "png" ? image.toPNG() : image.toJPEG(quality),
    mime: format === "png" ? "image/png" : "image/jpeg",
    width: dims.width,
    height: dims.height,
    screenWidth: Math.round(size.width),
    screenHeight: Math.round(size.height),
    scale: display.scaleFactor || 1
  };
}

function captureAuthorized(req) {
  const header = String(req.headers["x-athena-token"] || "");
  let query = "";
  try {
    query = new URL(req.url || "/", "http://127.0.0.1").searchParams.get("token") || "";
  } catch {
    query = "";
  }
  const provided = header || query;
  if (provided.length !== captureToken.length) return false;
  return crypto.timingSafeEqual(Buffer.from(provided), Buffer.from(captureToken));
}

function sendCaptureJSON(res, code, payload) {
  const body = Buffer.from(JSON.stringify(payload));
  res.writeHead(code, {
    "Content-Type": "application/json; charset=utf-8",
    "Content-Length": body.length,
    "Cache-Control": "no-store"
  });
  res.end(body);
}

function startCaptureServer() {
  return new Promise((resolve, reject) => {
    captureServer = http.createServer(async (req, res) => {
      if (!captureAuthorized(req)) {
        sendCaptureJSON(res, 403, { error: "forbidden" });
        return;
      }
      const url = new URL(req.url || "/", "http://127.0.0.1");
      if (req.method !== "GET") {
        sendCaptureJSON(res, 405, { error: "method not allowed" });
        return;
      }
      if (url.pathname === "/permissions") {
        sendCaptureJSON(res, 200, permissionSnapshot());
        return;
      }
      if (url.pathname !== "/capture") {
        sendCaptureJSON(res, 404, { error: "not found" });
        return;
      }
      try {
        const frame = await captureScreen({
          width: url.searchParams.get("width"),
          quality: url.searchParams.get("quality"),
          format: url.searchParams.get("format")
        });
        res.writeHead(200, {
          "Content-Type": frame.mime,
          "Content-Length": frame.data.length,
          "Cache-Control": "no-store",
          "X-Screen-Width": String(frame.screenWidth),
          "X-Screen-Height": String(frame.screenHeight),
          "X-Screen-Scale": String(frame.scale),
          "X-Frame-Width": String(frame.width),
          "X-Frame-Height": String(frame.height)
        });
        res.end(frame.data);
      } catch (err) {
        const message = String((err && err.message) || err);
        sendCaptureJSON(res, 503, { error: message });
      }
    });
    captureServer.on("error", reject);
    captureServer.listen(0, "127.0.0.1", () => {
      capturePort = captureServer.address().port;
      resolve();
    });
  });
}

function stopCaptureServer() {
  if (captureServer) {
    try {
      captureServer.close();
    } catch (err) {
      void err;
    }
    captureServer = null;
  }
}

function backendBin() {
  if (process.env.ATHENA_BIN && fs.existsSync(process.env.ATHENA_BIN)) {
    return process.env.ATHENA_BIN;
  }
  const exe = process.platform === "win32" ? "athena.exe" : "athena";
  const unpacked = path.join(process.resourcesPath, "app.asar.unpacked", "bin", exe);
  if (fs.existsSync(unpacked)) {
    return unpacked;
  }
  const prod = path.join(process.resourcesPath, "bin", exe);
  if (fs.existsSync(prod)) {
    return prod;
  }
  const dev = path.join(__dirname, "bin", exe);
  if (fs.existsSync(dev)) {
    return dev;
  }
  return null;
}

function findPort() {
  return new Promise((resolve) => {
    const attempt = (p) => {
      if (p > 7796) {
        resolve(7777);
        return;
      }
      const probe = net.connect(p, "127.0.0.1");
      probe.on("connect", () => {
        probe.end();
        attempt(p + 1);
      });
      probe.on("error", () => {
        probe.destroy();
        resolve(p);
      });
    };
    attempt(7777);
  });
}

function waitHealth(port, timeoutMs) {
  const start = Date.now();
  return new Promise((resolve, reject) => {
    const retry = () => {
      if (Date.now() - start > timeoutMs) {
        reject(new Error("Arka uç Hazır Olmadı."));
        return;
      }
      setTimeout(tick, 400);
    };
    const tick = () => {
      const req = http.get({ host: "127.0.0.1", port: port, path: "/health", timeout: 2000 }, (res) => {
        res.resume();
        if (res.statusCode === 200) {
          resolve(true);
          return;
        }
        retry();
      });
      req.on("error", retry);
      req.on("timeout", () => {
        req.destroy();
        retry();
      });
    };
    tick();
  });
}

function startBackend(port) {
  return new Promise((resolve, reject) => {
    const bin = backendBin();
    if (!bin) {
      reject(new Error("arka uc dosyasi bulunamadi"));
      return;
    }
    const dataDir = app.getPath("userData");
    const env = Object.assign({}, process.env, {
      ATHENA_DATA_DIR: dataDir,
      ATHENA_CAPTURE_URL: capturePort ? "http://127.0.0.1:" + capturePort : "",
      ATHENA_CAPTURE_TOKEN: captureToken
    });
    backend = spawn(bin, ["--app", "--open=false", "--port", String(port)], { env: env });
    backend.stdout.on("data", (d) => {
      process.stdout.write("[arka-uc] " + d.toString());
    });
    backend.stderr.on("data", (d) => {
      process.stderr.write("[arka-uc] " + d.toString());
    });
    backend.on("error", (err) => {
      reject(err);
    });
    backend.on("exit", (code) => {
      if (!mainWindow) {
        reject(new Error("arka uc kapandi: " + code));
      }
    });
    waitHealth(port, 30000).then(resolve).catch(reject);
  });
}

function createWindow() {
  mainWindow = new BrowserWindow({
    width: 1280,
    height: 860,
    minWidth: 900,
    minHeight: 600,
    title: "Athena",
    autoHideMenuBar: true,
    backgroundColor: "#141619",
    webPreferences: {
      preload: path.join(__dirname, "preload.js"),
      contextIsolation: true
    }
  });
  mainWindow.loadURL("http://127.0.0.1:" + backendPort + "/");
  mainWindow.webContents.setWindowOpenHandler(({ url }) => {
    shell.openExternal(url);
    return { action: "deny" };
  });
  mainWindow.on("leave-full-screen", () => {
    if (mainWindow) mainWindow.webContents.send("athena:fullscreen-state", false);
  });
  mainWindow.on("closed", () => {
    mainWindow = null;
  });
}

function stopBackend() {
  if (backend && !backend.killed) {
    try {
      backend.kill();
    } catch (err) {
      void err;
    }
    backend = null;
  }
}

const singleLock = app.requestSingleInstanceLock();
if (!singleLock) {
  app.quit();
} else {
  app.on("second-instance", () => {
    if (mainWindow) {
      if (mainWindow.isMinimized()) {
        mainWindow.restore();
      }
      mainWindow.focus();
    }
  });
  app.whenReady().then(async () => {
    ipcMain.on("athena:fullscreen", (event, on) => {
      const win = BrowserWindow.fromWebContents(event.sender);
      if (win && win.isFullScreen() !== !!on) win.setFullScreen(!!on);
    });
    ipcMain.handle("athena:permissions", () => permissionSnapshot());
    ipcMain.handle("athena:permission-request", async (_event, kind) => {
      const section = String(kind || "");
      if (process.platform === "darwin") {
        if (section === "accessibility") {
          systemPreferences.isTrustedAccessibilityClient(true);
        } else if (section === "screen") {
          try {
            await captureScreen({ width: 480, quality: 40, format: "jpeg" });
          } catch (err) {
            void err;
          }
        }
      }
      return permissionSnapshot();
    });
    ipcMain.handle("athena:permission-open", (_event, section) => {
      shell.openExternal(permissionPanes[String(section || "")] || permissionPanes.accessibility);
      return true;
    });
    try {
      await startCaptureServer();
      backendPort = await findPort();
      await startBackend(backendPort);
      createWindow();
    } catch (err) {
      dialog.showErrorBox("Athena acilamadi", String((err && err.message) || err));
      stopCaptureServer();
      stopBackend();
      app.quit();
    }
  });
  app.on("window-all-closed", () => {
    app.quit();
  });
  app.on("before-quit", () => {
    stopBackend();
    stopCaptureServer();
  });
}
