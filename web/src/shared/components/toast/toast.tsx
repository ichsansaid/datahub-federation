"use client";

import { useToast, Toast as ToastType, ToastSeverity } from "./toast-context";

const severityStyles: Record<ToastSeverity, string> = {
  success:
    "bg-green-50 border-green-400 text-green-800",
  error:
    "bg-red-50 border-red-400 text-red-800",
  warning:
    "bg-yellow-50 border-yellow-400 text-yellow-800",
  info:
    "bg-blue-50 border-blue-400 text-blue-800",
};

const severityIcons: Record<ToastSeverity, string> = {
  success: "✓",
  error: "✕",
  warning: "⚠",
  info: "ℹ",
};

function ToastItem({
  toast,
  onDismiss,
}: {
  toast: ToastType;
  onDismiss: (id: string) => void;
}) {
  return (
    <div
      role="alert"
      aria-live="assertive"
      className={`flex items-start gap-3 w-80 p-4 border-l-4 rounded shadow-lg ${severityStyles[toast.severity]}`}
    >
      <span className="text-lg flex-shrink-0" aria-hidden="true">
        {severityIcons[toast.severity]}
      </span>
      <p className="flex-1 text-sm font-medium break-words">{toast.message}</p>
      <button
        onClick={() => onDismiss(toast.id)}
        className="flex-shrink-0 text-current opacity-60 hover:opacity-100 transition-opacity"
        aria-label="Dismiss notification"
      >
        ✕
      </button>
    </div>
  );
}

export function ToastContainer() {
  const { toasts, removeToast } = useToast();

  if (toasts.length === 0) return null;

  return (
    <div
      aria-label="Notifications"
      className="fixed bottom-4 right-4 z-50 flex flex-col-reverse gap-2"
    >
      {toasts.map((toast) => (
        <ToastItem key={toast.id} toast={toast} onDismiss={removeToast} />
      ))}
    </div>
  );
}
