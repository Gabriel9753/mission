import { errorKey, forgetConnection, grantOrigin, hasOrigin, message, readSettings, removeOrigin, serverOrigin, signIn, signOut } from "./connection.js";

const byId = (id) => document.getElementById(id);
const form = byId("login-form");
const server = byId("server");
const username = byId("username");
const password = byId("password");
const logout = byId("logout");
const reconnect = byId("reconnect");
const feedback = byId("feedback");
const openIdea = byId("open-idea");
let connected = null;
let busy = false;

document.documentElement.lang = chrome.i18n.getUILanguage();
for (const node of document.querySelectorAll("[data-message]")) {
  node.textContent = message(node.dataset.message);
}

function showFeedback(key = "", error = false) {
  feedback.textContent = key ? message(key) : "";
  feedback.classList.toggle("is-error", error);
}

function setBusy(state) {
  busy = state;
  for (const control of [server, username, password, byId("login"), logout, reconnect]) control.disabled = state;
}

async function showSettings() {
  const { connection, server: savedServer } = await readSettings();
  connected = connection ?? null;
  form.hidden = Boolean(connected);
  byId("connected").hidden = !connected;
  if (connected) {
    byId("account").textContent = message("connectedAs", [connected.username]);
    byId("origin").textContent = connected.origin;
    reconnect.hidden = await hasOrigin(connected.origin);
  } else {
    server.value = server.value || savedServer || "";
  }
}

function showClip(clip) {
  byId("last-clip").hidden = !clip;
  byId("clip-result").textContent = clip ? message(clip.key) : "";
  byId("clip-result").classList.toggle("is-error", Boolean(clip && !clip.ideaURL && clip.key !== "clipPending"));
  openIdea.hidden = !clip?.ideaURL;
  if (clip?.ideaURL) openIdea.href = clip.ideaURL;
  else openIdea.removeAttribute("href");
}

form.addEventListener("submit", async (event) => {
  event.preventDefault();
  if (busy) return;
  let origin;
  try {
    origin = serverOrigin(server.value);
  } catch (error) {
    showFeedback(errorKey(error, "invalidServer"), true);
    server.focus();
    return;
  }
  const name = username.value.trim();
  const secret = password.value;
  setBusy(true);
  showFeedback("connecting");
  try {
    await grantOrigin(origin);
    await signIn(origin, name, secret);
    await chrome.storage.session.remove("lastClip");
    await showSettings();
    showFeedback();
  } catch (error) {
    showFeedback(errorKey(error, "authFailed"), true);
  } finally {
    password.value = "";
    setBusy(false);
  }
});

reconnect.addEventListener("click", async () => {
  if (busy || !connected) return;
  setBusy(true);
  try {
    await grantOrigin(connected.origin);
    await showSettings();
    showFeedback();
  } catch (error) {
    showFeedback(errorKey(error, "permissionDenied"), true);
  } finally {
    setBusy(false);
  }
});

logout.addEventListener("click", async () => {
  if (busy || !connected) return;
  const connection = connected;
  setBusy(true);
  showFeedback("disconnecting");
  let confirmed = true;
  try {
    await signOut(connection);
  } catch (error) {
    confirmed = error?.status === 401;
  }
  try {
    await forgetConnection(connection);
    await chrome.storage.session.remove("lastClip");
    await removeOrigin(connection.origin).catch(() => {});
    await showSettings();
    showFeedback(confirmed ? "disconnected" : "localDisconnect", !confirmed);
  } catch {
    showFeedback("authFailed", true);
  } finally {
    setBusy(false);
  }
});

chrome.storage.onChanged.addListener((changes, area) => {
  if (area !== "session" || !changes.lastClip) return;
  const clip = changes.lastClip.newValue;
  showClip(clip);
  if (clip?.key === "expired" && !busy) void showSettings();
});

async function initialize() {
  const { lastClip } = await chrome.storage.session.get("lastClip");
  showClip(lastClip);
  await showSettings();
}
void initialize().catch(() => showFeedback("authFailed", true));
