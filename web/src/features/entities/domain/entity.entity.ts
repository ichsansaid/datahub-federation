export interface EntityField {
  name: string;
  type: string;
  is_id: boolean;
}

export interface ServiceEntity {
  name: string;
  fields: EntityField[];
}
