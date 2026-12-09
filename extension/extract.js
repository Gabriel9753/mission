(() => {
  const maximumElements = 26000;
  const source = document.body;
  if (!source) return null;
  const originals = source.querySelectorAll("*");
  if (originals.length > maximumElements) return null;

  const snapshot = document.cloneNode(true);
  const copies = snapshot.body.querySelectorAll("*");
  const irrelevant = "script, style, noscript, template, iframe, object, embed, video, audio, canvas, svg, form, input, button, select, nav, footer, [role=dialog], [hidden], [aria-hidden=true]";

  function absolute(raw) {
    if (!raw) return "";
    try {
      const url = new URL(raw, document.baseURI);
      return ["http:", "https:"].includes(url.protocol) && !url.username && !url.password ? url.href : "";
    } catch {
      return "";
    }
  }

  function linkImage(original, copy) {
    const alt = original.getAttribute("alt")?.trim();
    const url = absolute(original.currentSrc || original.getAttribute("src"));
    if (!alt) {
      copy.remove();
    } else if (!url || copy.parentElement?.closest("a")) {
      copy.replaceWith(snapshot.createTextNode(alt));
    } else {
      const link = snapshot.createElement("a");
      link.href = url;
      link.textContent = alt;
      copy.replaceWith(link);
    }
  }

  for (let index = 0; index < originals.length; index += 1) {
    const original = originals[index];
    const copy = copies[index];
    if (!copy?.isConnected) continue;
    if (original.matches(irrelevant)) {
      copy.remove();
      continue;
    }
    const style = getComputedStyle(original);
    if (style.display === "none" || style.visibility === "hidden" || style.visibility === "collapse" ||
        style.contentVisibility === "hidden" || style.opacity === "0") {
      copy.remove();
      continue;
    }
    if (original.tagName === "IMG") {
      linkImage(original, copy);
    } else if (original.tagName === "A") {
      const href = absolute(original.getAttribute("href"));
      if (href) copy.setAttribute("href", href);
      else copy.removeAttribute("href");
    }
  }

  // Keep the content detached so Markdown conversion never inserts article HTML.
  const reader = new Readability(snapshot.cloneNode(true), {
    maxElemsToParse: maximumElements,
    keepClasses: true,
    serializer: (node) => node,
  });
  const parsed = reader.parse();
  const fallback = snapshot.querySelector("article, main, [role=main]");
  const article = parsed?.content ?? fallback;
  const prose = article?.textContent?.trim() ?? "";
  if (prose.length < 160) return null;

  const converter = new TurndownService({
    headingStyle: "atx",
    codeBlockStyle: "fenced",
    bulletListMarker: "-",
    emDelimiter: "_",
  });
  converter.use(turndownPluginGfm.gfm);
  converter.addRule("sourceLink", {
    filter: (node) => node.nodeName === "A" && node.hasAttribute("href"),
    replacement: (content, node) => {
      const href = absolute(node.getAttribute("href"));
      if (!href || !content.trim()) return content;
      return "[" + content + "](<" + href.replaceAll("<", "%3C").replaceAll(">", "%3E") + ">)";
    },
  });

  const title = parsed?.title?.trim() || snapshot.title.trim();
  const top = article.querySelector("h1");
  if (top?.textContent.trim() === title) top.remove();
  const markdown = converter.turndown(article).trim();
  return markdown ? { url: location.href, title, markdown } : null;
})();
