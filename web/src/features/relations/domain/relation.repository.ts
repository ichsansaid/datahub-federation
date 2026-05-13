import { PaginatedResponse } from "@shared/lib/types";
import { CrossServiceRelation, CreateRelationRequest, CreateRelationResponse } from "./relation.entity";

export interface RelationRepository {
  listRelations(params?: { limit?: number; offset?: number }): Promise<PaginatedResponse<CrossServiceRelation>>;
  createRelation(data: CreateRelationRequest): Promise<CreateRelationResponse>;
  deleteRelation(id: string): Promise<void>;
}
