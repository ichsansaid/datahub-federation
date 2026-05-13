export interface TemplateNode {
  entity: string;
  joinOn: JoinKey[];
  children: TemplateNode[];
}

export interface JoinKey {
  parentField: string;
  childField: string;
}

export interface TemplateState {
  root: TemplateNode | null;
  selectedNodePath: number[];
  isDirty: boolean;
}
