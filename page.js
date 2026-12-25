globalThis.formPage = (root) => {
  const form = root.querySelector("form");
  const problem = root.querySelector("[data-problem]");
  form.addEventListener("input", ({ target }) => {
    const max = Number(target.dataset.max);
    if (!max) return;
    const over = [...target.value.trim()].length - max;
    target.parentElement.querySelector("[data-over]").textContent =
      over > 0 ? form.dataset.over.replace("%d", over) : "";
  });
  // A place is given once: whoever had it takes the one that is left.
  const places = [...form.querySelectorAll("[data-rank]")];
  const had = new Map(places.map((s) => [s, s.value]));
  form.addEventListener("change", ({ target }) => {
    if (!had.has(target)) return;
    const other = places.find(
      (s) =>
        s !== target &&
        s.dataset.rank === target.dataset.rank &&
        s.value === target.value
    );
    if (other && target.value) had.set(other, (other.value = had.get(target)));
    had.set(target, target.value);
  });
  form.addEventListener("submit", (e) => {
    if (navigator.onLine) return;
    e.preventDefault();
    problem.textContent = form.dataset.offline;
    problem.hidden = false;
    problem.scrollIntoView({ block: "center" });
  });
};
