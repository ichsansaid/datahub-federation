export interface CrossServiceRelation {
  id: string;
  source_service_id: string;
  source_entity: string;
  source_field: string;
  target_service_id: string;
  target_entity: string;
  target_field: string;
  created_at: string;
}

export interface CreateRelationRequest {
  source_service_id: string;
  source_entity: string;
  source_field: string;
  target_service_id: string;
  target_entity: string;
  target_field: string;
}

export interface CreateRelationResponse {
  id: string;
}
