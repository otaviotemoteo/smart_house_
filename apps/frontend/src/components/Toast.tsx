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
    <div
      role="alert"
      className="fixed bottom-6 left-1/2 -translate-x-1/2 rounded-lg bg-red-600 px-4 py-2 text-sm text-white shadow-lg"
    >
      {message}
    </div>
  );
}
