(() => {
  const form = document.querySelector("form");
  const problem = document.querySelector("[data-problem]");
  form.addEventListener("input", ({ target }) => {
    const max = Number(target.dataset.max);
    if (!max) return;
    const over = [...target.value.trim()].length - max;
    const says = target.parentElement.querySelector("p[data-over]");
    says.hidden = over <= 0;
    says.textContent = over > 0 ? form.dataset.over.replace("%d", over) : "";
  });
  form.addEventListener("submit", (e) => {
    if (navigator.onLine) return;
    e.preventDefault();
    problem.textContent = form.dataset.offline;
    problem.hidden = false;
    problem.scrollIntoView({ block: "center" });
  });
})();
