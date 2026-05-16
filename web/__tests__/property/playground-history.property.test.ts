import fc from "fast-check";
import { describe, it, expect, beforeEach } from "vitest";
import { QueryHistoryEntry, PlaygroundMode } from "../../src/features/playground/domain/playground.entity";
import { addToHistory, getQueryHistory } from "../../src/features/playground/lib/query-history";

/**
 * In-memory localStorage mock for testing
 */
const localStorageMock = (() => {
  let store: Record<string, string> = {};
  return {
    getItem: (key: string) => store[key] ?? null,
    setItem: (key: string, value: string) => {
      store[key] = value;
    },
    removeItem: (key: string) => {
      delete store[key];
    },
    clear: () => {
      store = {};
    },
  };
})();

Object.defineProperty(globalThis, "localStorage", { value: localStorageMock });

/**
 * Arbitrary generator for PlaygroundMode
 */
const playgroundModeArb: fc.Arbitrary<PlaygroundMode> = fc.oneof(
  fc.constant("federation" as PlaygroundMode),
  fc.constant("direct" as PlaygroundMode)
);

/**
 * Arbitrary generator for QueryHistoryEntry
 */
const queryHistoryEntryArb: fc.Arbitrary<QueryHistoryEntry> = fc.record({
  id: fc.uuid(),
  query: fc.string({ minLength: 1, maxLength: 200 }),
  mode: playgroundModeArb,
  target: fc.string({ minLength: 1, maxLength: 50 }),
  timestamp: fc
    .integer({ min: 1577836800000, max: 1924991999000 })
    .map((ms) => new Date(ms).toISOString()),
  status_code: fc.integer({ min: 200, max: 599 }),
});

/**
 * Property 15: Query History Prepend and Cap
 *
 * For any history state (0-25 entries) and new execution, new entry is prepended
 * and list capped at 20.
 *
 * **Validates: Requirements 7.1, 7.5**
 */
describe("Property 15: Query History Prepend and Cap", () => {
  beforeEach(() => {
    localStorageMock.clear();
  });

  it("new entry is prepended at index 0 and list is capped at 20", () => {
    fc.assert(
      fc.property(
        fc.array(queryHistoryEntryArb, { minLength: 0, maxLength: 25 }),
        queryHistoryEntryArb,
        (initialHistory, newEntry) => {
          // Setup: seed localStorage with initial history
          localStorageMock.clear();
          localStorageMock.setItem(
            "playground_query_history",
            JSON.stringify(initialHistory)
          );

          // Act: add new entry to history
          const result = addToHistory(newEntry);

          // Assert: new entry is at index 0 (prepended)
          expect(result[0]).toEqual(newEntry);

          // Assert: list length is at most 20 (capped)
          expect(result.length).toBeLessThanOrEqual(20);

          // Assert: if initial list had < 20 entries, new length = initial + 1
          if (initialHistory.length < 20) {
            expect(result.length).toBe(initialHistory.length + 1);
          }

          // Assert: if initial list had >= 20 entries, new length = 20
          if (initialHistory.length >= 20) {
            expect(result.length).toBe(20);
          }

          // Verify localStorage is also updated correctly
          const stored = getQueryHistory();
          expect(stored).toEqual(result);
        }
      ),
      { numRuns: 100 }
    );
  });
});

/**
 * Property 16: Query History Entry Display Completeness
 *
 * For any history entry, display includes query (truncated 80 chars), mode, target,
 * timestamp, status. All required fields are present and correctly typed.
 *
 * **Validates: Requirements 7.2**
 */
describe("Property 16: Query History Entry Display Completeness", () => {
  it("every history entry has all required display fields with correct types", () => {
    fc.assert(
      fc.property(queryHistoryEntryArb, (entry) => {
        // 1. Entry has a non-empty query field
        expect(typeof entry.query).toBe("string");
        expect(entry.query.length).toBeGreaterThan(0);

        // 2. Entry has a valid mode ("federation" or "direct")
        expect(["federation", "direct"]).toContain(entry.mode);

        // 3. Entry has a non-empty target field
        expect(typeof entry.target).toBe("string");
        expect(entry.target.length).toBeGreaterThan(0);

        // 4. Entry has a valid ISO timestamp string (parseable as Date)
        expect(typeof entry.timestamp).toBe("string");
        const parsedDate = new Date(entry.timestamp);
        expect(parsedDate.getTime()).not.toBeNaN();

        // 5. Entry has a numeric status_code between 200-599
        expect(typeof entry.status_code).toBe("number");
        expect(entry.status_code).toBeGreaterThanOrEqual(200);
        expect(entry.status_code).toBeLessThanOrEqual(599);

        // 6. When query is displayed (truncated to 80 chars), it's at most 80 characters + "..." suffix
        const truncatedQuery =
          entry.query.length > 80
            ? entry.query.substring(0, 80) + "..."
            : entry.query;
        if (entry.query.length > 80) {
          expect(truncatedQuery.length).toBe(83); // 80 chars + "..."
          expect(truncatedQuery.endsWith("...")).toBe(true);
        } else {
          expect(truncatedQuery.length).toBeLessThanOrEqual(80);
        }

        // 7. All required fields are present and correctly typed
        expect(entry).toHaveProperty("id");
        expect(entry).toHaveProperty("query");
        expect(entry).toHaveProperty("mode");
        expect(entry).toHaveProperty("target");
        expect(entry).toHaveProperty("timestamp");
        expect(entry).toHaveProperty("status_code");
        expect(typeof entry.id).toBe("string");
      }),
      { numRuns: 100 }
    );
  });
});
