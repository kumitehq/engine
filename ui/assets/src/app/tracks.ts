// <details> has no outside-click behaviour of its own: close the track menu
// when a click lands anywhere else, and on Escape.
document.addEventListener("click", (ev) => {
  const menu = document.querySelector<HTMLDetailsElement>("details.tracks[open]");
  if (!menu) return;
  const target = ev.target;
  if (target instanceof Node && menu.contains(target)) return;
  menu.open = false;
});

document.addEventListener("keydown", (ev) => {
  if (ev.key !== "Escape") return;
  const menu = document.querySelector<HTMLDetailsElement>("details.tracks[open]");
  if (!menu) return;
  menu.open = false;
  menu.querySelector<HTMLElement>("summary")?.focus();
});

// End-of-track dialog: htmx swaps it in, so open it as a modal once it exists.
const openEndModal = (): void => {
  document.querySelectorAll<HTMLDialogElement>("dialog.end-modal").forEach((dlg) => {
    if (!dlg.open) dlg.showModal();
  });
};
openEndModal();
new MutationObserver(openEndModal).observe(document.body, {
  childList: true,
  subtree: true,
});

// Close on the X, the Close button, or a click on the backdrop.
document.addEventListener("click", (ev) => {
  const target = ev.target as HTMLElement | null;
  const closer = target?.closest<HTMLElement>("[data-end-close]");
  if (closer) {
    ev.preventDefault();
    closer.closest("dialog")?.close();
    return;
  }
  if (target instanceof HTMLDialogElement) target.close();
});
