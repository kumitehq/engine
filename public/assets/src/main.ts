import "~/css/main.css";
// import htmx from "htmx.org";

import { Terminal } from "@xterm/xterm";
import { AttachAddon } from "@xterm/addon-attach";
import { FitAddon } from "@xterm/addon-fit";
import { ClipboardAddon } from "@xterm/addon-clipboard";

const ls = window.localStorage;
const storageKey = "tpg-session";

// https://shiqimei.github.io/posts/xterm-remote-terminal-clipboard-ux
const browserClipboard = {
  readText: async (selection: string) => {
    if (selection !== "c") return "";
    return navigator.clipboard.readText();
  },
  writeText: async (_: any, text: string) => {
    if (!text) return;
    await navigator.clipboard.writeText(text);
  },
};

const $ = (id: string) => document.getElementById(id);

const initTerminal = () => {
  const el = $("terminal");
  if (!el) return;

  const term = new Terminal({
    cursorBlink: !window.matchMedia("(prefers-reduced-motion: reduce)").matches,
    drawBoldTextInBrightColors: true,
    fontSize: 13,
    lineHeight: 1.2,
    fontFamily: "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace",
    theme: {
      background: "#16191e",
      foreground: "#c0caf5",
      cursor: "#c0caf5",
      selectionBackground: "#33467c",
      black: "#15161e",
      red: "#f7768e",
      green: "#9ece6a",
      yellow: "#e0af68",
      blue: "#7aa2f7",
      magenta: "#bb9af7",
      cyan: "#7dcfff",
      white: "#a9b1d6",
    },
  });

  const fit = new FitAddon();
  term.loadAddon(fit);

  const clip = new ClipboardAddon(undefined, browserClipboard);
  term.loadAddon(clip);

  term.open(el);
  fit.fit();
  term.focus();
  term.writeln("connecting...");

  return { term, fit };
};

const setConnectionStr = (live: boolean) => {
  const conn = $("conn");
  if (conn) {
    conn.textContent = live ? "● live" : "● dead";
    conn.className = live ? "live" : "dead";
  }
};

const setDimensions = (fit: FitAddon) => {
  const dims = fit.proposeDimensions();
  const info = $("sess-info");
  const token = ls.getItem(storageKey) || "?";
  if (dims && info) info.textContent = `${token} · Ubuntu 26.04 · ${dims.cols}×${dims.rows}`;
  return dims;
};

const handleInputs = (term: Terminal) => {
  // submitted commands counter: buffer the current line, count it only
  // if non-blank on Enter (bare newlines don't count). Backspace pops.
  // CSI sequences (arrows etc.) are skipped by char code — no regex
  // control escapes (linter flags those).
  let cmds = 0;
  let cur = "";

  term.onData((d) => {
    let i = 0;
    while (i < d.length) {
      const code = d.charCodeAt(i);
      if (code === 27 && d[i + 1] === "[") {
        // CSI: ESC [ params final-byte — skip the whole sequence
        let j = i + 2;
        while (j < d.length && ((d[j] >= "0" && d[j] <= "9") || d[j] === ";")) j++;
        i = j < d.length ? j + 1 : d.length;
        continue;
      }

      const ch = d[i];
      if (ch === "\r" || ch === "\n") {
        if (cur.trim().length > 0) {
          cmds += 1;
          const c = $("cmd-count");
          if (c) c.textContent = String(cmds);
        }
        cur = "";
      } else if (code === 127) {
        cur = cur.slice(0, -1);
      } else if (code >= 32 || code === 9) {
        cur += ch;
      }
      i += 1;
    }
  });
};

const handleHints = (term: Terminal) => {
  // progressive hints (cap 3, placeholder content until /scenarios wires up)
  let hints = 0;
  const btn = $("hint-btn") as HTMLButtonElement | null;
  const items = Array.from(document.querySelectorAll<HTMLLIElement>("#hints li"));
  const count = $("hint-count");

  btn?.addEventListener("click", () => {
    if (hints >= items.length || !btn) return;
    items[hints].hidden = false;
    hints += 1;
    if (count) count.textContent = `hints ${hints}/3`;
    if (hints >= items.length) {
      btn.disabled = true;
      btn.textContent = "no more hints";
    }
    term.focus();
  });
};

const loadOrMintToken = (): string => {
  // resume token: generated once, stored locally, sent on every connect
  // so reloads reattach to the same shell (sticky sessions).
  try {
    const saved = ls.getItem(storageKey);
    if (saved) return saved;
  } catch {
    /* private mode: fall through to minting, no resume */
  }

  const b = new Uint8Array(16);
  crypto.getRandomValues(b);

  const fresh = Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
  try {
    ls.setItem(storageKey, fresh);
  } catch {} // private browser mode
  return fresh;
};

const connectSocket = (fit: FitAddon, token: string): WebSocket => {
  // Send fitted dimensions so both PTYs agree on width — otherwise
  // long lines wrap/corrupt (container defaults to 80 cols).
  const params = new URLSearchParams({ resume: token });
  const dims = fit.proposeDimensions();
  if (dims) {
    params.set("cols", String(dims.cols));
    params.set("rows", String(dims.rows));
  }
  const proto = location.protocol === "https:" ? "wss:" : "ws:";
  return new WebSocket(`${proto}//${location.host}/ws?${params}`);
};

const handleReset = (token: string) => {
  // Reset session: abandon the current one server-side (shell killed,
  // container destroyed — the only way out of a wedged shell), drop the
  // token, and reload into a clean session. Any non-2xx (or unreachable
  // server) still reloads: worst case the old session lingers in grace
  // and the sweeper recycles it.
  $("reset-btn")?.addEventListener("click", async (e: Event) => {
    e.preventDefault();
    try {
      await fetch("/api/v1/sessions/reset", {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ token }),
      });
    } catch {
      /* unreachable: local reset below still gets a fresh shell */
    }
    try {
      ls.removeItem(storageKey);
    } catch {
      /* private mode */
    }
    location.reload();
  });
};

const handleSocket = (term: Terminal, fit: FitAddon, ws: WebSocket) => {
  ws.addEventListener("open", () => {
    term.reset();
    term.loadAddon(new AttachAddon(ws)); // OPEN now → no throw
    fit.fit();
    setDimensions(fit);
    setConnectionStr(true);
    term.focus();
  });

  ws.addEventListener("close", () => {
    setConnectionStr(false);
    term.writeln("\r\n[Socket disconnected. Reload to reconnect]");
  });

  ws.addEventListener("error", () => {
    setConnectionStr(false);
    term.writeln("\r\n[Connection error]");
  });

  window.addEventListener("resize", () => {
    fit.fit();
    setDimensions(fit);
  });
};

const main = () => {
  const io = initTerminal();
  if (!io) return; // no #terminal element: nothing to attach to

  const { term, fit } = io;
  const token = loadOrMintToken();
  const ws = connectSocket(fit, token);

  setDimensions(fit);
  handleInputs(term);
  handleHints(term);
  handleReset(token);
  handleSocket(term, fit, ws);
};

main();
