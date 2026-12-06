import { Fragment, useEffect, useRef, useState, type ReactNode } from "react";
import { errorMessage, request } from "../api";
import { isWorkspaceGone } from "../workspaceGone";

// AskMe: a side panel that answers questions about this app and its code.
// The conversation lives only in this panel; the server keeps none of it.

interface Turn {
  role: "user" | "assistant";
  text: string;
}

const starters = [
  "What does this app do, in two sentences?",
  "Why use STPA for a battery-backed data center?",
  "Who built this, and how?",
  "Where is the commissioning readiness logic in the code?",
];

// linkify turns bare https links into anchors without rendering any HTML
// from the answer.
function linkify(text: string): ReactNode[] {
  return text.split(/(https:\/\/[^\s)>\]]+)/g).map((part, i) =>
    part.startsWith("https://") ? (
      <a key={i} href={part} target="_blank" rel="noopener noreferrer">
        {part}
      </a>
    ) : (
      <Fragment key={i}>{part}</Fragment>
    ),
  );
}

interface StreamEvent {
  t: "text" | "error" | "done";
  v?: string;
  refused?: boolean;
  truncated?: boolean;
}

// ask streams one answer as newline-delimited JSON events, passing each text
// chunk to onText as it arrives.
async function ask(
  ws: string,
  turns: Turn[],
  page: string,
  onText: (t: string) => void,
): Promise<{ refused?: boolean; truncated?: boolean }> {
  // The page name helps AskMe answer "what am I looking at?". The persona is
  // already in the X-Persona header; no workspace data is sent.
  const res = await request("POST", `/api/w/${ws}/askme`, { messages: turns, page });
  if (!res.body) throw new Error("AskMe could not answer.");
  const reader = res.body.getReader();
  const dec = new TextDecoder();
  let buf = "";
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    buf += dec.decode(value, { stream: true });
    let nl: number;
    while ((nl = buf.indexOf("\n")) >= 0) {
      const line = buf.slice(0, nl);
      buf = buf.slice(nl + 1);
      if (!line.trim()) continue;
      const ev = JSON.parse(line) as StreamEvent;
      if (ev.t === "text" && ev.v) onText(ev.v);
      else if (ev.t === "error") throw new Error(ev.v ?? "AskMe could not answer.");
      else if (ev.t === "done") return { refused: ev.refused, truncated: ev.truncated };
    }
  }
  throw new Error("The answer was cut off; try again.");
}

