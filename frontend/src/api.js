import { reactive } from "vue";
import { trackOutput } from "./audio.js";
function loadChatModel() {
  try { return localStorage.getItem("athena-model") || "auto"; } catch { return "auto"; }
}
export function saveChatModel(v) {
  store.chatModel = v || "auto";
  try { localStorage.setItem("athena-model", store.chatModel); } catch {}
}
function loadToken() {
  try { return localStorage.getItem("athena-token") || ""; } catch { return ""; }
}
function loadClap() {
  try { return localStorage.getItem("athena-clap") === "1"; } catch { return false; }
}
function loadMailAddresses() {
  try {
    const raw = localStorage.getItem("athena-mail-addresses") || "[]";
    const list = JSON.parse(raw);
    if (Array.isArray(list)) return list.filter((x) => typeof x === "string" && x.includes("@")).slice(0, 20);
    return [];
  } catch { return []; }
}
function normalizeAssistantName(v) {
  const name = String(v || "").trim().replace(/\s+/g, " ").slice(0, 40);
  return name || "Athena";
}
function loadAssistantName() {
  try { return normalizeAssistantName(localStorage.getItem("athena-name")); } catch { return "Athena"; }
}
const initialAssistantName = loadAssistantName();
export const store = reactive({
  view: "home",
  booted: false,
  phase: "idle",
  status: "",
  busy: false,
  recording: false,
  seconds: 0,
  session: "web",
  apiToken: loadToken(),
  connected: false,
  messages: [],
  approvals: [],
  recentSeen: new Set(),
  lastRecent: Math.floor(Date.now() / 1000),
  tests: { telegram: "idle", slack: "idle", discord: "idle" },
  caption: "Merhaba, nasıl yardımcı olabilirim?",
  assistantName: initialAssistantName,
  project: "Project " + initialAssistantName,
  keys: [],
  memory: [],
  sessions: [],
  folders: [],
  providers: [],
  widgets: [],
  events: [],
  gamesStatus: null,
  gamesStore: "steam",
  games: [],
  gamesLoading: false,
  gamesLaunching: "",
  chatModel: loadChatModel(),
  settingsTab: "genel",
  gate: "checking",
  gateBusy: false,
  gateError: "",
  clap: loadClap(),
  clapState: "off",
  system: {},
  platform: {},
  mailModal: null,
  descModal: null,
  mailAddresses: loadMailAddresses()
});
export function saveToken(v) {
  store.apiToken = (v || "").trim();
  try {
    if (store.apiToken) localStorage.setItem("athena-token", store.apiToken);
    else localStorage.removeItem("athena-token");
  } catch {}
}
export function saveClapSetting(v) {
  store.clap = !!v;
  try { localStorage.setItem("athena-clap", store.clap ? "1" : "0"); } catch {}
}
export function saveAssistantName(v) {
  const name = normalizeAssistantName(v);
  store.assistantName = name;
  store.project = "Project " + name;
  try { localStorage.setItem("athena-name", name); } catch {}
  return name;
}
function authHeaders(extra) {
  const h = Object.assign({}, extra || {});
  if (store.apiToken) h["X-Api-Key"] = store.apiToken;
  return h;
}
export async function probeAuth() {
  let connected = false;
  let ok = false;
  try {
    const res = await fetch("/api/system", { headers: authHeaders(), cache: "no-store" });
    connected = true;
    ok = res.ok;
  } catch {
    connected = false;
  }
  store.connected = connected;
  store.gate = ok ? "open" : "locked";
  return ok;
}
export async function unlockApp(key) {
  saveToken(key);
  store.gateBusy = true;
  store.gateError = "";
  try {
    const ok = await probeAuth();
    if (!ok) {
      store.gateError = store.connected
        ? "Anahtar kabul edilmedi. Sunucudaki ATHENA_API_TOKEN ile aynı olmalı."
        : "Sunucuya ulaşılamadı. Arka ucun 7777 portunda çalıştığından emin ol.";
      return false;
    }
    return true;
  } finally {
    store.gateBusy = false;
  }
}
export function lockApp() {
  store.gate = "locked";
  store.gateError = "";
}
export function clearToken() {
  saveToken("");
  store.gate = "locked";
  store.gateError = "";
}
let idCounter = 1;
export function pushMessage(role, text) {
  store.messages.push({ id: idCounter++, role, text, ts: Date.now() });
  if (store.messages.length > 200) store.messages.splice(0, store.messages.length - 200);
}
export function setStatus(t) {
  store.status = t;
}
export function setPhase(p) {
  store.phase = p;
}
export function saveMailAddresses() {
  try { localStorage.setItem("athena-mail-addresses", JSON.stringify(store.mailAddresses.slice(0, 20))); } catch {}
}
export function rememberMailAddress(addr) {
  const v = (addr || "").trim();
  if (!v || !v.includes("@") || v.includes(" ")) return;
  const list = store.mailAddresses.filter((x) => x.toLowerCase() !== v.toLowerCase());
  list.unshift(v);
  store.mailAddresses = list.slice(0, 20);
  saveMailAddresses();
}
function parseMarkerPayload(text, tag) {
  const open = "[[" + tag + ":";
  const start = text.indexOf(open);
  if (start < 0) return null;
  const jsonStart = start + open.length;
  const end = text.lastIndexOf("]]");
  if (end <= jsonStart) return null;
  const raw = text.slice(jsonStart, end).trim();
  const cleanEnd = raw.lastIndexOf("}");
  const jsonText = cleanEnd > 0 ? raw.slice(0, cleanEnd + 1) : raw;
  try {
    const data = JSON.parse(jsonText);
    const clean = (text.slice(0, start) + " " + text.slice(end + 2)).trim().replace(/\n{3,}/g, "\n\n");
    return { data, clean };
  } catch { return null; }
}
export function closeMail() {
  if (store.mailModal) store.mailModal.open = false;
}
export function closeDesc() {
  if (store.descModal) store.descModal.open = false;
}
export function reopenMail() {
  if (store.mailModal && store.mailModal.session === store.session) store.mailModal.open = true;
}
export function reopenDesc() {
  if (store.descModal && store.descModal.session === store.session) store.descModal.open = true;
}
export function buildMailto(to, subject, body) {
  const addr = (to || "").trim();
  let link = "mailto:" + addr;
  const params = [];
  if ((subject || "").trim()) params.push("subject=" + encodeURIComponent(subject));
  if ((body || "").trim()) params.push("body=" + encodeURIComponent(body));
  if (params.length) link += "?" + params.join("&");
  return link;
}
export function sendMailto() {
  const m = store.mailModal;
  if (!m) return;
  const to = (m.to || "").trim();
  if (m.toOptions && m.toOptions.length && !to) return;
  if (to) rememberMailAddress(to);
  const link = buildMailto(m.to || "", m.subject || "", m.body || "");
  try { window.location.href = link; } catch {}
}
export function copyDescText() {
  const d = store.descModal;
  if (!d) return;
  const text = (d.title ? d.title + "\n\n" : "") + (d.text || "");
  try {
    if (navigator.clipboard && navigator.clipboard.writeText) navigator.clipboard.writeText(text);
  } catch {}
}
export function handleAssistantReply(sessionId, rawReply) {
  let clean = rawReply || "";
  const mailParsed = parseMarkerPayload(clean, "MAIL");
  if (mailParsed && mailParsed.data) {
    const md = mailParsed.data;
    const to = typeof md.to === "string" ? md.to.trim() : "";
    const subject = typeof md.subject === "string" ? md.subject : "";
    const body = typeof md.body === "string" ? md.body : "";
    if (to) rememberMailAddress(to);
    store.mailModal = {
      session: sessionId,
      to: to,
      toOptions: to ? [to] : [],
      subject: subject,
      body: body,
      open: true
    };
    clean = mailParsed.clean;
  }
  const descParsed = parseMarkerPayload(clean, "DESCRIPTION");
  if (descParsed && descParsed.data) {
    const dd = descParsed.data;
    const title = typeof dd.title === "string" ? dd.title : "";
    const dtext = typeof dd.text === "string" ? dd.text : "";
    const topic = typeof dd.topic === "string" ? dd.topic : "";
    store.descModal = {
      session: sessionId,
      title: title,
      text: dtext,
      topic: topic,
      open: true
    };
    clean = descParsed.clean;
  }
  clean = (clean || "").trim();
  if (!clean && (mailParsed || descParsed)) {
    clean = mailParsed ? "Mailin hazır, ortadaki kutudan adresi seçip gönderebilirsin." : "Açıklaman hazır, ortadaki kutuda görebilirsin.";
  }
  return clean;
}
function decodeHeader(v) {
  if (!v) return "";
  try { return decodeURIComponent(v); } catch { return ""; }
}
async function readError(res, fallback) {
  try {
    const data = await res.json();
    if (res.status === 401) return "Erişim anahtarı gerekli. Kilidi açmak için anahtarı gir.";
    return data.error || fallback;
  } catch {
    if (res.status === 401) return "Erişim anahtarı gerekli. Kilidi açmak için anahtarı gir.";
    return fallback;
  }
}
export async function checkHealth() {
  try {
    const res = await fetch("/health", { headers: authHeaders() });
    store.connected = res.ok;
  } catch {
    store.connected = false;
  }
}
export async function sendVoice(blob, mime) {
  const name = (mime || "").includes("mp4") ? "voice.mp4" : "voice.webm";
  const form = new FormData();
  form.append("audio", blob, name);
  form.append("session", store.session);
  store.busy = true;
  setPhase("thinking");
  setStatus("Yanıt hazırlanıyor...");
  try {
    const res = await fetch("/api/voice", { method: "POST", headers: authHeaders(), body: form });
    const transcript = decodeHeader(res.headers.get("X-Transcript"));
    const reply = decodeHeader(res.headers.get("X-Reply"));
    const ct = res.headers.get("Content-Type") || "";
    if (!res.ok && !ct.includes("audio")) {
      pushMessage("athena", await readError(res, "Ses isteği başarısız oldu."));
      store.caption = "Bir sorun oldu, tekrar dene.";
      setPhase("idle");
      return;
    }
    if (transcript) pushMessage("user", transcript);
    if (ct.includes("audio")) {
      if (reply) {
        const cleanAudioReply = handleAssistantReply(store.session, reply);
        pushMessage("athena", cleanAudioReply);
      }
      store.caption = reply || "Sesli yanıt çalınıyor";
      await playBlob(await res.blob());
    } else {
      const data = await res.json();
      const rawText = data.reply || data.error || "hata";
      const cleanText = handleAssistantReply(store.session, rawText);
      pushMessage("athena", cleanText + (data.tts_error ? " (seslendirme yapılamadı)" : ""));
      store.caption = cleanText;
      if (data.reply) speakText(cleanText);
    }
  } catch (e) {
    store.connected = false;
    pushMessage("athena", "Sunucuya ulaşılamadı. Arka ucun 7777 portunda çalıştığından emin ol.");
    store.caption = "Bağlantı yok";
    setPhase("error");
  } finally {
    store.busy = false;
    if (store.phase === "thinking") setPhase("idle");
    setStatus("");
    loadSessions();
  }
}
export function playBlob(blob) {
  return new Promise((resolve) => {
    const url = URL.createObjectURL(blob);
    const a = new Audio(url);
    let cleanup = () => {};
    try { cleanup = trackOutput(a); } catch {}
    let done = false;
    setPhase("speaking");
    const fin = () => {
      if (done) return;
      done = true;
      try { cleanup(); } catch {}
      URL.revokeObjectURL(url);
      if (store.phase === "speaking") setPhase("idle");
      resolve();
    };
    a.onended = fin;
    a.onerror = fin;
    setTimeout(fin, 60000);
    a.play().catch(fin);
  });
}
export function speakFallback(text) {
  return new Promise((resolve) => {
    try {
      if (typeof window === "undefined" || !("speechSynthesis" in window)) {
        resolve(false);
        return;
      }
      const u = new SpeechSynthesisUtterance(text);
      u.lang = "tr-TR";
      let settled = false;
      const done = () => {
        if (settled) return;
        settled = true;
        resolve(true);
      };
      u.onend = done;
      u.onerror = done;
      speechSynthesis.cancel();
      speechSynthesis.speak(u);
      setTimeout(done, Math.min(90000, 1200 + text.length * 55));
    } catch {
      resolve(false);
    }
  });
}
export async function speakText(t) {
  if (!t) return;
  setPhase("speaking");
  await speakFallback(t);
  setPhase("idle");
}
export async function sendChat(text) {
  const msg = (text || "").trim();
  if (!msg || store.busy) return;
  pushMessage("user", msg);
  store.busy = true;
  setPhase("thinking");
  setStatus("Yanıt hazırlanıyor...");
  store.caption = "Yanıt hazırlanıyor...";
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), 190000);
  try {
    let data = null;
    const res = await fetch("/api/chat", {
      method: "POST",
      headers: authHeaders({ "Content-Type": "application/json" }),
      body: JSON.stringify({ message: msg, session: store.session, model: store.chatModel }),
      signal: controller.signal
    });
    if (!res.ok) {
      pushMessage("athena", await readError(res, "Sohbet isteği başarısız oldu."));
      store.caption = "Bir sorun oldu, tekrar dene.";
      return;
    }
    data = await res.json();
    const raw = data.reply || data.error || "hata";
    const sid = data.session || store.session;
    const reply = handleAssistantReply(sid, raw);
    pushMessage("athena", reply);
    store.caption = reply.length > 140 ? reply.slice(0, 140) + "…" : reply;
    speakText(reply || "");
  } catch (e) {
    store.connected = false;
    if (e && e.name === "AbortError") {
      pushMessage("athena", "Yanıt çok uzun sürdü. Bağlantıyı kesip yeniden denedim; lütfen tekrar yaz.");
      store.caption = "Zaman aşımı";
    } else {
      pushMessage("athena", "Sunucuya ulaşılamadı. Arka ucun 7777 portunda çalıştığından emin ol.");
      store.caption = "Bağlantı yok";
    }
  } finally {
    clearTimeout(timer);
    store.busy = false;
    if (store.phase === "thinking") setPhase("idle");
    setStatus("");
    loadSessions();
  }
}
export async function runIntegrationTest(kind) {
  const ep = kind === "telegram" ? "/api/test/telegram" : kind === "slack" ? "/api/test/slack" : "/api/test/discord";
  store.tests[kind] = "loading";
  try {
    const res = await fetch(ep, { method: "POST", headers: authHeaders() });
    const data = await res.json();
    if (res.ok) {
      store.tests[kind] = "ok";
      pushMessage("athena", "Test mesajı gönderildi, ilgili uygulamadan kontrol et.");
    } else {
      store.tests[kind] = "error";
      pushMessage("athena", "Test başarısız: " + (data.error || "bilinmeyen neden"));
    }
  } catch (e) {
    store.tests[kind] = "error";
    pushMessage("athena", "Sunucuya ulaşılamadı. Arka ucun 7777 portunda çalıştığından emin ol.");
  }
  setTimeout(() => { store.tests[kind] = "idle"; }, 4000);
}
export async function loadApprovals() {
  try {
    const res = await fetch("/api/approvals", { headers: authHeaders() });
    if (!res.ok) return;
    const list = await res.json();
    store.approvals = Array.isArray(list) ? list : [];
    store.connected = true;
  } catch {}
}
export async function decideApproval(id, decision) {
  store.recentSeen.add(id);
  try {
    const res = await fetch("/api/approvals", {
      method: "POST",
      headers: authHeaders({ "Content-Type": "application/json" }),
      body: JSON.stringify({ id, decision })
    });
    const data = await res.json();
    if (data.result) {
      const clean = handleAssistantReply(store.session, data.result);
      pushMessage("athena", clean);
      speakText(clean);
    }
    else if (data.denied) pushMessage("athena", "İstek reddedildi.");
    else pushMessage("athena", await readError(res, "bilinmeyen neden"));
  } catch (e) {
    pushMessage("athena", "Sunucuya ulaşılamadı. Arka ucun 7777 portunda çalıştığından emin ol.");
  }
  loadApprovals();
}
export async function pollRecent() {
  try {
    const since = Math.max(0, store.lastRecent - 5);
    const res = await fetch("/api/approvals/recent?since=" + since, { headers: authHeaders() });
    if (!res.ok) return;
    const list = await res.json();
    list.forEach((a) => {
      if (a.at > store.lastRecent) store.lastRecent = a.at;
      if (store.recentSeen.has(a.id)) return;
      store.recentSeen.add(a.id);
      const rawText = a.denied ? (a.summary + " reddedildi.") : ((a.summary ? a.summary + ": " : "") + (a.result || "tamam"));
      const text = handleAssistantReply(store.session, rawText);
      pushMessage("athena", text);
      speakText(text);
    });
  } catch {}
}
export function setView(v) {
  store.view = v;
}
export async function loadKeys() {
  try {
    const res = await fetch("/api/config/keys", { headers: authHeaders() });
    if (!res.ok) return;
    const list = await res.json();
    store.keys = Array.isArray(list) ? list : [];
  } catch {}
}
export async function saveKeys(values) {
  try {
    const res = await fetch("/api/config/keys", {
      method: "PUT",
      headers: authHeaders({ "Content-Type": "application/json" }),
      body: JSON.stringify({ values })
    });
    const data = await res.json();
    if (!res.ok) {
      pushMessage("athena", await readError(res, "Anahtarlar kaydedilemedi."));
      return null;
    }
    await loadKeys();
    return data;
  } catch (e) {
    pushMessage("athena", "Sunucuya ulaşılamadı. Arka ucun 7777 portunda çalıştığından emin ol.");
    return null;
  }
}
export async function loadMemory() {
  try {
    const res = await fetch("/api/memory", { headers: authHeaders() });
    if (!res.ok) return;
    const list = await res.json();
    store.memory = Array.isArray(list) ? list : [];
  } catch {}
}
export async function addMemory(text) {
  const v = (text || "").trim();
  if (!v) return;
  try {
    const res = await fetch("/api/memory", {
      method: "POST",
      headers: authHeaders({ "Content-Type": "application/json" }),
      body: JSON.stringify({ text: v, session: store.session })
    });
    if (!res.ok) {
      pushMessage("athena", await readError(res, "Hafızaya yazılamadı."));
      return;
    }
  } catch {
    pushMessage("athena", "Sunucuya ulaşılamadı. Arka ucun 7777 portunda çalıştığından emin ol.");
  }
  loadMemory();
}
export async function deleteMemory(id) {
  try {
    await fetch("/api/memory/" + id, { method: "DELETE", headers: authHeaders() });
  } catch {}
  loadMemory();
}
export async function loadSystem() {
  try {
    const res = await fetch("/api/system", { headers: authHeaders() });
    if (!res.ok) return;
    store.system = await res.json();
  } catch {}
}
export async function loadPlatform() {
  try {
    const res = await fetch("/api/platform", { headers: authHeaders() });
    if (!res.ok) return;
    const info = await res.json();
    store.platform = info && typeof info === "object" ? info : {};
  } catch {}
}
export async function loadProviders() {
  try {
    const res = await fetch("/api/providers", { headers: authHeaders() });
    if (!res.ok) return;
    const list = await res.json();
    store.providers = Array.isArray(list) ? list : [];
    if (store.chatModel !== "auto" && !store.providers.some((p) => p.id === store.chatModel)) {
      saveChatModel("auto");
    }
  } catch {}
}
export async function addProvider(data) {
  try {
    const res = await fetch("/api/providers", {
      method: "POST",
      headers: authHeaders({ "Content-Type": "application/json" }),
      body: JSON.stringify(data)
    });
    const out = await res.json();
    if (!res.ok) {
      pushMessage("athena", await readError(res, "Sağlayıcı eklenemedi."));
      return null;
    }
    await loadProviders();
    return out;
  } catch {
    pushMessage("athena", "Sunucuya ulaşılamadı. Arka ucun 7777 portunda çalıştığından emin ol.");
    return null;
  }
}
export async function deleteProvider(id) {
  try {
    await fetch("/api/providers/" + id, { method: "DELETE", headers: authHeaders() });
  } catch {}
  if (store.chatModel === id) saveChatModel("auto");
  loadProviders();
}
export async function testProvider(id) {
  try {
    const res = await fetch("/api/providers/test/" + id, { method: "POST", headers: authHeaders() });
    if (!res.ok) {
      pushMessage("athena", await readError(res, "Bağlantı testi başarısız."));
      return false;
    }
    pushMessage("athena", "Bağlantı testi başarılı.");
    return true;
  } catch {
    pushMessage("athena", "Sunucuya ulaşılamadı. Arka ucun 7777 portunda çalıştığından emin ol.");
    return false;
  }
}
export async function loadWidgets() {
  try {
    const res = await fetch("/api/widgets", { headers: authHeaders() });
    if (!res.ok) return;
    const list = await res.json();
    store.widgets = Array.isArray(list) ? list : [];
  } catch {}
}
export async function addWidget(data) {
  try {
    const res = await fetch("/api/widgets", {
      method: "POST",
      headers: authHeaders({ "Content-Type": "application/json" }),
      body: JSON.stringify(data)
    });
    const out = await res.json();
    if (!res.ok) {
      pushMessage("athena", await readError(res, "Kutucuk eklenemedi."));
      return null;
    }
    await loadWidgets();
    return out;
  } catch {
    pushMessage("athena", "Sunucuya ulaşılamadı. Arka ucun 7777 portunda çalıştığından emin ol.");
    return null;
  }
}
export async function deleteWidget(id) {
  try {
    await fetch("/api/widgets/" + id, { method: "DELETE", headers: authHeaders() });
  } catch {}
  loadWidgets();
}
export async function updateWidget(id, data) {
  try {
    const res = await fetch("/api/widgets/" + id, {
      method: "PUT",
      headers: authHeaders({ "Content-Type": "application/json" }),
      body: JSON.stringify(data)
    });
    if (!res.ok) return null;
    await loadWidgets();
    return await res.json();
  } catch {
    return null;
  }
}
export async function fetchWeather(city) {
  try {
    const res = await fetch("/api/weather?city=" + encodeURIComponent(city), { headers: authHeaders() });
    if (!res.ok) return null;
    return await res.json();
  } catch {
    return null;
  }
}
export async function fetchWeatherCoords(lat, lon) {
  try {
    const res = await fetch("/api/weather?lat=" + encodeURIComponent(lat) + "&lon=" + encodeURIComponent(lon), { headers: authHeaders() });
    if (!res.ok) return null;
    return await res.json();
  } catch {
    return null;
  }
}
export async function fetchDir(path) {
  try {
    const res = await fetch("/api/dir?path=" + encodeURIComponent(path || ""), { headers: authHeaders() });
    if (!res.ok) return null;
    return await res.json();
  } catch {
    return null;
  }
}
export function newSession() {
  store.session = "s" + Date.now().toString(36);
  store.messages = [];
  store.caption = "Merhaba, nasıl yardımcı olabilirim?";
  setPhase("idle");
}
export async function loadSessions() {
  try {
    const res = await fetch("/api/sessions", { headers: authHeaders() });
    if (!res.ok) return;
    const list = await res.json();
    store.sessions = Array.isArray(list) ? list : [];
  } catch {}
}
export async function openSession(id) {
  try {
    const res = await fetch("/api/sessions/" + id, { headers: authHeaders() });
    if (!res.ok) return;
    const data = await res.json();
    store.session = data.id || id;
    store.messages = [];
    let foundMail = null;
    let foundDesc = null;
    (data.messages || []).forEach((m) => {
      if (m.role === "user") pushMessage("user", m.content || "");
      else if (m.role === "assistant") {
        const raw = m.content || "";
        const mp = parseMarkerPayload(raw, "MAIL");
        const dpSource = mp ? mp.clean : raw;
        const dp = parseMarkerPayload(dpSource, "DESCRIPTION");
        let display = raw;
        if (mp) {
          foundMail = mp.data;
          display = mp.clean;
        }
        if (dp) {
          foundDesc = dp.data;
          display = parseMarkerPayload(display, "DESCRIPTION") ? parseMarkerPayload(display, "DESCRIPTION").clean : display;
        }
        display = (display || "").trim() || "Önceki yanıt";
        pushMessage("athena", display);
      }
    });
    if (foundMail && typeof foundMail === "object") {
      store.mailModal = {
        session: store.session,
        to: typeof foundMail.to === "string" ? foundMail.to : "",
        toOptions: typeof foundMail.to === "string" && foundMail.to ? [foundMail.to] : [],
        subject: typeof foundMail.subject === "string" ? foundMail.subject : "",
        body: typeof foundMail.body === "string" ? foundMail.body : "",
        open: false
      };
    }
    if (foundDesc && typeof foundDesc === "object") {
      store.descModal = {
        session: store.session,
        title: typeof foundDesc.title === "string" ? foundDesc.title : "",
        text: typeof foundDesc.text === "string" ? foundDesc.text : "",
        topic: typeof foundDesc.topic === "string" ? foundDesc.topic : "",
        open: false
      };
    }
    const last = store.messages[store.messages.length - 1];
    store.caption = last ? (last.text.length > 140 ? last.text.slice(0, 140) + "…" : last.text) : "Merhaba, nasıl yardımcı olabilirim?";
  } catch {}
}
export async function deleteSession(id) {
  try {
    await fetch("/api/sessions/" + id, { method: "DELETE", headers: authHeaders() });
  } catch {}
  if (store.session === id) newSession();
  loadSessions();
}
export async function loadFolders() {
  try {
    const res = await fetch("/api/folders", { headers: authHeaders() });
    if (!res.ok) return;
    const list = await res.json();
    store.folders = Array.isArray(list) ? list : [];
  } catch {}
}
export async function addFolder(name) {
  const v = (name || "").trim();
  if (!v) return null;
  try {
    const res = await fetch("/api/folders", {
      method: "POST",
      headers: authHeaders({ "Content-Type": "application/json" }),
      body: JSON.stringify({ name: v })
    });
    const out = await res.json();
    if (!res.ok) {
      pushMessage("athena", await readError(res, "Klasör eklenemedi."));
      return null;
    }
    await loadFolders();
    return out;
  } catch {
    pushMessage("athena", "Sunucuya ulaşılamadı. Arka ucun 7777 portunda çalıştığından emin ol.");
    return null;
  }
}
export async function deleteFolder(id) {
  try {
    await fetch("/api/folders/" + id, { method: "DELETE", headers: authHeaders() });
  } catch {}
  loadFolders();
  loadSessions();
}
export async function loadEvents() {
  try {
    const res = await fetch("/api/calendar", { headers: authHeaders() });
    if (!res.ok) return;
    const list = await res.json();
    store.events = Array.isArray(list) ? list : [];
  } catch {}
}
export async function addEvent(data) {
  try {
    const res = await fetch("/api/calendar", {
      method: "POST",
      headers: authHeaders({ "Content-Type": "application/json" }),
      body: JSON.stringify(data)
    });
    const out = await res.json();
    if (!res.ok) {
      pushMessage("athena", await readError(res, "Etkinlik eklenemedi."));
      return null;
    }
    await loadEvents();
    return out;
  } catch {
    pushMessage("athena", "Sunucuya ulaşılamadı. Arka ucun 7777 portunda çalıştığından emin ol.");
    return null;
  }
}
export async function deleteEvent(id) {
  try {
    await fetch("/api/calendar/" + id, { method: "DELETE", headers: authHeaders() });
  } catch {}
  loadEvents();
}
export async function setSessionFolder(id, folder) {
  try {
    await fetch("/api/sessions/" + id, {
      method: "PUT",
      headers: authHeaders({ "Content-Type": "application/json" }),
      body: JSON.stringify({ folder: folder || "" })
    });
  } catch {}
  loadSessions();
}

