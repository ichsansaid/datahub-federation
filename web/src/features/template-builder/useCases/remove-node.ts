import { TemplateNode } from "../domain/template.entity";

/**
 * Removes a node at the specified path in the template tree.
 * Returns a new tree (immutable update).
 */
export function removeNode(
  root: TemplateNode,
  path: number[]
): TemplateNode {
  if (path.length === 0) {
    throw new Error("Cannot remove root node");
  }

  if (path.length === 1) {
    return {
      ...root,
      children: root.children.filter((_, i) => i !== path[0]),
    };
  }

  const [head, ...rest] = path;
  return {
    ...root,
    children: root.children.map((child, i) =>
      i === head ? removeNode(child, rest) : child
    ),
  };
}
