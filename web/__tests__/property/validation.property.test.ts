import fc from "fast-check";
import { describe, it, expect } from "vitest";
import {
  validateField,
  validateForm,
  isFormValid,
  ValidationRule,
  FieldErrors,
} from "../../src/shared/lib/validation";

/**
 * Property 10: Form Validation Rejects Invalid Input
 * For any invalid input, validation returns non-null error.
 *
 * **Validates: Requirements 11.1, 11.2, 11.3, 11.4, 11.5**
 */
describe("Property 10: Form Validation Rejects Invalid Input", () => {
  it("empty or whitespace-only string with required=true always returns non-null error", () => {
    const whitespaceArb = fc
      .array(fc.constantFrom(" ", "\t", "\n", "\r"), { minLength: 0, maxLength: 10 })
      .map((chars) => chars.join(""));

    fc.assert(
      fc.property(whitespaceArb, (value) => {
        const result = validateField(value, { required: true });
        expect(result).not.toBeNull();
      })
    );
  });

  it("string shorter than minLength always returns non-null error", () => {
    fc.assert(
      fc.property(
        fc.integer({ min: 2, max: 50 }),
        (minLength) => {
          // Generate a non-empty string that is strictly shorter than minLength
          const shortStringArb = fc.string({
            minLength: 1,
            maxLength: minLength - 1,
          });

          fc.assert(
            fc.property(shortStringArb, (value) => {
              const result = validateField(value, { minLength });
              expect(result).not.toBeNull();
            }),
            { numRuns: 20 }
          );
        }
      ),
      { numRuns: 20 }
    );
  });

  it("string longer than maxLength always returns non-null error", () => {
    fc.assert(
      fc.property(
        fc.integer({ min: 1, max: 50 }),
        (maxLength) => {
          // Generate a string that is strictly longer than maxLength
          const longStringArb = fc.string({
            minLength: maxLength + 1,
            maxLength: maxLength + 20,
          });

          fc.assert(
            fc.property(longStringArb, (value) => {
              const result = validateField(value, { maxLength });
              expect(result).not.toBeNull();
            }),
            { numRuns: 20 }
          );
        }
      ),
      { numRuns: 20 }
    );
  });

  it("string not matching pattern always returns non-null error", () => {
    // Use a pattern that only matches strings starting with "https://"
    const urlPattern = /^https:\/\/.+/;

    // Generate non-empty strings that don't start with "https://"
    const nonUrlArb = fc
      .string({ minLength: 1, maxLength: 50 })
      .filter((s) => !urlPattern.test(s));

    fc.assert(
      fc.property(nonUrlArb, (value) => {
        const result = validateField(value, { pattern: urlPattern });
        expect(result).not.toBeNull();
      })
    );
  });

  it("non-empty string that is empty after trim with required=true returns error", () => {
    // Specifically test that trimmed-empty strings are caught by required
    const trimEmptyArb = fc
      .array(fc.constantFrom(" ", "\t", "\n", "\r"), { minLength: 1, maxLength: 10 })
      .map((chars) => chars.join(""));

    fc.assert(
      fc.property(trimEmptyArb, (value) => {
        const result = validateField(value, { required: true });
        expect(result).not.toBeNull();
      })
    );
  });
});

/**
 * Property 11: Form Validation State Consistency
 * Submit disabled iff any field has error; correcting clears error.
 *
 * **Validates: Requirements 11.1, 11.2, 11.3, 11.4, 11.5**
 */
describe("Property 11: Form Validation State Consistency", () => {
  it("isFormValid returns true iff all errors are null", () => {
    // Generate a record of field names to error values (null or non-null string)
    const fieldErrorArb = fc.record({
      field1: fc.option(fc.string({ minLength: 1 }), { nil: null }),
      field2: fc.option(fc.string({ minLength: 1 }), { nil: null }),
      field3: fc.option(fc.string({ minLength: 1 }), { nil: null }),
    });

    fc.assert(
      fc.property(fieldErrorArb, (errors) => {
        const valid = isFormValid(errors);
        const allNull = Object.values(errors).every((e) => e === null);
        expect(valid).toBe(allNull);
      })
    );
  });

  it("isFormValid returns false when any field has a non-null error", () => {
    // Generate errors where at least one field has an error
    const fieldNamesArb = fc.array(fc.string({ minLength: 1, maxLength: 10 }), {
      minLength: 1,
      maxLength: 5,
    });
    const errorMessageArb = fc.string({ minLength: 1, maxLength: 50 });

    fc.assert(
      fc.property(fieldNamesArb, errorMessageArb, (fieldNames, errorMsg) => {
        const errors: FieldErrors = {};
        // Set all fields to null first
        for (const name of fieldNames) {
          errors[name] = null;
        }
        // Set at least one field to have an error
        errors[fieldNames[0]] = errorMsg;

        expect(isFormValid(errors)).toBe(false);
      })
    );
  });

  it("when all fields pass validation, isFormValid returns true", () => {
    // Generate valid values that satisfy required + minLength rules
    const validValueArb = fc.string({ minLength: 5, maxLength: 20 }).filter(
      (s) => s.trim().length > 0
    );

    fc.assert(
      fc.property(validValueArb, validValueArb, (val1, val2) => {
        const schema: Record<string, ValidationRule> = {
          name: { required: true, minLength: 1 },
          email: { required: true, minLength: 1 },
        };
        const values = { name: val1, email: val2 };
        const errors = validateForm(values, schema);
        expect(isFormValid(errors)).toBe(true);
      })
    );
  });

  it("correcting a field makes its error null", () => {
    // Start with an invalid value (empty for required field), then correct it
    const validValueArb = fc.string({ minLength: 3, maxLength: 30 }).filter(
      (s) => s.trim().length >= 3
    );

    fc.assert(
      fc.property(validValueArb, (correctedValue) => {
        const rules: ValidationRule = { required: true, minLength: 3 };

        // Initially invalid
        const errorBefore = validateField("", rules);
        expect(errorBefore).not.toBeNull();

        // After correction
        const errorAfter = validateField(correctedValue, rules);
        expect(errorAfter).toBeNull();
      })
    );
  });

  it("form validity flips from false to true when all errors are corrected", () => {
    const validValueArb = fc.string({ minLength: 5, maxLength: 20 }).filter(
      (s) => s.trim().length >= 5
    );

    fc.assert(
      fc.property(validValueArb, validValueArb, (val1, val2) => {
        const schema: Record<string, ValidationRule> = {
          name: { required: true, minLength: 3 },
          url: { required: true, minLength: 3 },
        };

        // All fields invalid (empty)
        const invalidErrors = validateForm({ name: "", url: "" }, schema);
        expect(isFormValid(invalidErrors)).toBe(false);

        // All fields corrected
        const validErrors = validateForm({ name: val1, url: val2 }, schema);
        expect(isFormValid(validErrors)).toBe(true);
      })
    );
  });
});