export async function loadGamesStatus() {
  try {
    const res = await fetch("/api/games/status", { headers: authHeaders() });
    if (!res.ok) return null;
    const data = await res.json();
    store.gamesStatus = data && typeof data === "object" ? data : null;
    return store.gamesStatus;
  } catch {
    return null;
  }
}

export async function loadGames(which) {
  const target = which || store.gamesStore || "steam";
  store.gamesLoading = true;
  try {
    const res = await fetch("/api/games?store=" + encodeURIComponent(target), { headers: authHeaders() });
    if (!res.ok) {
      store.games = [];
      return [];
    }
    const data = await res.json();
    store.games = Array.isArray(data.games) ? data.games : [];
    return store.games;
  } catch {
    store.games = [];
    return [];
  } finally {
    store.gamesLoading = false;
  }
}

export async function launchGame(which, id) {
  try {
    const res = await fetch("/api/games/launch", {
      method: "POST",
      headers: authHeaders({ "Content-Type": "application/json" }),
      body: JSON.stringify({ store: which, id: id })
    });
    const data = await res.json();
    if (!res.ok) {
      pushMessage("athena", await readError(res, "Oyun başlatılamadı."));
      return false;
    }
    pushMessage("athena", "Oyun başlatıldı, mağaza penceresine göz at.");
    return true;
  } catch {
    pushMessage("athena", "Sunucuya ulaşılamadı. Arka ucun 7777 portunda çalıştığından emin ol.");
    return false;
  }
}

