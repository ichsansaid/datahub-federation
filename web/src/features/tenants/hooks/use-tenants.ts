"use client";

import { useState, useEffect, useCallback } from "react";
import { Tenant } from "../domain/tenant.entity";
import { TenantRepositoryImpl } from "../data/tenant.repository-impl";
import { PaginationMeta } from "@shared/lib/types";

const repo = new TenantRepositoryImpl();

export function useTenants(params?: { limit?: number; offset?: number }) {
  const [tenants, setTenants] = useState<Tenant[]>([]);
  const [pagination, setPagination] = useState<PaginationMeta | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const fetchTenants = useCallback(async () => {
    setLoading(true);
    try {
      const result = await repo.listTenants(params);
      setTenants(result.items);
      setPagination(result.pagination);
      setError(null);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to fetch tenants");
    } finally {
      setLoading(false);
    }
  }, [params?.limit, params?.offset]);

  useEffect(() => {
    fetchTenants();
  }, [fetchTenants]);

  const create = async (name: string, apiKey: string) => {
    const tenant = await repo.createTenant({ name, api_key: apiKey });
    setTenants((prev) => [...prev, tenant]);
    return tenant;
  };

  const remove = async (id: string) => {
    await repo.deleteTenant(id);
    setTenants((prev) => prev.filter((t) => t.id !== id));
  };

  return { tenants, pagination, loading, error, create, remove, refresh: fetchTenants };
}
