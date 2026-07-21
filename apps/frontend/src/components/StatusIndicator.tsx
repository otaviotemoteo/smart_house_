interface StatusIndicatorProps {
  /** Whether the real-time WebSocket connection is currently open. */
  connected: boolean;
}

/** Green/red dot with an Online/Offline label for the app header. */
export function StatusIndicator({ connected }: StatusIndicatorProps) {
  return (
    <span className="flex shrink-0 items-center gap-2 text-sm text-slate-300">
      <span
        aria-hidden="true"
        className={`h-2.5 w-2.5 rounded-full ${
          // motion-safe: users with prefers-reduced-motion get a static dot
          connected ? 'bg-emerald-400' : 'bg-red-500 motion-safe:animate-pulse'
        }`}
      />
      {/* sr-only prefix gives the bare Online/Offline label its context */}
      <span className="sr-only">Real-time connection:</span>
      {connected ? 'Online' : 'Offline'}
    </span>
  );
}
