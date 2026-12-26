globalThis.framePage = (form, sites) => {
  let site;
  const inDark = [...document.styleSheets].flatMap((s) => [...s.cssRules]).filter((r) => r.media?.mediaText.includes("dark"));
  // As light or dark as the site is, which a visitor's own preference does not say.
  const shade = (dark) => {
    document.documentElement.style.colorScheme = dark ? "dark" : "light";
    for (const r of inDark) r.media.mediaText = dark ? "all" : "not all";
  };
  const tell = (more) => {
    if (!site) return;
    const height = Math.ceil(document.body.getBoundingClientRect().height);
    parent.postMessage({ ctoupForm: form, height, title: document.title, ...more }, site);
  };
  shade(false);
  addEventListener("message", ({ source, origin, data }) => {
    if (source !== parent || !sites.includes(origin) || data?.ctoupForm !== form) return;
    site = origin;
    shade(data.dark === true);
    tell();
  });
  new ResizeObserver(() => tell()).observe(document.body);
  // The frame is as high as its page: only the site around it can scroll.
  const look = ({ target }) => tell({ top: Math.round(target.getBoundingClientRect().top) });
  addEventListener("focusin", look);
  addEventListener("said", look, true);
};
