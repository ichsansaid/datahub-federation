"use client";

import { TemplateNode } from "../domain/template.entity";
import { EntityNode } from "./entity-node";

interface TemplateCanvasProps {
  root: TemplateNode | null;
  selectedPath: number[];
  onSelectNode: (path: number[]) => void;
  onRemoveNode: (path: number[]) => void;
}

export function TemplateCanvas({
  root,
  selectedPath,
  onSelectNode,
  onRemoveNode,
}: TemplateCanvasProps) {
  if (!root) {
    return (
      <div className="flex items-center justify-center h-64 border-2 border-dashed border-gray-300 rounded-lg">
        <p className="text-gray-500">No template configured. Add a root entity to begin.</p>
      </div>
    );
  }

  return (
    <div className="p-4 border rounded-lg bg-gray-50 overflow-auto">
      <EntityNode
        node={root}
        path={[]}
        selectedPath={selectedPath}
        onSelect={onSelectNode}
        onRemove={onRemoveNode}
      />
    </div>
  );
}
