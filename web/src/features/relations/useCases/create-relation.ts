import { RelationRepository } from "../domain/relation.repository";
import { CreateRelationRequest, CreateRelationResponse } from "../domain/relation.entity";

export async function createRelation(
  repo: RelationRepository,
  data: CreateRelationRequest
): Promise<CreateRelationResponse> {
  return repo.createRelation(data);
}