async function controlAction(path, body) {
  try {
    const res = await fetch(path, {
      method: "POST",
      headers: authHeaders({ "Content-Type": "application/json" }),
      body: JSON.stringify(body || {})
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) return { ok: false, error: data.error || "İşlem tamamlanamadı." };
    return Object.assign({ ok: true }, data);
  } catch {
    return { ok: false, error: "Sunucuya ulaşılamadı. Arka ucun çalıştığından emin ol." };
  }
}

export async function loadRemoteStatus() {
  try {
    const res = await fetch("/api/remote/status", { headers: authHeaders(), cache: "no-store" });
    if (!res.ok) return null;
    return await res.json();
  } catch {
    return null;
  }
}

export async function refreshRemotePair() {
  try {
    const res = await fetch("/api/remote/pair", { method: "POST", headers: authHeaders({ "Content-Type": "application/json" }), body: "{}" });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) return { ok: false, error: data.error || "Eşleştirme yenilenemedi." };
    return Object.assign({ ok: true }, data);
  } catch {
    return { ok: false, error: "Sunucuya ulaşılamadı." };
  }
}

export async function fetchRemoteQR() {
  try {
    const res = await fetch("/api/remote/qr", { headers: authHeaders(), cache: "no-store" });
    if (!res.ok) return "";
    const blob = await res.blob();
    return URL.createObjectURL(blob);
  } catch {
    return "";
  }
}

