"use client";

import { useState, useEffect, useCallback } from "react";
import { SchemaVersion } from "../domain/schema.entity";
import { SchemaRepositoryImpl } from "../data/schema.repository-impl";
import { PaginationMeta } from "@shared/lib/types";

const repo = new SchemaRepositoryImpl();

export function useSchemas(serviceName: string, params?: { limit?: number; offset?: number }) {
  const [versions, setVersions] = useState<SchemaVersion[]>([]);
  const [pagination, setPagination] = useState<PaginationMeta | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const fetchVersions = useCallback(async () => {
    if (!serviceName) {
      setVersions([]);
      setPagination(null);
      setError(null);
      return;
    }

    setLoading(true);
    try {
      const result = await repo.getVersions(serviceName, params);
      setVersions(result.items);
      setPagination(result.pagination);
      setError(null);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to fetch schema versions");
      setVersions([]);
      setPagination(null);
    } finally {
      setLoading(false);
    }
  }, [serviceName, params?.limit, params?.offset]);

  useEffect(() => {
    fetchVersions();
  }, [fetchVersions]);

  return { versions, pagination, loading, error, refresh: fetchVersions };
}
