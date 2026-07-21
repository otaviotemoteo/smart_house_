interface ToastProps {
  /** Text to show; the toast renders nothing while this is null. */
  message: string | null;
}

/**
 * Minimal error toast (bottom-center). Deliberately dumb: the parent owns the
 * message and its auto-dismiss timer, so this stays a pure presentation piece.
 */
export function Toast({ message }: ToastProps) {
  if (!message) return null;
  return (
    // inset-x-4 + w-fit + mx-auto: centered like before, but on narrow screens
    // long messages wrap inside the viewport instead of overflowing it.
    // pointer-events-none so a toast never blocks a tap on the cards below it.
    <div
      role="alert"
      className="pointer-events-none fixed inset-x-4 bottom-6 mx-auto w-fit max-w-full rounded-lg bg-red-600 px-4 py-2 text-sm text-white shadow-lg"
    >
      {message}
    </div>
  );
}
