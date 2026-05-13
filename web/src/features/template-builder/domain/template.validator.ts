import { TemplateNode } from "./template.entity";

export interface ValidationError {
  path: number[];
  message: string;
}

/**
 * Validates a template tree for structural correctness.
 */
export function validateTemplate(root: TemplateNode | null): ValidationError[] {
  const errors: ValidationError[] = [];

  if (!root) {
    errors.push({ path: [], message: "Template must have a root node" });
    return errors;
  }

  validateNode(root, [], errors);
  return errors;
}

function validateNode(
  node: TemplateNode,
  path: number[],
  errors: ValidationError[]
): void {
  if (!node.entity || node.entity.trim() === "") {
    errors.push({ path, message: "Node must have an entity name" });
  }

  for (let i = 0; i < node.children.length; i++) {
    const child = node.children[i];

    if (child.joinOn.length === 0) {
      errors.push({
        path: [...path, i],
        message: `Child "${child.entity}" must have at least one join key`,
      });
    }

    for (const key of child.joinOn) {
      if (!key.parentField || !key.childField) {
        errors.push({
          path: [...path, i],
          message: `Join key must specify both parentField and childField`,
        });
      }
    }

    validateNode(child, [...path, i], errors);
  }
}
