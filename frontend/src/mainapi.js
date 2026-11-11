import { reactive } from "vue";

const DEFAULT_MAIN_URL = "https://athenaproxy.yigitkabak.tr";
const LEGACY_MAIN_URL = "http://athenaproxy.yigitkabak.tr:7090";

function readValue(key, fallback) {
  try {
    const value = localStorage.getItem(key);
    return value === null ? fallback : value;
  } catch {
    return fallback;
  }
}

function writeValue(key, value) {
  try {
    if (value) localStorage.setItem(key, value);
    else localStorage.removeItem(key);
  } catch {}
}

function readMainURL() {
  const stored = readValue("athena-main-url", DEFAULT_MAIN_URL);
  if (stored === LEGACY_MAIN_URL || stored === LEGACY_MAIN_URL + "/") {
    writeValue("athena-main-url", DEFAULT_MAIN_URL);
    return DEFAULT_MAIN_URL;
  }
  return stored;
}

function readUser() {
  try {
    const raw = localStorage.getItem("athena-main-user");
    return raw ? JSON.parse(raw) : null;
  } catch {
    return null;
  }
}

export const main = reactive({
  url: readMainURL(),
  clientId: readValue("athena-main-client-id", ""),
  clientSecret: readValue("athena-main-client-secret", ""),
  token: readValue("athena-main-token", ""),
  user: readUser(),
  busy: false,
  error: "",
  notice: "",
  panelOpen: false,
  mode: "idle",
  activeCall: null,
  callError: "",
  callNotice: "",
  startedAt: 0,
  endedAt: 0,
  providers: [],
  providerActiveId: "",
  providersBusy: false,
  providerError: "",
  providerNotice: ""
});

let incomingController = null;
let incomingSince = null;
let incomingRunning = false;

export function mainConfigured() {
  return !!(main.url && main.clientId && main.clientSecret);
}

function localHeaders(extra) {
  const headers = Object.assign({}, extra || {});
  const token = readValue("athena-token", "");
  if (token) headers["X-Api-Key"] = token;
  return headers;
}

export async function mainComputerStatus() {
  const res = await fetch("/api/main", { headers: localHeaders() });
  if (!res.ok) throw new Error("Yerel arka uç yanıt vermedi.");
  return await res.json();
}

export async function mainLinkComputer() {
  if (!main.url || !main.clientId || !main.clientSecret) throw new Error("Önce ana sunucu ayarlarını kaydet.");
  if (!main.token || !main.user) throw new Error("Önce hesaba giriş yap.");
  const res = await fetch("/api/main/link", {
    method: "POST",
    headers: localHeaders({ "Content-Type": "application/json" }),
    body: JSON.stringify({
      url: base(),
      client_id: main.clientId,
      client_secret: main.clientSecret,
      user_token: main.token
    })
  });
  const type = res.headers.get("Content-Type") || "";
  const data = type.includes("application/json") ? await res.json().catch(() => ({})) : {};
  if (!res.ok) {
    const err = new Error(data.error || "Bu bilgisayar hesaba bağlanamadı.");
    err.status = res.status;
    throw err;
  }
  return data;
}

export async function mainUnlinkComputer() {
  const res = await fetch("/api/main/unlink", {
    method: "POST",
    headers: localHeaders({ "Content-Type": "application/json" }),
    body: "{}"
  });
  const type = res.headers.get("Content-Type") || "";
  const data = type.includes("application/json") ? await res.json().catch(() => ({})) : {};
  if (!res.ok) {
    const err = new Error(data.error || "Bilgisayar bağlantısı kaldırılamadı.");
    err.status = res.status;
    throw err;
  }
  return data;
}

export function saveMainConfig(values) {
  main.url = String(values.url || "").trim().replace(/\/+$/, "");
  main.clientId = String(values.clientId || "").trim();
  main.clientSecret = String(values.clientSecret || "").trim();
  writeValue("athena-main-url", main.url);
  writeValue("athena-main-client-id", main.clientId);
  writeValue("athena-main-client-secret", main.clientSecret);
}

