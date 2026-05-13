/**
 * Client-side form validation utilities.
 *
 * Provides a declarative validation system with support for:
 * - required fields
 * - minLength / maxLength constraints
 * - pattern (RegExp) matching
 * - custom validator functions
 */

/**
 * ValidationRule defines the constraints for a single form field.
 */
export type ValidationRule = {
  required?: boolean;
  minLength?: number;
  maxLength?: number;
  pattern?: RegExp;
  custom?: (value: string) => string | null;
};

/**
 * FieldErrors maps field names to their error messages (null = no error).
 */
export type FieldErrors = Record<string, string | null>;

/**
 * Validates a single field value against the given rules.
 * Returns the first error message encountered, or null if valid.
 */
export function validateField(
  value: string,
  rules: ValidationRule
): string | null {
  if (rules.required && value.trim() === "") {
    return "This field is required";
  }

  // Skip further checks if value is empty and not required
  if (value === "") {
    return null;
  }

  if (rules.minLength !== undefined && value.length < rules.minLength) {
    return `Must be at least ${rules.minLength} characters`;
  }

  if (rules.maxLength !== undefined && value.length > rules.maxLength) {
    return `Must be at most ${rules.maxLength} characters`;
  }

  if (rules.pattern !== undefined && !rules.pattern.test(value)) {
    return "Invalid format";
  }

  if (rules.custom) {
    const customError = rules.custom(value);
    if (customError !== null) {
      return customError;
    }
  }

  return null;
}

/**
 * Validates all fields in a form against the given schema.
 * Returns a FieldErrors object with an entry for each field in the schema.
 */
export function validateForm(
  values: Record<string, string>,
  schema: Record<string, ValidationRule>
): FieldErrors {
  const errors: FieldErrors = {};

  for (const fieldName of Object.keys(schema)) {
    const value = values[fieldName] ?? "";
    errors[fieldName] = validateField(value, schema[fieldName]);
  }

  return errors;
}

/**
 * Returns true if all fields in the errors object have no errors (all null).
 */
export function isFormValid(errors: FieldErrors): boolean {
  return Object.values(errors).every((error) => error === null);
}
