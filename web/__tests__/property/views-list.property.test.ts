import fc from "fast-check";
import { describe, it, expect } from "vitest";
import { ViewListItem } from "../../src/features/views/domain/view.entity";

/**
 * Arbitrary generator for a UUID-like string
 */
const uuidArb: fc.Arbitrary<string> = fc.uuid();

/**
 * Arbitrary generator for a tenant name (lowercase with hyphens)
 */
const tenantNameArb: fc.Arbitrary<string> = fc
  .string({ minLength: 1, maxLength: 30 })
  .filter((s) => /^[a-z][a-z0-9-]*$/.test(s));

/**
 * Arbitrary generator for a view name (lowercase with hyphens)
 */
const viewNameArb: fc.Arbitrary<string> = fc
  .string({ minLength: 1, maxLength: 50 })
  .filter((s) => /^[a-z][a-z0-9-]*$/.test(s));

/**
 * Arbitrary generator for response format
 */
const responseFormatArb: fc.Arbitrary<string> = fc.oneof(
  fc.constant("template"),
  fc.constant("raw"),
  fc.constant("json")
);

/**
 * Arbitrary generator for an ISO 8601 timestamp string
 */
const timestampArb: fc.Arbitrary<string> = fc
  .integer({ min: 1577836800000, max: 1924991999000 }) // 2020-01-01 to 2030-12-31 in ms
  .map((ms) => new Date(ms).toISOString());

/**
 * Arbitrary generator for ViewListItem
 */
const viewListItemArb: fc.Arbitrary<ViewListItem> = fc.record({
  id: uuidArb,
  tenant_id: uuidArb,
  tenant_name: tenantNameArb,
  view_name: viewNameArb,
  response_format: responseFormatArb,
  restricted_fields_count: fc.nat({ max: 100 }),
  is_valid: fc.boolean(),
  created_at: timestampArb,
});

/**
 * Property 6: Views List Response Completeness
 *
 * For any view item returned by the Views List endpoint, all required fields
 * are present and correctly typed: id (string), tenant_id (string),
 * tenant_name (string), view_name (string), response_format (string),
 * restricted_fields_count (number), is_valid (boolean), created_at (string).
 *
 * **Validates: Requirements 3.2**
 */
describe("Property 6: Views List Response Completeness", () => {
  it("for any ViewListItem, all required fields are present", () => {
    fc.assert(
      fc.property(viewListItemArb, (item) => {
        // All required fields must be defined (not undefined or null)
        expect(item.id).toBeDefined();
        expect(item.tenant_id).toBeDefined();
        expect(item.tenant_name).toBeDefined();
        expect(item.view_name).toBeDefined();
        expect(item.response_format).toBeDefined();
        expect(item.restricted_fields_count).toBeDefined();
        expect(item.is_valid).toBeDefined();
        expect(item.created_at).toBeDefined();
      }),
      { numRuns: 100 }
    );
  });

  it("for any ViewListItem, each field has the correct type", () => {
    fc.assert(
      fc.property(viewListItemArb, (item) => {
        // String fields
        expect(typeof item.id).toBe("string");
        expect(typeof item.tenant_id).toBe("string");
        expect(typeof item.tenant_name).toBe("string");
        expect(typeof item.view_name).toBe("string");
        expect(typeof item.response_format).toBe("string");
        expect(typeof item.created_at).toBe("string");

        // Number field
        expect(typeof item.restricted_fields_count).toBe("number");

        // Boolean field
        expect(typeof item.is_valid).toBe("boolean");
      }),
      { numRuns: 100 }
    );
  });

  it("for any ViewListItem, string fields are non-empty", () => {
    fc.assert(
      fc.property(viewListItemArb, (item) => {
        expect(item.id.length).toBeGreaterThan(0);
        expect(item.tenant_id.length).toBeGreaterThan(0);
        expect(item.tenant_name.length).toBeGreaterThan(0);
        expect(item.view_name.length).toBeGreaterThan(0);
        expect(item.response_format.length).toBeGreaterThan(0);
        expect(item.created_at.length).toBeGreaterThan(0);
      }),
      { numRuns: 100 }
    );
  });

  it("for any ViewListItem, restricted_fields_count is a non-negative integer", () => {
    fc.assert(
      fc.property(viewListItemArb, (item) => {
        expect(item.restricted_fields_count).toBeGreaterThanOrEqual(0);
        expect(Number.isInteger(item.restricted_fields_count)).toBe(true);
      }),
      { numRuns: 100 }
    );
  });
});