// page is the open page as a breadcrumb and path, e.g.
// "Traceability › L-2 (/traceability#L-2)"; the workspace ID is never in it.
export function AskMe({ ws, page = "" }: { ws: string; page?: string }) {
  const [open, setOpen] = useState(false);
  // The launch animation (glow 15 s, icon 30 s, both CSS) runs until it ends
  // or AskMe is first opened.
  const [opened, setOpened] = useState(false);
  const [turns, setTurns] = useState<Turn[]>([]);
  const [draft, setDraft] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [status, setStatus] = useState("");
  const input = useRef<HTMLTextAreaElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const log = useRef<HTMLDivElement>(null);

  const panel = useRef<HTMLElement>(null);
  useEffect(() => {
    if (!open) return;
    input.current?.focus();
    // Escape closes the panel when focus is in it or on its button, never
    // when another dialog or menu has focus.
    const onKey = (e: KeyboardEvent) => {
      const at = document.activeElement;
      const ours = at === button.current || (at !== null && panel.current?.contains(at));
      if (e.key === "Escape" && ours) {
        setOpen(false);
      }
    };
    window.addEventListener("keydown", onKey);
    // The panel takes its own column on wide screens, so it never hides the
    // control that has focus; on narrow ones it covers the page, which is
    // made inert until the panel closes.
    document.body.classList.add("askme-open");
    const narrow = window.matchMedia("(max-width: 899px)").matches;
    const page = document.querySelector(".layout");
    if (narrow) page?.setAttribute("inert", "");
    return () => {
      window.removeEventListener("keydown", onKey);
      document.body.classList.remove("askme-open");
      page?.removeAttribute("inert");
    };
  }, [open]);
  useEffect(() => {
    log.current?.scrollTo({ top: log.current.scrollHeight });
  }, [turns]);

  // The pill is hidden while the panel is open, so focus goes back to it
  // only after it has re-rendered visible.
  const wasOpen = useRef(false);
  useEffect(() => {
    if (wasOpen.current && !open) button.current?.focus();
    wasOpen.current = open;
  }, [open]);

  const close = () => setOpen(false);

  const send = async (q: string) => {
    const question = q.trim();
    if (!question || busy) return;
    const history: Turn[] = [...turns, { role: "user", text: question }];
    setTurns([...history, { role: "assistant", text: "" }]);
    setDraft("");
    setErr(null);
    setBusy(true);
    input.current?.focus(); // a clicked starter question is about to disappear
    setStatus("Answering…");
    try {
      let got = "";
      const r = await ask(ws, history, page.slice(0, 200), (t) => {
        got += t;
        setTurns((ts) => ts.map((x, i) => (i === ts.length - 1 ? { ...x, text: x.text + t } : x)));
      });
      if (!got.trim()) {
        // No answer text (a decline): drop the exchange so the next question
        // still sends a valid conversation.
        setTurns(history.slice(0, -1));
        setStatus(
          r.refused
            ? "AskMe declined to answer that. Try asking about the app another way."
            : "AskMe had no answer for that.",
        );
      } else {
        setStatus(
          r.refused
            ? "AskMe declined to finish that answer."
            : r.truncated
              ? "Answer complete (cut short)."
              : "Answer complete.",
        );
      }
    } catch (e) {
      setErr(
        isWorkspaceGone(e)
          ? "This workspace is gone from the server, so AskMe can't answer here. Use Start a new workspace in the notice at the top of the page."
          : errorMessage(e),
      );
      setStatus("");
      setTurns(history.slice(0, -1)); // drop the unanswered question so the next one still alternates
      setDraft(question);
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <button
        ref={button}
        className={opened ? "askme-btn" : "askme-btn askme-pulse"}
        aria-expanded={open}
        aria-controls="askme-panel"
        hidden={open}
        onClick={() => {
          setOpened(true);
          if (open) close();
          else setOpen(true);
        }}
      >
        <svg className="askme-icon" viewBox="0 0 16 16" width="14" height="14" aria-hidden="true">
          <path d="M8 1.5l1.4 3.9 3.9 1.4-3.9 1.4L8 12.1 6.6 8.2 2.7 6.8l3.9-1.4z" />
          <path d="M13 10.5l.6 1.6 1.6.6-1.6.6-.6 1.6-.6-1.6-1.6-.6 1.6-.6z" />
        </svg>
        AskMe
      </button>
      {open && (
        <aside id="askme-panel" ref={panel} className="askme" aria-label="AskMe: questions about this app">
          <div className="row between">
            <h2 className="m-0">AskMe</h2>
            <button onClick={close} aria-label="Close AskMe">
              Close
            </button>
          </div>
          <p className="small muted">
            Answers about this app and its code, from Claude, using the project's public docs and code map. It
            can't see or change your workspace (it is told only your persona and the page you're on), and it
            can be wrong. Other topics: use your own AI assistant. Don't type personal or confidential
            information.
          </p>
          <div className="askme-log" ref={log}>
            {turns.length === 0 && (
              <ul className="askme-starters" aria-label="Example questions">
                {starters.map((s) => (
                  <li key={s}>
                    <button onClick={() => send(s)} disabled={busy}>
                      {s}
                    </button>
                  </li>
                ))}
              </ul>
            )}
            {turns.map((t, i) => (
              <div key={i} className={`askme-msg ${t.role}`}>
                <div className="small muted">{t.role === "user" ? "You" : "AskMe"}</div>
                <div className="askme-text">
                  {t.text ? (
                    linkify(t.text)
                  ) : busy && i === turns.length - 1 ? (
                    <span className="muted">…</span>
                  ) : null}
                </div>
              </div>
            ))}
          </div>
          <p className="small" role="status" aria-live="polite">
            {status}
          </p>
          {err && (
            <p className="small error-text" role="alert">
              {err}
            </p>
          )}
          <form
            onSubmit={(e) => {
              e.preventDefault();
              send(draft);
            }}
          >
            <label htmlFor="askme-input" className="small">
              Your question
            </label>
            <textarea
              id="askme-input"
              ref={input}
              rows={3}
              maxLength={2000}
              value={draft}
              onChange={(e) => setDraft(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter" && !e.shiftKey) {
                  e.preventDefault();
                  send(draft);
                }
              }}
            />
            <div className="row between">
              <button
                type="button"
                onClick={() => {
                  setTurns([]);
                  setErr(null);
                  setStatus("");
                }}
                disabled={busy || turns.length === 0}
              >
                New conversation
              </button>
              <button type="submit" className="primary" disabled={busy || !draft.trim()}>
                Ask
              </button>
            </div>
          </form>
        </aside>
      )}
    </>
  );
}
