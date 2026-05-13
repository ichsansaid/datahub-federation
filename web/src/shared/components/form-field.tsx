"use client";

import { ChangeEvent } from "react";

export interface FormFieldProps {
  /** Label text displayed above the input */
  label: string;
  /** Field name used for the input id and name attributes */
  name: string;
  /** Current field value */
  value: string;
  /** Change handler */
  onChange: (e: ChangeEvent<HTMLInputElement>) => void;
  /** Error message to display, or null if no error */
  error: string | null;
  /** Input type (defaults to "text") */
  type?: "text" | "password" | "url";
  /** Placeholder text */
  placeholder?: string;
  /** Whether the field is disabled */
  disabled?: boolean;
}

/**
 * FormField renders a labeled input with inline error display.
 * When an error is present, the input border turns red and the
 * error message is shown below the field.
 */
export function FormField({
  label,
  name,
  value,
  onChange,
  error,
  type = "text",
  placeholder,
  disabled = false,
}: FormFieldProps) {
  const hasError = error !== null && error !== "";

  return (
    <div className="space-y-1">
      <label
        htmlFor={name}
        className="block text-sm font-medium text-gray-700"
      >
        {label}
      </label>
      <input
        id={name}
        name={name}
        type={type}
        value={value}
        onChange={onChange}
        placeholder={placeholder}
        disabled={disabled}
        aria-invalid={hasError}
        aria-describedby={hasError ? `${name}-error` : undefined}
        className={`w-full px-3 py-2 border rounded-md shadow-sm focus:outline-none focus:ring-2 focus:ring-blue-500 focus:border-blue-500 disabled:opacity-50 disabled:cursor-not-allowed ${
          hasError
            ? "border-red-500 focus:ring-red-500 focus:border-red-500"
            : "border-gray-300"
        }`}
      />
      {hasError && (
        <p
          id={`${name}-error`}
          role="alert"
          className="text-sm text-red-600"
        >
          {error}
        </p>
      )}
    </div>
  );
}
