"use client";

import { useState, useEffect, useCallback } from "react";
import { CrossServiceRelation, CreateRelationRequest, CreateRelationResponse } from "../domain/relation.entity";
import { RelationRepositoryImpl } from "../data/relation.repository-impl";
import { PaginationMeta } from "@shared/lib/types";

const repo = new RelationRepositoryImpl();

export function useRelations(params?: { limit?: number; offset?: number }) {
  const [relations, setRelations] = useState<CrossServiceRelation[]>([]);
  const [pagination, setPagination] = useState<PaginationMeta | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const fetchRelations = useCallback(async () => {
    setLoading(true);
    try {
      const result = await repo.listRelations(params);
      setRelations(result.items);
      setPagination(result.pagination);
      setError(null);
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : "Failed to fetch relations");
      setRelations([]);
      setPagination(null);
    } finally {
      setLoading(false);
    }
  }, [params?.limit, params?.offset]);

  useEffect(() => {
    fetchRelations();
  }, [fetchRelations]);

  const create = async (data: CreateRelationRequest): Promise<CreateRelationResponse> => {
    const result = await repo.createRelation(data);
    await fetchRelations();
    return result;
  };

  const deleteRelation = async (id: string): Promise<void> => {
    await repo.deleteRelation(id);
    await fetchRelations();
  };

  return { relations, pagination, loading, error, create, deleteRelation, refresh: fetchRelations };
}
