"use client";

import { useState, useEffect, useCallback } from "react";
import { TenantView } from "../domain/tenant.entity";
import { TenantRepositoryImpl } from "../data/tenant.repository-impl";
import { CreateViewRequest, UpdateViewRequest } from "../domain/view.entity";

const repo = new TenantRepositoryImpl();

export function useViews(tenantId: string) {
  const [views, setViews] = useState<TenantView[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const fetchViews = useCallback(async () => {
    if (!tenantId) return;
    setLoading(true);
    try {
      const data = await repo.listViews(tenantId);
      setViews(data.items);
      setError(null);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to fetch views");
    } finally {
      setLoading(false);
    }
  }, [tenantId]);

  useEffect(() => {
    fetchViews();
  }, [fetchViews]);

  const create = async (data: Omit<CreateViewRequest, "tenantId">) => {
    const view = await repo.createView({ ...data, tenantId });
    setViews((prev) => [...prev, view]);
    return view;
  };

  const update = async (viewId: string, data: UpdateViewRequest) => {
    const view = await repo.updateView(viewId, data);
    setViews((prev) => prev.map((v) => (v.id === viewId ? view : v)));
    return view;
  };

  const remove = async (viewId: string) => {
    await repo.deleteView(viewId);
    setViews((prev) => prev.filter((v) => v.id !== viewId));
  };

  return { views, loading, error, create, update, remove, refresh: fetchViews };
}