export async function loadRemoteAudio() {
  try {
    const res = await fetch("/api/remote/audio/status", { headers: authHeaders(), cache: "no-store" });
    if (!res.ok) return null;
    return await res.json();
  } catch {
    return null;
  }
}

export async function setRemoteAudio(change) {
  try {
    const res = await fetch("/api/remote/audio/policy", {
      method: "POST",
      headers: authHeaders({ "Content-Type": "application/json" }),
      body: JSON.stringify(change)
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) return Object.assign({ ok: false, error: data.error || "Ses ayarı kaydedilemedi." }, data);
    return Object.assign({ ok: true }, data);
  } catch {
    return { ok: false, error: "Sunucuya ulaşılamadı." };
  }
}

export async function loadControlStatus(refresh) {
  try {
    const res = await fetch("/api/control/status" + (refresh ? "?refresh=1" : ""), { headers: authHeaders() });
    if (!res.ok) return null;
    return await res.json();
  } catch {
    return null;
  }
}

export async function fetchControlScreen(width, quality) {
  try {
    const res = await fetch("/api/control/screen?width=" + encodeURIComponent(width || 960) + "&quality=" + encodeURIComponent(quality || 65), {
      headers: authHeaders(),
      cache: "no-store"
    });
    if (!res.ok) return { ok: false, error: await readError(res, "Ekran görüntüsü alınamadı.") };
    return { ok: true, blob: await res.blob() };
  } catch {
    return { ok: false, error: "Sunucuya ulaşılamadı. Arka ucun çalıştığından emin ol." };
  }
}

export async function takeControlScreenshot() {
  return controlAction("/api/control/screenshot", {});
}

export async function setControlVolume(level, muted) {
  return controlAction("/api/control/volume", { level: level, muted: muted });
}

export async function controlMedia(action) {
  return controlAction("/api/control/media", { action: action });
}

export async function controlPower(action, confirm) {
  return controlAction("/api/control/power", { action: action, confirm: !!confirm });
}

export async function loadControlApps() {
  try {
    const res = await fetch("/api/control/apps", { headers: authHeaders() });
    if (!res.ok) return null;
    return await res.json();
  } catch {
    return null;
  }
}

export async function openControlApp(name) {
  return controlAction("/api/control/app", { name: name });
}

export async function openControlPath(path) {
  return controlAction("/api/control/open", { path: path });
}

export async function revealControlPath(path) {
  return controlAction("/api/control/reveal", { path: path });
}

export async function openControlYouTube(query, mode) {
  return controlAction("/api/control/youtube", { query: query, mode: mode });
}

export async function searchControlPlatform(platform, query) {
  return controlAction("/api/control/search", { platform: platform, query: query });
}

export async function openControlSettings(section) {
  return controlAction("/api/control/settings", { section: section });
}

export async function readControlClipboard() {
  try {
    const res = await fetch("/api/control/clipboard", { headers: authHeaders(), cache: "no-store" });
    if (!res.ok) return { ok: false, error: await readError(res, "Pano okunamadı.") };
    const data = await res.json();
    return { ok: true, text: data.text || "" };
  } catch {
    return { ok: false, error: "Sunucuya ulaşılamadı. Arka ucun çalıştığından emin ol." };
  }
}

export async function writeControlClipboard(text) {
  return controlAction("/api/control/clipboard", { text: text || "" });
}

export async function typeControlText(text) {
  return controlAction("/api/control/type", { text: text || "" });
}

export async function pressControlKey(key, modifiers) {
  return controlAction("/api/control/key", { key: key, modifiers: modifiers || [] });
}

export async function sendControlMouse(payload) {
  return controlAction("/api/control/mouse", payload || {});
}

export async function loadControlFiles(path) {
  try {
    const res = await fetch("/api/control/files?path=" + encodeURIComponent(path || ""), { headers: authHeaders() });
    if (!res.ok) return { ok: false, error: await readError(res, "Klasör okunamadı.") };
    return Object.assign({ ok: true }, await res.json());
  } catch {
    return { ok: false, error: "Sunucuya ulaşılamadı. Arka ucun çalıştığından emin ol." };
  }
}

export async function uploadControlFile(file, openAfter) {
  try {
    const form = new FormData();
    form.append("file", file, file.name);
    const res = await fetch("/api/control/files/upload?open=" + (openAfter === false ? "0" : "1"), { method: "POST", headers: authHeaders(), body: form });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) return { ok: false, error: data.error || "Dosya yüklenemedi." };
    return Object.assign({ ok: true }, data);
  } catch {
    return { ok: false, error: "Sunucuya ulaşılamadı. Arka ucun çalıştığından emin ol." };
  }
}

export async function sendControlFile(path, openAfter) {
  return controlAction("/api/control/files/send", { path: path, open: openAfter !== false });
}

export async function downloadControlFile(path) {
  try {
    const res = await fetch("/api/control/files/download?path=" + encodeURIComponent(path || ""), { headers: authHeaders() });
    if (!res.ok) return { ok: false, error: await readError(res, "Dosya indirilemedi.") };
    const blob = await res.blob();
    const name = (path || "").split("/").filter(Boolean).pop() || "athena-dosya";
    const href = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = href;
    a.download = name;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(href), 5000);
    return { ok: true, name: name };
  } catch {
    return { ok: false, error: "Dosya indirilemedi." };
  }
}
