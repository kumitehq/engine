const runbook = document.getElementById("runbook");
const toggle = document.getElementById("runbook-btn");
const scrim = document.querySelector<HTMLElement>(".runbook-scrim");
const workbench = document.querySelector<HTMLElement>(".workbench");
const pin = document.querySelector<HTMLButtonElement>("[data-runbook-pin]");
const wide = window.matchMedia("(min-width: 48rem)");
const storageKey = "kumite-runbook-pinned";

if (runbook && toggle) {
  const stored = () => {
    try {
      return localStorage.getItem(storageKey);
    } catch {
      return null;
    }
  };
  const persist = (value: boolean) => {
    try {
      localStorage.setItem(storageKey, value ? "1" : "0");
    } catch {}
  };

  let pinned = stored() !== "0";
  let open = !wide.matches;

  const docked = () => pinned && wide.matches;

  const apply = (moveFocus = false) => {
    const isDocked = docked();

    workbench?.classList.toggle("is-pinned", isDocked);
    document.body.classList.toggle("runbook-pinned", isDocked);
    runbook.classList.toggle("is-open", open || isDocked);
    runbook.inert = !(open || isDocked);
    scrim?.classList.toggle("is-open", open && !isDocked);

    toggle.setAttribute("aria-expanded", String(open || isDocked));
    pin?.setAttribute("aria-pressed", String(pinned));
    pin?.setAttribute("aria-label", pinned ? "Unpin runbook" : "Pin runbook");

    if (!moveFocus) return;
    if (open && !isDocked) runbook.querySelector<HTMLElement>("button, a")?.focus();
    else document.dispatchEvent(new CustomEvent("kumite:focus-terminal"));
  };

  const toggleOpen = () => {
    if (docked()) return;
    open = !open;
    apply(true);
  };

  const setPinned = (next: boolean) => {
    pinned = next;
    open = next;
    persist(next);
    apply(true);
  };

  toggle.addEventListener("click", toggleOpen);
  runbook.querySelector(".runbook-close")?.addEventListener("click", () => {
    if (docked()) return;
    open = false;
    apply(true);
  });
  scrim?.addEventListener("click", () => {
    if (docked()) return;
    open = false;
    apply(true);
  });
  pin?.addEventListener("click", () => setPinned(!pinned));

  document.addEventListener("keydown", (ev) => {
    if (ev.key !== "Escape" || !open || docked()) return;
    ev.preventDefault();
    ev.stopPropagation();
    open = false;
    apply(true);
  });

  wide.addEventListener("change", () => {
    open = wide.matches ? pinned : true;
    apply();
  });

  apply(open && !wide.matches);
}