function base() {
  return String(main.url || "").replace(/\/+$/, "");
}

function clientHeaders(extra) {
  const headers = Object.assign({}, extra || {});
  if (main.clientId) headers["X-Client-ID"] = main.clientId;
  if (main.clientSecret) headers["X-Client-Secret"] = main.clientSecret;
  return headers;
}

function authHeaders(extra) {
  const headers = clientHeaders(extra);
  if (main.token) headers["Authorization"] = "Bearer " + main.token;
  return headers;
}

async function request(path, options, allowRefresh = true) {
  const res = await fetch(base() + path, options);
  if (res.status === 401 && allowRefresh && main.token && !path.startsWith("/api/v1/auth/") && (await refreshAccessToken())) {
    const next = Object.assign({}, options || {});
    if (next.headers) next.headers = Object.assign({}, next.headers, { Authorization: "Bearer " + main.token });
    return request(path, next, false);
  }
  const type = res.headers.get("Content-Type") || "";
  const data = type.includes("application/json") ? await res.json().catch(() => ({})) : {};
  if (!res.ok) {
    let message = data.error || "İstek tamamlanamadı.";
    if (res.status === 401) message = "Giriş gerekli veya oturum süresi doldu.";
    if (res.status === 403) message = data.error === "insufficient scope" ? "İstemci anahtarının bu işlem için izni yok. Tüm yetkili istemci anahtarını kullan." : (data.error || "Bu işlem için yetki yok.");
    if (res.status === 404) message = data.error || "Kayıt bulunamadı.";
    const err = new Error(message);
    err.status = res.status;
    throw err;
  }
  return data;
}

let refreshPromise = null;
async function refreshAccessToken() {
  if (refreshPromise) return refreshPromise;
  refreshPromise = (async () => {
    if (!main.token || !main.clientId || !main.clientSecret) return false;
    try {
      const res = await fetch(base() + "/api/v1/auth/refresh", { method: "POST", headers: authHeaders() });
      if (!res.ok) return false;
      const data = await res.json().catch(() => ({}));
      if (!data.access_token) return false;
      main.token = data.access_token;
      writeValue("athena-main-token", main.token);
      if (data.expires_at) writeValue("athena-main-expires-at", String(data.expires_at));
      return true;
    } catch {
      return false;
    }
  })();
  try {
    return await refreshPromise;
  } finally {
    refreshPromise = null;
  }
}

function expiresAt() {
  return Number(readValue("athena-main-expires-at", "0")) || 0;
}

export async function mainEnsureSession() {
  if (!main.token) return false;
  const at = expiresAt();
  if (at > 0 && at - Math.floor(Date.now() / 1000) < 3600) {
    return await refreshAccessToken();
  }
  return true;
}

function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

function applySession(data) {
  main.token = data.access_token || "";
  if (data.user) main.user = data.user;
  writeValue("athena-main-token", main.token);
  writeValue("athena-main-user", main.user ? JSON.stringify(main.user) : "");
  if (data.expires_at) writeValue("athena-main-expires-at", String(data.expires_at));
  if (main.token) {
    startIncomingPolling();
    syncActiveCall();
    mainLoadProviders();
  }
}

export async function mainRegister(email, password, name) {
  main.busy = true;
  main.error = "";
  main.notice = "";
  try {
    const data = await request("/api/v1/auth/register", {
      method: "POST",
      headers: clientHeaders({ "Content-Type": "application/json" }),
      body: JSON.stringify({ email: email, password: password, name: name })
    });
    applySession(data);
    main.notice = "Hesap oluşturuldu.";
    return data;
  } catch (err) {
    main.error = err.message;
    return null;
  } finally {
    main.busy = false;
  }
}

