// The runbook is an overlay drawer at every width. The terminal keeps the
// whole surface; the drawer only appears when it is asked for.
const runbook = document.getElementById("runbook");
const toggle = document.getElementById("runbook-btn");
const scrim = document.querySelector<HTMLElement>(".runbook-scrim");

if (runbook && toggle) {
  let open = false;

  const setOpen = (next: boolean, moveFocus = true) => {
    open = next;

    runbook.classList.toggle("is-open", open);
    scrim?.classList.toggle("is-open", open);
    toggle.setAttribute("aria-expanded", String(open));
    runbook.inert = !open;

    if (!moveFocus) return;
    if (open) runbook.querySelector<HTMLElement>("button, a")?.focus();
    else document.dispatchEvent(new CustomEvent("kumite:focus-terminal"));
  };

  toggle.addEventListener("click", () => setOpen(!open));
  runbook.querySelector(".runbook-close")?.addEventListener("click", () => setOpen(false));
  scrim?.addEventListener("click", () => setOpen(false));

  document.addEventListener("keydown", (ev) => {
    if (ev.key !== "Escape" || !open) return;
    // Keep the browser from treating the same Escape as "exit fullscreen".
    ev.preventDefault();
    ev.stopPropagation();
    setOpen(false);
  });

  // Open on load: the runbook is the task brief, so the first screen should
  // say what to do. Closing it is one click, and it stays closed until reload.
  setOpen(true);
}
