import { QueryHistoryEntry } from "../domain/playground.entity";

const STORAGE_KEY = "playground_query_history";
const MAX_HISTORY = 20;

export function getQueryHistory(): QueryHistoryEntry[] {
  try {
    const raw = localStorage.getItem(STORAGE_KEY);
    return raw ? JSON.parse(raw) : [];
  } catch {
    return [];
  }
}

export function addToHistory(entry: QueryHistoryEntry): QueryHistoryEntry[] {
  const history = getQueryHistory();
  const updated = [entry, ...history].slice(0, MAX_HISTORY);
  localStorage.setItem(STORAGE_KEY, JSON.stringify(updated));
  return updated;
}

export function clearHistory(): void {
  localStorage.removeItem(STORAGE_KEY);
}