export async function mainLogin(email, password) {
  main.busy = true;
  main.error = "";
  main.notice = "";
  try {
    const data = await request("/api/v1/auth/login", {
      method: "POST",
      headers: clientHeaders({ "Content-Type": "application/json" }),
      body: JSON.stringify({ email: email, password: password })
    });
    applySession(data);
    main.notice = "Giriş yapıldı.";
    return data;
  } catch (err) {
    main.error = err.message;
    return null;
  } finally {
    main.busy = false;
  }
}

export async function mainRefreshMe() {
  if (!main.token) return null;
  try {
    const data = await request("/api/v1/auth/me", { headers: authHeaders() });
    if (data.user) {
      main.user = data.user;
      writeValue("athena-main-user", JSON.stringify(main.user));
    }
    return data.user || null;
  } catch (err) {
    if (err.status === 401) await mainLogout();
    else main.error = err.message;
    return null;
  }
}

export async function mainRefreshToken() {
  if (!main.token) return false;
  try {
    const data = await request("/api/v1/auth/refresh", { method: "POST", headers: authHeaders() });
    if (data.access_token) {
      main.token = data.access_token;
      writeValue("athena-main-token", main.token);
    }
    return true;
  } catch (err) {
    main.error = err.message;
    return false;
  }
}

export async function mainLogout() {
  if (main.token) {
    try {
      await request("/api/v1/auth/logout", { method: "POST", headers: authHeaders() });
    } catch {}
  }
  main.token = "";
  main.user = null;
  main.notice = "Çıkış yapıldı.";
  main.error = "";
  writeValue("athena-main-token", "");
  writeValue("athena-main-user", "");
  writeValue("athena-main-expires-at", "");
  stopIncomingPolling();
  incomingSince = null;
  cleanupCall();
  main.providers = [];
  main.providerActiveId = "";
}


export async function mainLoadProviders() {
  if (!main.token) {
    main.providers = [];
    main.providerActiveId = "";
    return [];
  }
  try {
    const data = await request("/api/v1/ai/providers", { headers: authHeaders() });
    main.providers = Array.isArray(data.providers) ? data.providers : [];
    main.providerActiveId = data.active_id || "";
    main.providerError = "";
    return main.providers;
  } catch (err) {
    main.providerError = err.message;
    return [];
  }
}

export async function mainAddProvider(values) {
  main.providersBusy = true;
  main.providerError = "";
  main.providerNotice = "";
  try {
    const data = await request("/api/v1/ai/providers", {
      method: "POST",
      headers: authHeaders({ "Content-Type": "application/json" }),
      body: JSON.stringify(values)
    });
    main.providerNotice = "Hesap modeli eklendi.";
    await mainLoadProviders();
    return data.provider;
  } catch (err) {
    main.providerError = err.message;
    return null;
  } finally {
    main.providersBusy = false;
  }
}

export async function mainUpdateProvider(id, values) {
  main.providersBusy = true;
  main.providerError = "";
  main.providerNotice = "";
  try {
    const data = await request("/api/v1/ai/providers/" + id, {
      method: "PATCH",
      headers: authHeaders({ "Content-Type": "application/json" }),
      body: JSON.stringify(values)
    });
    main.providerNotice = "Hesap modeli güncellendi.";
    await mainLoadProviders();
    return data.provider;
  } catch (err) {
    main.providerError = err.message;
    return null;
  } finally {
    main.providersBusy = false;
  }
}

export async function mainDeleteProvider(id) {
  main.providersBusy = true;
  main.providerError = "";
  main.providerNotice = "";
  try {
    await request("/api/v1/ai/providers/" + id, { method: "DELETE", headers: authHeaders() });
    main.providerNotice = "Hesap modeli silindi.";
    await mainLoadProviders();
    return true;
  } catch (err) {
    main.providerError = err.message;
    return false;
  } finally {
    main.providersBusy = false;
  }
}

