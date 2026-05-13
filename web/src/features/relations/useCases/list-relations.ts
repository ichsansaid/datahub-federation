import { RelationRepository } from "../domain/relation.repository";
import { CrossServiceRelation } from "../domain/relation.entity";
import { PaginatedResponse } from "@shared/lib/types";

export class ListRelationsUseCase {
  constructor(private readonly repo: RelationRepository) {}

  async execute(params?: { limit?: number; offset?: number }): Promise<PaginatedResponse<CrossServiceRelation>> {
    return this.repo.listRelations(params);
  }
}
