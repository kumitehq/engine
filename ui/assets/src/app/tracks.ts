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
