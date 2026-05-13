export interface SchemaVersion {
  id: string;
  version: number;
  schema: object;
  changes: SchemaChange[];
  compatibility_mode: string;
  created_at: string;
}

export interface SchemaChange {
  type: "added" | "removed" | "type_changed";
  entity: string;
  field: string;
  oldValue?: string;
  newValue?: string;
}
