export interface Tenant {
  id: string;
  name: string;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface TenantView {
  id: string;
  tenant_id: string;
  name: string;
  response_format: TransformMode;
  response_template?: ResponseTemplate;
  restricted_fields: string[];
  is_valid: boolean;
  created_at: string;
  updated_at: string;
}

export type TransformMode = "flatten" | "template";

export interface ResponseTemplate {
  root: TemplateNode;
}

export interface TemplateNode {
  entity: string;
  joinOn: JoinKey[];
  children: TemplateNode[];
}

export interface JoinKey {
  parentField: string;
  childField: string;
}
