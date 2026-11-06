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
  // Keep the browser from treating the same Escape as "exit fullscreen".
  ev.preventDefault();
  ev.stopPropagation();
  menu.open = false;
  menu.querySelector<HTMLElement>("summary")?.focus();
});

// End-of-track dialog: htmx swaps it in, so open it as a modal once it exists.
// Only newly added dialogs are opened. Watching every DOM mutation and opening
// any closed dialog made "Stay" impossible: terminal output mutated the page
// and this observer immediately reopened the dialog.
const openDialog = (dlg: HTMLDialogElement): void => {
  if (!dlg.open) dlg.showModal();
  if (dlg.dataset.escapeBound) return;
  dlg.dataset.escapeBound = "1";
  dlg.addEventListener("keydown", (ev) => {
    if (ev.key !== "Escape") return;
    // Keep the browser from treating the same Escape as "exit fullscreen".
    ev.preventDefault();
    ev.stopPropagation();
    dlg.close();
  });
};

const openNewEndModal = (root: ParentNode): void => {
  if (root instanceof HTMLDialogElement && root.matches("dialog.end-modal")) {
    openDialog(root);
  }
  root.querySelectorAll<HTMLDialogElement>("dialog.end-modal").forEach(openDialog);
};

openNewEndModal(document);
new MutationObserver((mutations) => {
  for (const mutation of mutations) {
    mutation.addedNodes.forEach((node) => {
      if (node instanceof Element) openNewEndModal(node);
    });
  }
}).observe(document.body, {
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
