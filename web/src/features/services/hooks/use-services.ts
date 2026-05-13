"use client";

import { useState, useEffect, useCallback } from "react";
import { ServiceInfo, CompatibilityMode } from "../domain/service.entity";
import { ServiceRepositoryImpl } from "../data/service.repository-impl";
import { PaginationMeta } from "@shared/lib/types";

const repo = new ServiceRepositoryImpl();

export function useServices(params?: { limit?: number; offset?: number }) {
  const [services, setServices] = useState<ServiceInfo[]>([]);
  const [pagination, setPagination] = useState<PaginationMeta | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const fetchServices = useCallback(async () => {
    setLoading(true);
    try {
      const result = await repo.listServices(params);
      setServices(result.items);
      setPagination(result.pagination);
      setError(null);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to fetch services");
    } finally {
      setLoading(false);
    }
  }, [params?.limit, params?.offset]);

  useEffect(() => {
    fetchServices();
  }, [fetchServices]);

  const updateBaseURL = async (serviceName: string, baseURL: string) => {
    await repo.setBaseURL(serviceName, baseURL);
    await fetchServices();
  };

  const updateCompatibility = async (serviceName: string, mode: CompatibilityMode) => {
    await repo.setCompatibility(serviceName, mode);
    await fetchServices();
  };

  return { services, pagination, loading, error, updateBaseURL, updateCompatibility, refresh: fetchServices };
}
