"use client";

import { useState, useEffect, useCallback } from "react";
import { ViewListItem, ViewListFilter } from "../domain/view.entity";
import { ViewRepositoryImpl } from "../data/view.repository-impl";
import { PaginationMeta } from "@shared/lib/types";

const repo = new ViewRepositoryImpl();

export function useViewsList(
  filter: ViewListFilter,
  params?: { limit?: number; offset?: number }
) {
  const [views, setViews] = useState<ViewListItem[]>([]);
  const [pagination, setPagination] = useState<PaginationMeta | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const fetchViews = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const result = await repo.listAllViews(filter, params);
      setViews(result.items);
      setPagination(result.pagination);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to fetch views");
      setViews([]);
      setPagination(null);
    } finally {
      setLoading(false);
    }
  }, [filter.tenant, filter.status, filter.search, params?.limit, params?.offset]);

  useEffect(() => {
    fetchViews();
  }, [fetchViews]);

  return { views, pagination, loading, error, retry: fetchViews };
}
