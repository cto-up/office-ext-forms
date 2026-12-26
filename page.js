globalThis.formPage = (root, { send = overTheWeb, pick } = {}) => {
  /** The files that were picked, by the name of their input: no correction loses them. */
  const files = {};
  let form;
  let had;
  let sending = false;
  let typed = false;
  const one = (css, from = root) => from.querySelector(css);
  const all = (css, from = form) => [...from.querySelectorAll(css)];
  const put = (sentence, ...values) =>
    values.reduce((s, v) => s.replace(/%[ds]/, () => v), sentence);
  const megabytes = (n) =>
    (Math.ceil((n * 10) / 2 ** 20) / 10).toLocaleString(form.dataset.lang);

  function say(sentence) {
    const problem = one("[data-problem]");
    problem.textContent = sentence;
    problem.hidden = false;
    problem.scrollIntoView({ block: "center" });
    problem.dispatchEvent(new Event("said"));
  }

  function given(id) {
    const box = one(`[data-question="q-${id}"]`);
    if (!box || box.hidden) return [];
    return all("input, textarea, select", box).flatMap((e) => {
      if (e.type === "file") return (files[e.name] ?? []).map((f) => f.name);
      if (["checkbox", "radio"].includes(e.type) && !e.checked) return [];
      return e.value.trim() || [];
    });
  }

  /** Asks what the answers above call for. The service decides it again. */
  function follow() {
    for (const box of all("[data-show]")) {
      const { any, rules } = JSON.parse(box.dataset.show);
      const plain = (s = "") => s.trim().toLowerCase();
      const hit = ({ question, op, value }) => {
        const answers = given(question).map(plain);
        if (op === "empty") return !answers.length;
        if (op === "contains") return answers.some((a) => a.includes(plain(value)));
        return answers.includes(plain(value)) === (op === "is");
      };
      box.hidden = !(any ? rules.some(hit) : rules.every(hit));
      for (const e of all("input, textarea, select", box)) e.disabled = box.hidden;
    }
  }

  function wrongWith(input, f) {
    const { large, megabytes: most, empty, kind, size } = form.dataset;
    if (f.size > Number(size)) return put(large, f.name, megabytes(f.size), most);
    if (!f.size) return put(empty, f.name);
    const takes = input.accept.split(",");
    const end = f.name.slice(f.name.lastIndexOf(".")).toLowerCase();
    return takes.includes(end) || takes.includes(f.type) ? "" : put(kind, f.name, input.dataset.kinds);
  }

  function drawFiles(input) {
    const mine = files[input.name] ?? [];
    const most = Number(input.dataset.files);
    const wrong = mine.map((f) => wrongWith(input, f)).filter(Boolean);
    if (mine.length > most) wrong.push(put(form.dataset.many, mine.length, most, mine.length - most));
    input.parentElement.querySelector("[data-over]").textContent = wrong.join(" ");
    if (wrong.length) input.setAttribute("aria-invalid", "true");
    else input.removeAttribute("aria-invalid");
    input.parentElement.querySelector("[data-list]").replaceChildren(
      ...mine.map((f, i) => {
        const line = document.createElement("li");
        const name = document.createElement("span");
        name.textContent = `${f.name} (${megabytes(f.size)} ${form.dataset.unit})`;
        const remove = document.createElement("button");
        remove.type = "button";
        remove.className = "second";
        remove.textContent = "×";
        remove.setAttribute("aria-label", put(form.dataset.remove, f.name));
        remove.onclick = () => {
          mine.splice(i, 1);
          drawFiles(input);
          follow();
          input.focus();
        };
        line.append(name, remove);
        return line;
      })
    );
  }

  function add(input, more) {
    const mine = input.multiple ? (files[input.name] ?? []) : [];
    const is = (a, b) => a.name === b.name && a.size === b.size;
    files[input.name] = [...mine, ...more.filter((f) => !mine.some((o) => is(o, f)))];
    drawFiles(input);
    follow();
  }

  async function sendIt(later) {
    if (sending) return;
    if (!navigator.onLine) return say(form.dataset.offline);
    const bad = !later && all("input[type=file][aria-invalid]:not(:disabled)").find(
      (e) => e.parentElement.querySelector("[data-over]").textContent
    );
    if (bad) return bad.focus();
    const body = new FormData(form);
    if (later) body.set(later.name, later.value);
    for (const input of all("input[type=file]")) {
      body.delete(input.name);
      if (!input.disabled && !later)
        for (const f of files[input.name] ?? [])
          if (f.file) body.append(input.name, f.file, f.name);
          else body.append(input.name, f.id);
    }
    const button = later ?? one("[data-send]");
    const state = one("[data-sent]");
    sending = true;
    button.setAttribute("aria-disabled", "true");
    state.textContent = form.dataset.sending;
    try {
      const { html, done } = await send(body);
      const next = new DOMParser().parseFromString(html.replace(/<style[^]*?<\/style>/, ""), "text/html");
      const page = one(".sheet", next);
      if (!done && !one("form", next))
        return say([`${one("h1", page).textContent}.`, ...all("main p", page).map((p) => p.textContent)].join(" "));
      one(".sheet").replaceWith(page);
      if (root === document) document.title = next.title;
      if (one("form")) start();
      one("[autofocus]")?.focus();
    } catch (e) {
      say(e.sentence ?? form.dataset.notSent);
    } finally {
      sending = false;
      button.removeAttribute("aria-disabled");
      state.textContent = "";
    }
  }

  function start() {
    form = one("form");
    form.toggleAttribute("data-typed", typed);
    form.addEventListener("input", ({ target }) => {
      typed = true;
      form.dataset.typed = "";
      follow();
      const max = Number(target.dataset.max);
      if (!max) return;
      const over = [...target.value.trim()].length - max;
      target.parentElement.querySelector("[data-over]").textContent =
        over > 0 ? put(form.dataset.over, over) : "";
    });
    form.addEventListener("change", ({ target }) => {
      if (target.type === "file") {
        add(target, [...target.files].map((file) => ({ file, name: file.name, size: file.size, type: file.type })));
        target.value = "";
      }
      // A place is given once: whoever had it takes the one that is left.
      if (!had.has(target)) return;
      const other = all("[data-rank]").find(
        (s) => s !== target && s.dataset.rank === target.dataset.rank && s.value === target.value
      );
      if (other && target.value) had.set(other, (other.value = had.get(target)));
      had.set(target, target.value);
    });
    form.addEventListener("submit", (e) => {
      e.preventDefault();
      void sendIt(e.submitter?.name === "later" ? e.submitter : undefined);
    });
    for (const b of root.querySelectorAll("[data-copy]")) {
      b.hidden = false;
      b.onclick = () => {
        const box = b.previousElementSibling;
        box.focus();
        box.select();
        const did = document.execCommand("copy");
        b.parentElement.nextElementSibling.textContent = did ? b.dataset.copied : b.dataset.byHand;
      };
    }
    had = new Map(all("[data-rank]").map((s) => [s, s.value]));
    for (const p of all("[data-pick-again]")) p.hidden = true;
    for (const input of all("input[type=file]")) {
      if (files[input.name]) drawFiles(input);
      input.dataset.live = "";
      if (pick)
        input.addEventListener("click", async (e) => {
          e.preventDefault();
          add(input, await pick(Number(input.dataset.files)));
        });
    }
    follow();
  }

  start();
  return { send: () => sendIt() };
};

async function overTheWeb(body) {
  const answer = await fetch(document.querySelector("form").action, { method: "POST", body });
  // The address of what was sent: a reload, or the browser's history, finds it again.
  if (answer.redirected) {
    location.replace(answer.url);
    return new Promise(() => {});
  }
  return { html: await answer.text(), done: answer.ok };
}
