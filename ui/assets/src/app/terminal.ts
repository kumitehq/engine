import { Terminal } from "@xterm/xterm";
import { AttachAddon } from "@xterm/addon-attach";
import { FitAddon } from "@xterm/addon-fit";
import { ClipboardAddon } from "@xterm/addon-clipboard";

const ls = window.localStorage;
const storageKey = "kumite-run";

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

const bg = (name: string, fallback: string) => {
  const value = getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  return value || fallback;
};

const initTerminal = () => {
  const el = $("terminal-screen");
  if (!el) return;

  const term = new Terminal({
    cursorBlink: !window.matchMedia("(prefers-reduced-motion: reduce)").matches,
    drawBoldTextInBrightColors: true,
    fontSize: 13,
    lineHeight: 1.2,
    fontFamily: "'JetBrains Mono', ui-monospace, SFMono-Regular, Menlo, Consolas, monospace",
    theme: {
      background: bg("--panel", "#16191e"),
      foreground: "#c6c9e8",
      cursor: "#c6c9e8",
      selectionBackground: "#33467c",
      black: "#15161e",
      red: "#f7768e",
      green: "#00895a",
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
  term.writeln("Connecting...");

  return { term, fit, el };
};

const setConnectionStr = (live: boolean) => {
  const conn = $("conn");
  if (conn) {
    conn.textContent = live ? "● LIVE" : "● DEAD";
    conn.className = live ? "live" : "dead";
  }
};

const setDimensions = (fit: FitAddon) => {
  const dims = fit.proposeDimensions();
  const info = $("sess-info");
  const token = ls.getItem(storageKey) || "?";
  if (info) {
    info.textContent = dims
      ? `${token} · Ubuntu 26.04 · ${dims.cols}×${dims.rows}`
      : `${token} · Ubuntu 26.04`;
  }
  return dims;
};

const observeResize = (el: HTMLElement, fit: FitAddon) => {
  let frame = 0;
  new ResizeObserver(() => {
    cancelAnimationFrame(frame);
    frame = requestAnimationFrame(() => {
      fit.fit();
      setDimensions(fit);
    });
  }).observe(el);
};

const handleInputs = (term: Terminal) => {
  // Count submitted commands. Blank lines do not count.
  let cmds = 0;
  let cur = "";

  term.onData((d) => {
    let i = 0;
    while (i < d.length) {
      const code = d.charCodeAt(i);
      if (code === 27 && d[i + 1] === "[") {
        // Skip the whole CSI sequence.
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

const mintToken = (): string => {
  // Fresh run token: minted locally, stored, and sent on every connect so a
  // reload reattaches to the same shell.
  const b = new Uint8Array(16);
  crypto.getRandomValues(b);

  const fresh = Array.from(b, (x) => x.toString(16).padStart(2, "0")).join("");
  try {
    ls.setItem(storageKey, fresh);
  } catch {}
  return fresh;
};

const loadOrMintToken = (): string => {
  try {
    const saved = ls.getItem(storageKey);
    if (saved) return saved;
  } catch {} // private mode = no resume

  return mintToken();
};

const connectSocket = (fit: FitAddon, token: string): WebSocket => {
  // Send fitted dimensions; both PTYs need the same width or long lines wrap.
  const params = new URLSearchParams({ resume: token });
  const dims = fit.proposeDimensions();
  if (dims) {
    params.set("cols", String(dims.cols));
    params.set("rows", String(dims.rows));
  }
  const proto = location.protocol === "https:" ? "wss:" : "ws:";
  return new WebSocket(`${proto}//${location.host}/ws?${params}`);
};

// restart posts the current token, drops the local token, and reloads.
const restart = (token: () => string, id: string, endpoint: string, confirmMsg?: string) => {
  $(id)?.addEventListener("click", async (e: Event) => {
    e.preventDefault();
    if (confirmMsg && !confirm(confirmMsg)) return;

    try {
      await fetch(endpoint, {
        method: "POST",
        headers: { "content-type": "application/json" },
        body: JSON.stringify({ token: token() }),
      });
    } catch {}

    try {
      ls.removeItem(storageKey);
    } catch {}
    location.reload();
  });
};

const handleReset = (token: () => string) => {
  // Restore: abandon the current session (shell killed, container destroyed,
  // the only way out of a wedged shell) and reload into a clean one for the
  // same scenario. The progress cookie is untouched.
  restart(token, "reset-btn", "/app/session/reset");

  // Reset progress: rewind the track to its first scenario (server re-seals the
  // cookie) and start clean there. Destructive of your place, so it asks.
  restart(
    token,
    "reset-progress-btn",
    "/app/progress/reset",
    "Reset progress back to the first scenario in this track?",
  );
};

const closeMessage = (ev: CloseEvent): string => {
  if (ev.reason) return ev.reason;

  switch (ev.code) {
    case 1001:
      return "The server is restarting. Please try again later.";
    case 1006:
      return "Could not open a session. Another session may be open, or the connection dropped.";
    case 1011:
      return "Could not start a session. Please try again later.";
    case 1013:
      return "Resources exhausted. Please try again later.";
    default:
      return "Connection closed.";
  }
};

const handleSocket = (term: Terminal, fit: FitAddon, ws: WebSocket, rotate?: () => string) => {
  let opened = false;

  ws.addEventListener("open", () => {
    opened = true;
    term.reset();
    term.loadAddon(new AttachAddon(ws)); // Load after open; it throws before.
    fit.fit();
    setDimensions(fit);
    setConnectionStr(true);
    term.focus();
  });

  ws.addEventListener("close", (ev) => {
    setConnectionStr(false);

    // A refused upgrade never opens. The usual cause is a resume token this
    // server will not accept any more, so take a fresh one once rather than
    // leaving the terminal dead until someone reloads.
    if (!opened && rotate) {
      handleSocket(term, fit, connectSocket(fit, rotate()), undefined);
      return;
    }

    term.writeln(`\r\n[${closeMessage(ev)}]`);
    term.writeln("[Reload to reconnect]");
  });

  ws.addEventListener("error", () => {
    setConnectionStr(false);
  });
};

const handleDevJump = (token: () => string) => {
  const form = document.querySelector<HTMLFormElement>(".dev-jump");
  if (!form) return;

  const input = form.querySelector<HTMLInputElement>("[name=token]");
  if (input) input.value = token();

  form.querySelector("select[name=to]")?.addEventListener("change", () => {
    if (input) input.value = token();
    form.requestSubmit();
  });
};

// The runbook asks for the keyboard back when its drawer closes.
document.addEventListener("kumite:focus-terminal", () => {
  document.querySelector<HTMLTextAreaElement>(".xterm-helper-textarea")?.focus();
});

const boot = () => {
  const io = initTerminal();
  if (!io) return;

  const { term, fit, el } = io;
  const state = { token: loadOrMintToken() };

  handleDevJump(() => state.token);
  handleReset(() => state.token);

  setDimensions(fit);
  observeResize(el, fit);
  handleInputs(term);

  const connect = () => {
    const ws = connectSocket(fit, state.token);
    handleSocket(term, fit, ws, () => {
      state.token = mintToken();
      return state.token;
    });
  };

  // The first fit runs before the web font is ready. Let xterm recompute its
  // cell metrics, then refit and only then connect so the PTY gets those rows.
  document.fonts.ready.then(() => {
    requestAnimationFrame(() =>
      requestAnimationFrame(() => {
        fit.fit();
        setDimensions(fit);
        connect();
      }),
    );
  });
};

boot();
