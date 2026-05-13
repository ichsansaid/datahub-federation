import { TemplateNode } from "../domain/template.entity";

/**
 * Adds a child node at the specified path in the template tree.
 * Returns a new tree (immutable update).
 */
export function addNode(
  root: TemplateNode,
  path: number[],
  newNode: TemplateNode
): TemplateNode {
  if (path.length === 0) {
    return {
      ...root,
      children: [...root.children, newNode],
    };
  }

  const [head, ...rest] = path;
  return {
    ...root,
    children: root.children.map((child, i) =>
      i === head ? addNode(child, rest, newNode) : child
    ),
  };
}