export async function mainTestProvider(id) {
  main.providerError = "";
  main.providerNotice = "";
  try {
    const data = await request("/api/v1/ai/providers/" + id + "/test", {
      method: "POST",
      headers: authHeaders()
    });
    if (data.ok) main.providerNotice = "Bağlantı çalışıyor.";
    else main.providerError = data.error || "Bağlantı kurulamadı.";
    await mainLoadProviders();
    return !!data.ok;
  } catch (err) {
    main.providerError = err.message;
    return false;
  }
}

export async function mainActivateProvider(id) {
  main.providerError = "";
  main.providerNotice = "";
  try {
    const data = await request("/api/v1/ai/providers/" + id + "/activate", {
      method: "POST",
      headers: authHeaders()
    });
    main.providerActiveId = data.active_id || "";
    main.providerNotice = "Hesap modeli kullanıma alındı.";
    await mainLoadProviders();
    return true;
  } catch (err) {
    main.providerError = err.message;
    return false;
  }
}

export async function mainDeactivateProvider(id) {
  main.providerError = "";
  main.providerNotice = "";
  try {
    const data = await request("/api/v1/ai/providers/" + id + "/activate", {
      method: "DELETE",
      headers: authHeaders()
    });
    main.providerActiveId = data.active_id || "";
    main.providerNotice = "Hesap modeli devre dışı.";
    await mainLoadProviders();
    return true;
  } catch (err) {
    main.providerError = err.message;
    return false;
  }
}


export async function mainChat(message, session, model) {
  return await request("/api/v1/chat", {
    method: "POST",
    headers: authHeaders({ "Content-Type": "application/json" }),
    body: JSON.stringify({ message: message, session: session, model: model })
  });
}

export async function mainStartAthenaCall() {
  if (!main.token || !main.user) {
    main.error = "Sesli arama için Athena hesabına giriş yap.";
    return false;
  }
  main.busy = true;
  main.error = "";
  main.callError = "";
  main.callNotice = "";
  try {
    const data = await request("/api/v1/athena/call", {
      method: "POST",
      headers: authHeaders({ "Content-Type": "application/json" }),
      body: JSON.stringify({ source: "web" })
    });
    main.activeCall = data.call;
    main.mode = "outgoing";
    main.startedAt = 0;
    main.endedAt = 0;
    main.panelOpen = true;
    startIncomingPolling();
    return true;
  } catch (err) {
    main.callError = err.message;
    return false;
  } finally {
    main.busy = false;
  }
}

export async function mainEndCall() {
  const call = main.activeCall;
  if (call) {
    try {
      await request("/api/v1/calls/" + encodeURIComponent(call.call_id) + "/end", {
        method: "POST",
        headers: authHeaders()
      });
    } catch {}
  }
  main.mode = "ended";
  main.endedAt = Date.now();
  main.callError = "";
  main.callNotice = "";
  main.startedAt = 0;
}

function cleanupCall() {
  main.activeCall = null;
  main.mode = "idle";
  main.callError = "";
  main.callNotice = "";
  main.startedAt = 0;
  main.endedAt = 0;
}

async function syncActiveCall() {
  if (!main.token || !main.user) return;
  try {
    const data = await request("/api/v1/calls", { headers: authHeaders() });
    const live = (data.calls || [])
      .filter((call) => call.to_user_id === main.user.id)
      .filter((call) => call.metadata && call.metadata.mode === "athena")
      .filter((call) => call.state === "accepted" || (call.state === "ringing" && call.metadata.source !== "ios"))
      .sort((a, b) => (b.updated_at || 0) - (a.updated_at || 0));
    const call = live[0];
    if (!call) {
      if (main.mode === "active" || main.mode === "outgoing") cleanupCall();
      return;
    }
    main.activeCall = call;
    main.mode = call.state === "accepted" ? "active" : "outgoing";
    main.startedAt = call.state === "accepted" ? (call.accepted_at ? call.accepted_at * 1000 : Date.now()) : 0;
    main.endedAt = 0;
    main.callError = "";
    main.panelOpen = true;
  } catch {}
}

