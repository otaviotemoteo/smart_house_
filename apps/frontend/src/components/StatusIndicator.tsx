interface StatusIndicatorProps {
  /** Whether the real-time WebSocket connection is currently open. */
  connected: boolean;
}

/** Green/red dot with an Online/Offline label for the app header. */
export function StatusIndicator({ connected }: StatusIndicatorProps) {
  return (
    <span className="flex items-center gap-2 text-sm text-slate-300">
      <span
        className={`h-2.5 w-2.5 rounded-full ${
          connected ? 'bg-emerald-400' : 'animate-pulse bg-red-500'
        }`}
      />
      {connected ? 'Online' : 'Offline'}
    </span>
  );
}
