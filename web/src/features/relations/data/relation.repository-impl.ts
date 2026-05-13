import { httpClient } from "@shared/lib/http-client";
import { RelationRepository } from "../domain/relation.repository";
import { CrossServiceRelation, CreateRelationRequest, CreateRelationResponse } from "../domain/relation.entity";
import { PaginatedResponse, PaginationMeta } from "@shared/lib/types";

export class RelationRepositoryImpl implements RelationRepository {
  async listRelations(
    params?: { limit?: number; offset?: number }
  ): Promise<PaginatedResponse<CrossServiceRelation>> {
    const queryParams = new URLSearchParams();

    if (params?.limit !== undefined) queryParams.set("limit", String(params.limit));
    if (params?.offset !== undefined) queryParams.set("offset", String(params.offset));

    const query = queryParams.toString();
    const path = `/admin/relations/cross-service${query ? `?${query}` : ""}`;

    const data = await httpClient.get<{ relations: CrossServiceRelation[]; pagination: PaginationMeta }>(path);
    return { items: data.relations, pagination: data.pagination };
  }

  async createRelation(data: CreateRelationRequest): Promise<CreateRelationResponse> {
    const result = await httpClient.post<{ relation: CreateRelationResponse }>("/admin/relations/cross-service", data);
    return result.relation;
  }

  async deleteRelation(id: string): Promise<void> {
    await httpClient.del<null>(`/admin/relations/${id}`);
  }
}
