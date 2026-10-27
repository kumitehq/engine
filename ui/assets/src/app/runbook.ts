// The runbook is a column on wide screens and a slide-out drawer on narrow
// ones. Only the drawer state needs script; the column ignores it.
const runbook = document.getElementById("runbook");
const toggle = document.getElementById("runbook-btn");
const scrim = document.querySelector<HTMLElement>(".runbook-scrim");

if (runbook && toggle) {
  const mobile = window.matchMedia("(max-width: 47.99rem)");
  let open = false;

  const setOpen = (next: boolean, moveFocus = true) => {
    open = next && mobile.matches;

    runbook.classList.toggle("is-open", open);
    scrim?.classList.toggle("is-open", open);
    toggle.setAttribute("aria-expanded", String(open));
    runbook.inert = mobile.matches && !open;

    if (!moveFocus) return;
    if (open) runbook.querySelector<HTMLElement>("button, a")?.focus();
    else if (mobile.matches) toggle.focus();
  };

  toggle.addEventListener("click", () => setOpen(!open));
  runbook.querySelector(".runbook-close")?.addEventListener("click", () => setOpen(false));
  scrim?.addEventListener("click", () => setOpen(false));

  document.addEventListener("keydown", (ev) => {
    if (ev.key === "Escape" && open) setOpen(false);
  });

  mobile.addEventListener("change", () => setOpen(false, false));

  runbook.inert = mobile.matches;
}
