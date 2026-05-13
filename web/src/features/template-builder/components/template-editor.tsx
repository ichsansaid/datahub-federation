"use client";

import { useState } from "react";
import { ResponseTemplate, TemplateNode } from "@/features/tenants/domain/tenant.entity";
import { useTemplateBuilder } from "../hooks/use-template-builder";
import { JoinKey } from "../domain/template.entity";
import { TemplateCanvas } from "./template-canvas";
import { JoinKeyEditor } from "./join-key-editor";

interface TemplateEditorProps {
  template: ResponseTemplate | undefined;
  onChange: (template: ResponseTemplate | undefined) => void;
}

export function TemplateEditor({ template, onChange }: TemplateEditorProps) {
  const {
    state,
    errors,
    setRoot,
    addChild,
    removeChild,
    selectNode,
    validate,
  } = useTemplateBuilder(template?.root);

  const [newEntityName, setNewEntityName] = useState("");
  const [newJoinKeys, setNewJoinKeys] = useState<JoinKey[]>([]);
  const [showPreview, setShowPreview] = useState(false);

  // Sync changes back to parent
  const syncToParent = (root: TemplateNode | null) => {
    if (root) {
      onChange({ root });
    } else {
      onChange(undefined);
    }
  };

  const handleSetRoot = () => {
    if (!newEntityName.trim()) return;
    const root: TemplateNode = {
      entity: newEntityName.trim(),
      joinOn: [],
      children: [],
    };
    setRoot(root);
    syncToParent(root);
    setNewEntityName("");
  };

  const handleAddChild = () => {
    if (!newEntityName.trim()) return;
    addChild(state.selectedNodePath, newEntityName.trim(), newJoinKeys);
    // Rebuild the template from state after adding
    if (state.root) {
      const newNode: TemplateNode = {
        entity: newEntityName.trim(),
        joinOn: newJoinKeys,
        children: [],
      };
      const updated = addNodeToTree(state.root, state.selectedNodePath, newNode);
      syncToParent(updated);
    }
    setNewEntityName("");
    setNewJoinKeys([]);
  };

  const handleRemoveNode = (path: number[]) => {
    removeChild(path);
    if (state.root) {
      const updated = removeNodeFromTree(state.root, path);
      syncToParent(updated);
    }
  };

  const handleValidate = () => {
    const isValid = validate();
    if (!isValid) {
      // Errors are displayed below
    }
  };

  const templateJson = state.root
    ? JSON.stringify({ root: state.root }, null, 2)
    : "null";

  return (
    <div className="space-y-4 border border-gray-200 rounded-lg p-4">
      {/* Tree View */}
      <div>
        <h4 className="text-sm font-medium text-gray-700 mb-2">Template Tree</h4>
        <TemplateCanvas
          root={state.root}
          selectedPath={state.selectedNodePath}
          onSelectNode={selectNode}
          onRemoveNode={handleRemoveNode}
        />
      </div>

      {/* Add Node Controls */}
      <div className="border-t border-gray-200 pt-4 space-y-3">
        <h4 className="text-sm font-medium text-gray-700">
          {state.root ? "Add Child Entity" : "Set Root Entity"}
        </h4>
        <div className="flex gap-2">
          <input
            type="text"
            value={newEntityName}
            onChange={(e) => setNewEntityName(e.target.value)}
            placeholder="Entity name (e.g., Merchant)"
            className="flex-1 px-3 py-2 text-sm border border-gray-300 rounded-md focus:outline-none focus:ring-2 focus:ring-blue-500"
          />
          {state.root ? (
            <button
              onClick={handleAddChild}
              disabled={!newEntityName.trim()}
              className="px-4 py-2 text-sm bg-blue-600 text-white rounded-md hover:bg-blue-700 disabled:opacity-50 disabled:cursor-not-allowed"
            >
              Add Child
            </button>
          ) : (
            <button
              onClick={handleSetRoot}
              disabled={!newEntityName.trim()}
              className="px-4 py-2 text-sm bg-blue-600 text-white rounded-md hover:bg-blue-700 disabled:opacity-50 disabled:cursor-not-allowed"
            >
              Set Root
            </button>
          )}
        </div>

        {/* JoinKey Editor (only when adding children) */}
        {state.root && (
          <JoinKeyEditor joinKeys={newJoinKeys} onChange={setNewJoinKeys} />
        )}
      </div>

      {/* Validation & Preview */}
      <div className="border-t border-gray-200 pt-4 flex items-center gap-2">
        <button
          onClick={handleValidate}
          className="px-3 py-1.5 text-xs bg-gray-200 text-gray-700 rounded hover:bg-gray-300"
        >
          Validate
        </button>
        <button
          onClick={() => setShowPreview(!showPreview)}
          className="px-3 py-1.5 text-xs bg-gray-200 text-gray-700 rounded hover:bg-gray-300"
        >
          {showPreview ? "Hide Preview" : "Show JSON Preview"}
        </button>
      </div>

      {/* Validation Errors */}
      {errors.length > 0 && (
        <div className="bg-red-50 border border-red-200 rounded-md p-3">
          <h5 className="text-sm font-medium text-red-800 mb-1">Validation Errors</h5>
          <ul className="list-disc list-inside text-sm text-red-700 space-y-1">
            {errors.map((err, i) => (
              <li key={i}>{err.message}</li>
            ))}
          </ul>
        </div>
      )}

      {/* JSON Preview */}
      {showPreview && (
        <div className="bg-gray-900 rounded-md p-4 overflow-auto max-h-48">
          <pre className="text-xs text-green-400 font-mono whitespace-pre-wrap">
            {templateJson}
          </pre>
        </div>
      )}
    </div>
  );
}

// Helper: immutable add node to tree
function addNodeToTree(
  root: TemplateNode,
  path: number[],
  newNode: TemplateNode
): TemplateNode {
  if (path.length === 0) {
    return { ...root, children: [...root.children, newNode] };
  }
  const [head, ...rest] = path;
  return {
    ...root,
    children: root.children.map((child, i) =>
      i === head ? addNodeToTree(child, rest, newNode) : child
    ),
  };
}

// Helper: immutable remove node from tree
function removeNodeFromTree(
  root: TemplateNode,
  path: number[]
): TemplateNode {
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
      i === head ? removeNodeFromTree(child, rest) : child
    ),
  };
}
