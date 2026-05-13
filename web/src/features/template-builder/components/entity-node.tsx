"use client";

import { TemplateNode } from "../domain/template.entity";

interface EntityNodeProps {
  node: TemplateNode;
  path: number[];
  selectedPath: number[];
  onSelect: (path: number[]) => void;
  onRemove: (path: number[]) => void;
}

export function EntityNode({
  node,
  path,
  selectedPath,
  onSelect,
  onRemove,
}: EntityNodeProps) {
  const isSelected =
    path.length === selectedPath.length &&
    path.every((v, i) => v === selectedPath[i]);

  return (
    <div className="ml-4">
      <div
        className={`flex items-center gap-2 p-2 rounded cursor-pointer ${
          isSelected ? "bg-blue-100 border border-blue-300" : "hover:bg-gray-100"
        }`}
        onClick={() => onSelect(path)}
      >
        <span className="font-medium text-sm">{node.entity}</span>
        {node.joinOn.length > 0 && (
          <span className="text-xs text-gray-500">
            ({node.joinOn.map((j) => `${j.parentField}→${j.childField}`).join(", ")})
          </span>
        )}
        {path.length > 0 && (
          <button
            onClick={(e) => {
              e.stopPropagation();
              onRemove(path);
            }}
            className="ml-auto text-red-500 hover:text-red-700 text-xs"
          >
            Remove
          </button>
        )}
      </div>
      {node.children.map((child, i) => (
        <EntityNode
          key={i}
          node={child}
          path={[...path, i]}
          selectedPath={selectedPath}
          onSelect={onSelect}
          onRemove={onRemove}
        />
      ))}
    </div>
  );
}
