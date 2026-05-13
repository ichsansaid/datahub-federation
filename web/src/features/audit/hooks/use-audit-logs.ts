"use client";

import { useState, useEffect, useCallback } from "react";
import { AuditLog, AuditFilter } from "../domain/audit.entity";
import { AuditRepositoryImpl } from "../data/audit.repository-impl";
import { PaginationMeta } from "@shared/lib/types";

const repo = new AuditRepositoryImpl();

export function useAuditLogs(
  filter: AuditFilter,
  params?: { limit?: number; offset?: number }
) {
  const [logs, setLogs] = useState<AuditLog[]>([]);
  const [pagination, setPagination] = useState<PaginationMeta | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const fetchLogs = useCallback(async () => {
    setLoading(true);
    try {
      const result = await repo.listAuditLogs(filter, params);
      setLogs(result.items);
      setPagination(result.pagination);
      setError(null);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to fetch audit logs");
      setLogs([]);
      setPagination(null);
    } finally {
      setLoading(false);
    }
  }, [
    filter.tenant,
    filter.view,
    filter.start_date,
    filter.end_date,
    filter.status,
    params?.limit,
    params?.offset,
  ]);

  useEffect(() => {
    fetchLogs();
  }, [fetchLogs]);

  return { logs, pagination, loading, error, refresh: fetchLogs };
}
