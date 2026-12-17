const { contextBridge, ipcRenderer } = require("electron");

contextBridge.exposeInMainWorld("athena", {
  platform: process.platform,
  app: "electron",
  permissions: () => ipcRenderer.invoke("athena:permissions"),
  requestPermission: (kind) => ipcRenderer.invoke("athena:permission-request", kind),
  openPermission: (section) => ipcRenderer.invoke("athena:permission-open", section),
  setFullscreen: (on) => ipcRenderer.send("athena:fullscreen", !!on),
  onFullscreen: (cb) => {
    if (typeof cb !== "function") return () => {};
    const handler = (_event, on) => cb(!!on);
    ipcRenderer.on("athena:fullscreen-state", handler);
    return () => ipcRenderer.removeListener("athena:fullscreen-state", handler);
  }
});
