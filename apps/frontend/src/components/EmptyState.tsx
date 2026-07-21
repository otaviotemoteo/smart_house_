import { useEffect, useRef, useState } from 'react';

/** The one command that produces the first visible result (run from repo root). */
const FIRST_DEVICE_COMMAND = 'make sim-on';

interface EmptyStateProps {
  /** Whether the real-time WebSocket is connected (drives step 2's checkmark). */
  wsConnected: boolean;
}

/** Checkmark / pending dot for one setup step. */
function StepMark({ done }: { done: boolean }) {
  return done ? (
    <svg
      viewBox="0 0 20 20"
      fill="currentColor"
      aria-hidden="true"
      className="h-5 w-5 shrink-0 text-emerald-400"
    >
      <path
        fillRule="evenodd"
        d="M10 18a8 8 0 1 0 0-16 8 8 0 0 0 0 16Zm3.7-9.3a1 1 0 0 0-1.4-1.4L9 10.6 7.7 9.3a1 1 0 0 0-1.4 1.4l2 2a1 1 0 0 0 1.4 0l4-4Z"
        clipRule="evenodd"
      />
    </svg>
  ) : (
    <span
      aria-hidden="true"
      className="mx-1 h-3 w-3 shrink-0 rounded-full border-2 border-slate-500"
    />
  );
}

/**
 * First-run onboarding for an empty dashboard.
 *
 * Design intent (revenue-centric-design: "Never ship a blank dashboard",
 * started-progress effect): the user lands here at peak curiosity, so instead
 * of a void they see progress already made (backend ✓, and usually WS ✓ —
 * real checks, not decoration) and exactly ONE action that produces a visible
 * result: simulating the first device. The reward is immediate — the card
 * animates in over the WebSocket without a reload.
 */
export function EmptyState({ wsConnected }: EmptyStateProps) {
  const [copied, setCopied] = useState(false);
  const copiedTimer = useRef<number | undefined>(undefined);
  useEffect(() => () => window.clearTimeout(copiedTimer.current), []);

  const copyCommand = async () => {
    try {
      await navigator.clipboard.writeText(FIRST_DEVICE_COMMAND);
      setCopied(true);
      window.clearTimeout(copiedTimer.current);
      copiedTimer.current = window.setTimeout(() => setCopied(false), 2000);
    } catch {
      // Clipboard API can be unavailable (http:// on a LAN IP) — the command
      // is visible and selectable right next to the button, so just no-op.
    }
  };

  return (
    <div className="mx-auto max-w-md rounded-xl border border-slate-700 bg-slate-800 p-6">
      <h2 className="text-lg font-semibold text-slate-100">Your home, live — almost</h2>
      <p className="mt-1 text-sm text-slate-400">
        Devices appear here the moment they report a state. Two of three steps are
        already done:
      </p>

      <ol className="mt-4 space-y-3 text-sm">
        <li className="flex items-center gap-3 text-slate-300">
          <StepMark done />
          {/* If this screen rendered, the REST snapshot succeeded — honest check */}
          Backend API reachable
        </li>
        <li className="flex items-center gap-3 text-slate-300">
          <StepMark done={wsConnected} />
          Real-time connection {wsConnected ? 'live' : 'connecting…'}
        </li>
        <li className="flex items-start gap-3 text-slate-100">
          <span
            aria-hidden="true"
            className="mt-0.5 flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-emerald-500/20 text-xs font-bold text-emerald-400"
          >
            3
          </span>
          <span>
            Report your first device state — run this in the repo root:
            {/* flex-wrap + mobile-first 44px touch target (compact from sm: up) */}
            <span className="mt-2 flex flex-wrap items-center gap-2">
              <code className="rounded-md bg-slate-900 px-2.5 py-2 font-mono text-emerald-300 sm:py-1.5">
                {FIRST_DEVICE_COMMAND}
              </code>
              <button
                type="button"
                onClick={() => void copyCommand()}
                className="min-h-11 cursor-pointer rounded-md border border-slate-600 px-3 py-2 text-xs text-slate-300 transition-colors duration-200 hover:border-slate-500 hover:text-slate-100 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-emerald-400 focus-visible:ring-offset-2 focus-visible:ring-offset-slate-800 sm:min-h-0 sm:py-1.5"
              >
                {copied ? 'Copied ✓' : 'Copy'}
              </button>
            </span>
          </span>
        </li>
      </ol>

      <p className="mt-4 text-xs text-slate-400">
        The card will appear here instantly — no reload. A real ESP32 shows up the
        same way when it publishes to <code className="text-slate-300">casa/…/state</code>.
      </p>
    </div>
  );
}
