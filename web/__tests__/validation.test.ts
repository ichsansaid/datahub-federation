import { describe, it, expect } from "vitest";
import {
  validateField,
  validateForm,
  isFormValid,
  ValidationRule,
} from "../src/shared/lib/validation";

describe("validateField", () => {
  it("returns error when required field is empty", () => {
    const result = validateField("", { required: true });
    expect(result).toBe("This field is required");
  });

  it("returns error when required field is whitespace only", () => {
    const result = validateField("   ", { required: true });
    expect(result).toBe("This field is required");
  });

  it("returns null when required field has value", () => {
    const result = validateField("hello", { required: true });
    expect(result).toBeNull();
  });

  it("returns null when non-required field is empty", () => {
    const result = validateField("", { minLength: 3 });
    expect(result).toBeNull();
  });

  it("returns error when value is shorter than minLength", () => {
    const result = validateField("ab", { minLength: 3 });
    expect(result).toBe("Must be at least 3 characters");
  });

  it("returns null when value meets minLength", () => {
    const result = validateField("abc", { minLength: 3 });
    expect(result).toBeNull();
  });

  it("returns error when value exceeds maxLength", () => {
    const result = validateField("abcdef", { maxLength: 5 });
    expect(result).toBe("Must be at most 5 characters");
  });

  it("returns null when value is within maxLength", () => {
    const result = validateField("abc", { maxLength: 5 });
    expect(result).toBeNull();
  });

  it("returns error when value does not match pattern", () => {
    const result = validateField("invalid", { pattern: /^https?:\/\/.+/ });
    expect(result).toBe("Invalid format");
  });

  it("returns null when value matches pattern", () => {
    const result = validateField("https://example.com", {
      pattern: /^https?:\/\/.+/,
    });
    expect(result).toBeNull();
  });

  it("returns custom error message from custom validator", () => {
    const custom = (value: string) =>
      value.includes("@") ? null : "Must contain @";
    const result = validateField("nope", { custom });
    expect(result).toBe("Must contain @");
  });

  it("returns null when custom validator passes", () => {
    const custom = (value: string) =>
      value.includes("@") ? null : "Must contain @";
    const result = validateField("user@test.com", { custom });
    expect(result).toBeNull();
  });

  it("checks rules in order: required first", () => {
    const rules: ValidationRule = {
      required: true,
      minLength: 5,
      pattern: /^[a-z]+$/,
    };
    const result = validateField("", rules);
    expect(result).toBe("This field is required");
  });

  it("checks minLength before pattern", () => {
    const rules: ValidationRule = {
      minLength: 5,
      pattern: /^[a-z]+$/,
    };
    const result = validateField("AB", rules);
    expect(result).toBe("Must be at least 5 characters");
  });

  it("returns null when no rules are specified", () => {
    const result = validateField("anything", {});
    expect(result).toBeNull();
  });
});

describe("validateForm", () => {
  it("validates all fields in the schema", () => {
    const values = { name: "", email: "test@example.com" };
    const schema = {
      name: { required: true },
      email: { required: true, pattern: /.+@.+\..+/ },
    };

    const errors = validateForm(values, schema);
    expect(errors.name).toBe("This field is required");
    expect(errors.email).toBeNull();
  });

  it("returns null for all fields when form is valid", () => {
    const values = { name: "John", url: "https://example.com" };
    const schema = {
      name: { required: true },
      url: { required: true, pattern: /^https?:\/\/.+/ },
    };

    const errors = validateForm(values, schema);
    expect(errors.name).toBeNull();
    expect(errors.url).toBeNull();
  });

  it("treats missing values as empty strings", () => {
    const values: Record<string, string> = {};
    const schema = { name: { required: true } };

    const errors = validateForm(values, schema);
    expect(errors.name).toBe("This field is required");
  });
});

describe("isFormValid", () => {
  it("returns true when all errors are null", () => {
    const errors = { name: null, email: null };
    expect(isFormValid(errors)).toBe(true);
  });

  it("returns false when any error is non-null", () => {
    const errors = { name: null, email: "Invalid email" };
    expect(isFormValid(errors)).toBe(false);
  });

  it("returns true for empty errors object", () => {
    expect(isFormValid({})).toBe(true);
  });
});
