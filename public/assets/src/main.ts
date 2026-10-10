import "~/css/main.css";

import { Terminal } from "@xterm/xterm";
import { AttachAddon } from "@xterm/addon-attach";
import { FitAddon } from "@xterm/addon-fit";
import { ClipboardAddon } from "@xterm/addon-clipboard";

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

const main = () => {
  const el = $("terminal");
  if (!el) return;

  const still = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  const term = new Terminal({
    cursorBlink: !still,
    drawBoldTextInBrightColors: true,
    // page CSS does NOT affect the canvas — size lives here
    fontSize: 14,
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

  const setConn = (live: boolean) => {
    const conn = $("conn");
    if (conn) {
      conn.textContent = live ? "● live" : "● dead";
      conn.className = live ? "live" : "dead";
    }
  };

  const setDims = () => {
    const dims = fit.proposeDimensions();
    const info = $("sess-info");
    if (dims && info) info.textContent = `sess — · ubuntu · ${dims.cols}×${dims.rows}`;
    return dims;
  };
  setDims();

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
      // CSI: ESC [ params final-byte — skip the whole sequence
      if (code === 27 && d[i + 1] === "[") {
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

  // Send fitted dimensions so both PTYs agree on width — otherwise
  // long lines wrap/corrupt (container defaults to 80 cols).
  // resume token: generated once, stored locally, sent on every connect
  // so reloads reattach to the same shell (sticky sessions).
  let token = null;
  try {
    token = localStorage.getItem("tpg-session");
  } catch {
    /* private mode: fresh token every load, no resume */
  }
  if (!token) {
    const b = new Uint8Array(16);
    crypto.getRandomValues(b);
    token = Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
    try {
      localStorage.setItem("tpg-session", token);
    } catch {
      /* private mode */
    }
  }
  const params = new URLSearchParams({ resume: token });
  const dims = fit.proposeDimensions();
  if (dims) {
    params.set("cols", String(dims.cols));
    params.set("rows", String(dims.rows));
  }
  const proto = location.protocol === "https:" ? "wss:" : "ws:";
  const ws = new WebSocket(`${proto}//${location.host}/ws?${params}`);

  ws.addEventListener("open", () => {
    term.reset();
    term.loadAddon(new AttachAddon(ws)); // OPEN now → no throw
    fit.fit();
    setDims();
    setConn(true);
    term.focus();
  });

  ws.addEventListener("close", () => {
    setConn(false);
    term.writeln("\r\n[disconnected — reload to reconnect]");
  });
  ws.addEventListener("error", () => {
    setConn(false);
    term.writeln("\r\n[connection error]");
  });
  window.addEventListener("resize", () => {
    fit.fit();
    setDims();
  });
};

main();
