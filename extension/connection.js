export function message(key, substitutions) {
  return chrome.i18n.getMessage(key, substitutions);
}

export class ClipperError extends Error {
  constructor(key, status = 0) {
    super(key);
    this.key = key;
    this.status = status;
  }
}

export function errorKey(error, fallback) {
  return error instanceof ClipperError ? error.key : fallback;
}

export function webURL(raw) {
  if (typeof raw !== "string" || !raw || raw.length > 4096) return null;
  try {
    const url = new URL(raw);
    if (!["http:", "https:"].includes(url.protocol) || url.username || url.password) return null;
    return url;
  } catch {
    return null;
  }
}

export function serverOrigin(raw) {
  const url = webURL(raw.trim());
  if (!url || url.pathname !== "/" || url.search || url.hash) throw new ClipperError("invalidServer");
  return url.origin;
}

function hostPattern(origin) {
  return { origins: [origin + "/*"] };
}

export async function grantOrigin(origin) {
  if (!await chrome.permissions.request(hostPattern(origin))) throw new ClipperError("permissionDenied");
}

export function hasOrigin(origin) {
  return chrome.permissions.contains(hostPattern(origin));
}

export function removeOrigin(origin) {
  return chrome.permissions.remove(hostPattern(origin));
}

let settingsDB;
function openSettings() {
  settingsDB ??= new Promise((resolve, reject) => {
    const request = indexedDB.open("mission-clipper", 1);
    request.onupgradeneeded = () => request.result.createObjectStore("settings");
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(request.error);
  });
  return settingsDB;
}

// The extension origin owns the database. Article extraction runs under the tab's origin.
async function connectionRecord(mode, action) {
  const db = await openSettings();
  return new Promise((resolve, reject) => {
    const tx = db.transaction("settings", mode);
    const request = action(tx.objectStore("settings"));
    tx.oncomplete = () => resolve(request.result);
    tx.onabort = () => reject(tx.error);
  });
}

export async function readSettings() {
  const record = await connectionRecord("readonly", store => store.get("server"));
  return { connection: record?.token ? record : null, server: record?.origin };
}

export function forgetConnection(connection) {
  return connectionRecord("readwrite", store => {
    const request = store.get("server");
    request.onsuccess = () => {
      if (request.result?.token === connection.token) store.put({ origin: connection.origin }, "server");
    };
    return request;
  });
}

async function post(origin, path, { token, data } = {}) {
  const headers = { Accept: "application/json" };
  if (token) headers.Authorization = "Bearer " + token;
  if (data !== undefined) headers["Content-Type"] = "application/json";
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 12000);
  try {
    const response = await fetch(origin + "/api/v1/clipper/" + path, {
      method: "POST", credentials: "omit", redirect: "error", cache: "no-store",
      signal: controller.signal, headers, body: data === undefined ? undefined : JSON.stringify(data),
    });
    if (response.status === 401) throw new ClipperError(path === "login" ? "wrongCredentials" : "expired", 401);
    if (response.status === 404) throw new ClipperError("invalidResponse", 404);
    if (response.status === 429) throw new ClipperError("rateLimited", 429);
    if (!response.ok) throw new ClipperError(path === "login" ? "authFailed" : "saveFailed", response.status);
    if (response.status === 204) return;
    return await response.json().catch(() => { throw new ClipperError(controller.signal.aborted ? "offline" : "invalidResponse"); });
  } catch (error) {
    if (error instanceof ClipperError) throw error;
    throw new ClipperError("offline");
  } finally {
    clearTimeout(timeout);
  }
}

export async function signIn(origin, username, password) {
  const payload = await post(origin, "login", { data: { username, password } });
  if (typeof payload?.token !== "string" || !/^[A-Za-z0-9_-]{20,256}$/.test(payload.token) || typeof payload.username !== "string") {
    throw new ClipperError("invalidResponse");
  }
  const connection = { origin, token: payload.token, username: payload.username };
  try {
    await connectionRecord("readwrite", store => store.put(connection, "server"));
  } catch (error) {
    await signOut(connection).catch(() => {});
    throw error;
  }
  return connection;
}

export function signOut(connection) {
  return post(connection.origin, "logout", { token: connection.token });
}

export async function saveClip(connection, data) {
  const payload = await post(connection.origin, "ideas", { token: connection.token, data });
  if (!Number.isSafeInteger(payload?.id) || payload.id <= 0) throw new ClipperError("invalidResponse");
  return payload.id;
}
