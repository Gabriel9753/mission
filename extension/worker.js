import { ClipperError, errorKey, forgetConnection, hasOrigin, message, readSettings, saveClip, webURL } from "./connection.js";

const activeClips = new Set();
const extractorFiles = ["vendor/readability.js", "vendor/turndown.js", "vendor/turndown-plugin-gfm.js"];
const videoHosts = new Set(["youtube.com", "www.youtube.com", "m.youtube.com", "music.youtube.com", "youtu.be", "www.youtu.be", "youtube-nocookie.com", "www.youtube-nocookie.com"]);

function clipMarkdown(markdown) {
  const limit = 116 * 1024;
  const bytes = new TextEncoder().encode(markdown);
  if (bytes.length <= limit) return markdown;
  const clipped = new TextDecoder().decode(bytes.subarray(0, limit - 32)).replace(/\uFFFD$/, "");
  const lastParagraph = clipped.lastIndexOf("\n\n");
  const accepted = (lastParagraph > limit / 2 ? clipped.slice(0, lastParagraph) : clipped).trimEnd();
  let fence = "";
  for (const line of accepted.split("\n")) {
    const marker = /^ {0,3}(`{3,}|~{3,})(.*)$/.exec(line);
    if (!marker) continue;
    if (!fence) fence = marker[1];
    else if (fence[0] === marker[1][0] && marker[1].length >= fence.length && !marker[2].trim()) fence = "";
  }
  return accepted + (fence && fence.length <= 64 ? "\n" + fence : "") + "\n\n…";
}

async function extract(tab, source) {
  const target = { tabId: tab.id };
  try {
    await chrome.scripting.executeScript({ target, files: extractorFiles });
    const [frame] = await chrome.scripting.executeScript({ target, files: ["extract.js"] });
    const article = frame?.result;
    if (webURL(article?.url)?.href === source.href && typeof article.markdown === "string" && article.markdown.trim()) {
      return { title: String(article.title ?? "").slice(0, 400), markdown: clipMarkdown(article.markdown) };
    }
  } catch {
    // Pages that cannot be read from the active tab can still be saved as links.
  }
  return { title: "", markdown: "" };
}

async function indicate(tab, key, badge, color, ideaURL) {
  const status = { key };
  if (ideaURL) status.ideaURL = ideaURL;
  const tabId = tab.id;
  await Promise.allSettled([
    chrome.storage.session.set({ lastClip: status }),
    chrome.action.setBadgeBackgroundColor({ tabId, color }),
    chrome.action.setBadgeText({ tabId, text: badge }),
    chrome.action.setTitle({ tabId, title: message(key) }),
  ]);
}

export async function clipTab(tab) {
  if (!Number.isInteger(tab.id) || activeClips.has(tab.id)) return;
  activeClips.add(tab.id);
  let connection;
  try {
    ({ connection } = await readSettings());
    if (!connection) throw new ClipperError("loginRequired");
    const source = webURL(tab.url);
    if (!source) throw new ClipperError("unsupportedPage");
    if (!await hasOrigin(connection.origin)) throw new ClipperError("permissionDenied");
    await indicate(tab, "clipPending", "…", "#467570");
    const video = videoHosts.has(source.hostname.replace(/\.$/, ""));
    const article = video ? { title: "", markdown: "" } : await extract(tab, source);
    const id = await saveClip(connection, { url: source.href, ...article, key: crypto.randomUUID() });
    const ideaURL = connection.origin + "/#/ideen?idee=" + id;
    await indicate(tab, video || article.markdown ? "clipSuccess" : "clipLinkFallback", "✓", "#286a54", ideaURL);
    return id;
  } catch (error) {
    const key = errorKey(error, "saveFailed");
    if (key === "expired" && connection) await forgetConnection(connection).catch(() => {});
    await indicate(tab, key, "!", "#9c3d46");
    if (["loginRequired", "expired", "permissionDenied"].includes(key)) {
      await chrome.runtime.openOptionsPage().catch(() => {});
    }
  } finally {
    activeClips.delete(tab.id);
  }
}

chrome.action.onClicked.addListener((tab) => { void clipTab(tab); });
