"use client";

import { useState, useCallback, useEffect } from "react";
import {
  PlaygroundMode,
  PlaygroundRequest,
  PlaygroundResult,
  QueryHistoryEntry,
} from "../domain/playground.entity";
import { PlaygroundRepositoryImpl } from "../data/playground.repository-impl";
import { getQueryHistory, addToHistory, clearHistory as clearStoredHistory } from "../lib/query-history";

const repo = new PlaygroundRepositoryImpl();

export function usePlayground(initialMode: PlaygroundMode = "federation") {
  const [mode, setMode] = useState<PlaygroundMode>(initialMode);
  const [query, setQuery] = useState("");
  const [result, setResult] = useState<PlaygroundResult | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [history, setHistory] = useState<QueryHistoryEntry[]>([]);

  // Target state for building requests
  const [tenantId, setTenantId] = useState<string>("");
  const [viewName, setViewName] = useState<string>("");
  const [serviceName, setServiceName] = useState<string>("");
  const [entities, setEntities] = useState<string[]>([]);

  // Load history from localStorage on mount
  useEffect(() => {
    setHistory(getQueryHistory());
  }, []);

  const executeQuery = useCallback(async () => {
    if (loading) return;

    setLoading(true);
    setError(null);

    const request: PlaygroundRequest = { query };

    if (mode === "federation") {
      request.tenant_id = tenantId;
      request.view_name = viewName;
      if (entities.length > 0) {
        request.entities = entities;
      }
    } else {
      request.service_name = serviceName;
    }

    try {
      const startTime = performance.now();
      const queryResult = await repo.executeQuery(request);
      const elapsed = performance.now() - startTime;

      // Use server-reported time if available, otherwise use client-measured time
      const responseTime = queryResult.response_time_ms || Math.round(elapsed);
      const finalResult: PlaygroundResult = {
        ...queryResult,
        response_time_ms: responseTime,
      };

      setResult(finalResult);

      // Build target string for history
      const target =
        mode === "federation"
          ? `${tenantId}/${viewName}`
          : serviceName;

      const entry: QueryHistoryEntry = {
        id: crypto.randomUUID(),
        query,
        mode,
        target,
        timestamp: new Date().toISOString(),
        status_code: finalResult.status_code,
      };

      const updatedHistory = addToHistory(entry);
      setHistory(updatedHistory);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Query execution failed");
    } finally {
      setLoading(false);
    }
  }, [loading, query, mode, tenantId, viewName, serviceName, entities]);

  const clearResult = useCallback(() => {
    setQuery("");
    setResult(null);
    setError(null);
  }, []);

  const clearQueryHistory = useCallback(() => {
    clearStoredHistory();
    setHistory([]);
  }, []);

  const loadFromHistory = useCallback((entry: QueryHistoryEntry) => {
    setMode(entry.mode);
    setQuery(entry.query);

    if (entry.mode === "federation") {
      const [tenant, view] = entry.target.split("/");
      setTenantId(tenant || "");
      setViewName(view || "");
      setServiceName("");
    } else {
      setServiceName(entry.target);
      setTenantId("");
      setViewName("");
    }

    // Clear previous result when loading from history
    setResult(null);
    setError(null);
  }, []);

  return {
    // State
    mode,
    query,
    result,
    loading,
    error,
    history,
    tenantId,
    viewName,
    serviceName,
    entities,

    // Setters
    setMode,
    setQuery,
    setTenantId,
    setViewName,
    setServiceName,
    setEntities,

    // Actions
    executeQuery,
    clearResult,
    clearQueryHistory,
    loadFromHistory,
  };
}
