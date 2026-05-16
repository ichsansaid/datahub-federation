import { describe, it, expect, beforeEach } from "vitest";
import {
  getQueryHistory,
  addToHistory,
  clearHistory,
} from "../src/features/playground/lib/query-history";
import { QueryHistoryEntry } from "../src/features/playground/domain/playground.entity";

const STORAGE_KEY = "playground_query_history";

function makeEntry(overrides: Partial<QueryHistoryEntry> = {}): QueryHistoryEntry {
  return {
    id: overrides.id ?? "test-id",
    query: overrides.query ?? "{ users { id } }",
    mode: overrides.mode ?? "federation",
    target: overrides.target ?? "acme/orders",
    timestamp: overrides.timestamp ?? "2024-01-15T10:00:00Z",
    status_code: overrides.status_code ?? 200,
  };
}

describe("query-history", () => {
  beforeEach(() => {
    localStorage.clear();
  });

  describe("getQueryHistory", () => {
    it("returns empty array when no history exists", () => {
      expect(getQueryHistory()).toEqual([]);
    });

    it("returns parsed entries from localStorage", () => {
      const entries = [makeEntry({ id: "1" }), makeEntry({ id: "2" })];
      localStorage.setItem(STORAGE_KEY, JSON.stringify(entries));

      expect(getQueryHistory()).toEqual(entries);
    });

    it("returns empty array when localStorage contains invalid JSON", () => {
      localStorage.setItem(STORAGE_KEY, "not valid json{{{");

      expect(getQueryHistory()).toEqual([]);
    });
  });

  describe("addToHistory", () => {
    it("prepends new entry to empty history", () => {
      const entry = makeEntry({ id: "new" });
      const result = addToHistory(entry);

      expect(result).toHaveLength(1);
      expect(result[0]).toEqual(entry);
    });

    it("prepends new entry to existing history", () => {
      const existing = makeEntry({ id: "old" });
      localStorage.setItem(STORAGE_KEY, JSON.stringify([existing]));

      const newEntry = makeEntry({ id: "new" });
      const result = addToHistory(newEntry);

      expect(result[0].id).toBe("new");
      expect(result[1].id).toBe("old");
    });

    it("caps history at 20 entries", () => {
      const existing = Array.from({ length: 20 }, (_, i) =>
        makeEntry({ id: `entry-${i}` })
      );
      localStorage.setItem(STORAGE_KEY, JSON.stringify(existing));

      const newEntry = makeEntry({ id: "newest" });
      const result = addToHistory(newEntry);

      expect(result).toHaveLength(20);
      expect(result[0].id).toBe("newest");
      expect(result[19].id).toBe("entry-18");
    });

    it("persists updated history to localStorage", () => {
      const entry = makeEntry({ id: "persisted" });
      addToHistory(entry);

      const stored = JSON.parse(localStorage.getItem(STORAGE_KEY)!);
      expect(stored).toHaveLength(1);
      expect(stored[0].id).toBe("persisted");
    });
  });

  describe("clearHistory", () => {
    it("removes history from localStorage", () => {
      localStorage.setItem(STORAGE_KEY, JSON.stringify([makeEntry()]));

      clearHistory();

      expect(localStorage.getItem(STORAGE_KEY)).toBeNull();
    });

    it("does not throw when no history exists", () => {
      expect(() => clearHistory()).not.toThrow();
    });
  });
});
