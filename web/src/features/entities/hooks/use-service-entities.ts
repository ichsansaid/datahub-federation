"use client";

import { useState, useEffect, useCallback } from "react";
import { ServiceEntity } from "../domain/entity.entity";
import { EntityRepositoryImpl } from "../data/entity.repository-impl";

const repo = new EntityRepositoryImpl();

export function useServiceEntities(serviceName: string | null) {
  const [entities, setEntities] = useState<ServiceEntity[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const fetchEntities = useCallback(async () => {
    if (!serviceName) {
      setEntities([]);
      return;
    }
    setLoading(true);
    setError(null);
    try {
      const result = await repo.getEntitiesByService(serviceName);
      setEntities(result.sort((a, b) => a.name.localeCompare(b.name)));
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to fetch entities");
      setEntities([]);
    } finally {
      setLoading(false);
    }
  }, [serviceName]);

  useEffect(() => {
    fetchEntities();
  }, [fetchEntities]);

  return { entities, loading, error, retry: fetchEntities };
}
