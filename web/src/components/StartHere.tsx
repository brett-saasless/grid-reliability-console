import { useEffect, useRef } from "react";
import { Link } from "react-router-dom";
import type { GuideStep } from "../startHere";

const href = (base: string, to: string) => (to === "" ? base || "/" : `${base}/${to}`);

/** The Start here strip: in normal page flow, no overlay and no focus trap. */
export function StartHere({
  steps,
  heading,
  payoff,
  hidden,
  onHide,
  current = null,
  base = "",
  autoFocus = false,
}: {
  steps: GuideStep[];
  heading: string;
  payoff: string;
  hidden: boolean;
  onHide(): void;
  /** 0-based current step, or null off the path. */
  current?: number | null;
  /** Prefix that step links resolve against. */
  base?: string;
  /** Focus "Hide the guide" on mount (after the visitor restores the strip). */
  autoFocus?: boolean;
}) {
  const hideRef = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    if (autoFocus && !hidden) hideRef.current?.focus();
  }, [autoFocus, hidden]);
  if (hidden) return null;
  return (
    <nav aria-label="Start here" className="start-here">
      <div className="start-here-head">
        <strong>{heading}</strong>
        <button type="button" ref={hideRef} onClick={onHide}>
          Hide the guide
        </button>
      </div>
      <ol>
        {steps.map((s, i) => (
          <li key={s.title}>
            <Link to={href(base, s.to)} aria-current={current === i ? "step" : undefined}>
              {s.title}
            </Link>
            <span className="small muted">{s.detail}</span>
          </li>
        ))}
      </ol>
      {current === steps.length - 1 && <p className="start-here-payoff">{payoff}</p>}
    </nav>
  );
}
