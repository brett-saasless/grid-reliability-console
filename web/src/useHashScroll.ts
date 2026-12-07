import { useEffect } from "react";
import { useLocation } from "react-router-dom";
import { safeDecode } from "./routes";

// useHashScroll scrolls to the element a URL hash names and focuses it. Page
// content loads after navigation and shifts the target, so it waits (up to
// 3 s) for the target to exist, then keeps it in place until its position has
// held for half a second. It stops at once if the visitor scrolls, presses a key or clicks.
export function useHashScroll() {
  const { pathname, hash } = useLocation();
  useEffect(() => {
    if (!hash) return;
    const id = safeDecode(hash.slice(1));
    let tries = 0;
    let stable = 0;
    let focused = false;
    const stop = () => window.clearInterval(t);
    const t = window.setInterval(() => {
      const el = document.getElementById(id);
      if (!el) {
        if (++tries > 30) stop();
        return;
      }
      const before = el.getBoundingClientRect().top;
      if (!focused) {
        focused = true;
        if (!el.matches("a[href], button, input, select, textarea, [tabindex]"))
          el.setAttribute("tabindex", "-1");
        el.focus({ preventScroll: true });
      }
      el.scrollIntoView();
      stable = Math.abs(el.getBoundingClientRect().top - before) < 1 && tries > 0 ? stable + 1 : 0;
      if (++tries > 30 || stable >= 5) stop();
    }, 100);
    const events = ["wheel", "touchmove", "keydown", "mousedown"] as const;
    for (const ev of events) window.addEventListener(ev, stop, { once: true });
    return () => {
      stop();
      for (const ev of events) window.removeEventListener(ev, stop);
    };
  }, [pathname, hash]);
}
