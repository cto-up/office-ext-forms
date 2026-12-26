(() => {
  const script = document.currentScript;
  const form = script.dataset.form ?? "";
  const address = new URL(`e-${encodeURIComponent(form)}`, script.src).href;
  const french = document.documentElement.lang.toLowerCase().startsWith("fr");
  const frame = document.createElement("iframe");
  frame.src = address;
  frame.title = french ? "Formulaire" : "Form";
  frame.style.cssText = "display:block;width:100%;height:30rem;border:0";
  let known = false;
  let pages = 0;

  function dark() {
    const scheme = getComputedStyle(document.documentElement).colorScheme;
    return /dark/.test(scheme) && (!/light/.test(scheme) || matchMedia("(prefers-color-scheme: dark)").matches);
  }

  function look(top) {
    const at = frame.getBoundingClientRect().top + top;
    if (at < 0 || at > innerHeight - 80) scrollBy({ top: at - 80 });
  }

  // A sandboxed page has no origin to name: only a site its author listed can
  // frame it, and only that frame is listened to.
  addEventListener("message", ({ source, origin, data }) => {
    if (source !== frame.contentWindow || origin !== "null" || data?.ctoupForm !== form) return;
    known = true;
    const { height, title, top } = data;
    if (Number.isFinite(height)) frame.style.height = `${Math.min(Math.max(height, 100), 30000)}px`;
    if (typeof title === "string") frame.title = title.slice(0, 200);
    if (Number.isFinite(top)) look(top);
  });
  frame.addEventListener("load", () => {
    frame.contentWindow.postMessage({ ctoupForm: form, dark: dark() }, "*");
    if (pages++ && frame.getBoundingClientRect().top < 0) look(0);
  });
  script.after(frame);

  setTimeout(() => {
    if (known) return;
    const link = document.createElement("a");
    link.href = new URL(encodeURIComponent(form), script.src).href;
    link.textContent = french ? "Ouvrir le formulaire" : "Open the form";
    frame.replaceWith(link);
  }, 8000);
})();