export async function startIncomingPolling() {
  if (!main.token || incomingRunning) return;
  stopIncomingPolling();
  incomingRunning = true;
  const controller = new AbortController();
  incomingController = controller;
  const loop = async () => {
    try {
      if (incomingSince === null) {
        const init = await fetch(base() + "/api/v1/calls/events", { headers: authHeaders(), signal: controller.signal });
        if (init.ok) {
          const data = await init.json();
          incomingSince = Number.isFinite(data.next) ? data.next : 0;
        } else {
          incomingSince = 0;
        }
      }
      while (main.token && !controller.signal.aborted) {
        const res = await fetch(base() + "/api/v1/calls/events?since=" + incomingSince + "&wait=25", {
          headers: authHeaders(),
          signal: controller.signal
        });
        if (res.status === 401) break;
        if (!res.ok) {
          await sleep(1500);
          continue;
        }
        const data = await res.json();
        if (Number.isFinite(data.next)) incomingSince = data.next;
        for (const call of data.calls || []) {
          if (!main.user || call.to_user_id !== main.user.id) continue;
          if (!call.metadata || call.metadata.mode !== "athena") continue;
          if (call.state === "ringing") {
            if (call.metadata.source === "ios") continue;
            if (!main.activeCall || main.activeCall.call_id !== call.call_id) {
              main.activeCall = call;
              main.mode = "outgoing";
              main.startedAt = 0;
              main.endedAt = 0;
              main.callError = "";
              main.panelOpen = true;
            }
          } else if (call.state === "accepted") {
            main.activeCall = call;
            main.mode = "active";
            if (!main.startedAt) {
              const started = call.accepted_at ? call.accepted_at * 1000 : Date.now();
              main.startedAt = started;
            }
            main.panelOpen = true;
          } else if (call.state === "ended" || call.state === "rejected") {
            if (main.activeCall && main.activeCall.call_id === call.call_id) {
              main.mode = "ended";
              main.endedAt = call.ended_at ? call.ended_at * 1000 : Date.now();
              main.callError = call.state === "rejected" ? "Çağrı reddedildi." : "Görüşme sona erdi.";
              main.startedAt = 0;
            }
          }
        }
      }
    } catch (err) {
      if (!controller.signal.aborted) {
        await sleep(2000);
        if (incomingController === controller) {
          incomingRunning = false;
          startIncomingPolling();
        }
        return;
      }
    }
    if (incomingController === controller) incomingRunning = false;
  };
  loop();
}

export function stopIncomingPolling() {
  if (incomingController) {
    try { incomingController.abort(); } catch {}
    incomingController = null;
  }
  incomingRunning = false;
}

export function openCallPanel() {
  main.panelOpen = true;
  main.error = "";
  main.callError = "";
  if (main.token && !incomingRunning) startIncomingPolling();
  if (main.token) syncActiveCall();
}

export function closeCallPanel() {
  main.panelOpen = false;
  if (main.mode === "ended" || main.mode === "idle") cleanupCall();
}

export async function mainSpeech(text, allowRefresh = true) {
  const clean = String(text || "").trim();
  if (!clean || !main.token || !main.user) return null;
  const res = await fetch(base() + "/api/v1/tts", {
    method: "POST",
    headers: authHeaders({ "Content-Type": "application/json", Accept: "audio/wav" }),
    body: JSON.stringify({ text: clean })
  });
  if (res.status === 401 && allowRefresh && main.token && (await refreshAccessToken())) {
    return mainSpeech(clean, false);
  }
  if (!res.ok) return null;
  const type = res.headers.get("Content-Type") || "";
  if (!type.includes("audio")) return null;
  return await res.blob();
}
