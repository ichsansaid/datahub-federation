"use client";

import { useState } from "react";
import { JoinKey } from "../domain/template.entity";

interface JoinKeyEditorProps {
  joinKeys: JoinKey[];
  onChange: (keys: JoinKey[]) => void;
}

export function JoinKeyEditor({ joinKeys, onChange }: JoinKeyEditorProps) {
  const [parentField, setParentField] = useState("");
  const [childField, setChildField] = useState("");

  const addKey = () => {
    if (!parentField || !childField) return;
    onChange([...joinKeys, { parentField, childField }]);
    setParentField("");
    setChildField("");
  };

  const removeKey = (index: number) => {
    onChange(joinKeys.filter((_, i) => i !== index));
  };

  return (
    <div className="space-y-2">
      <h4 className="text-sm font-medium text-gray-700">Join Keys</h4>
      {joinKeys.map((key, i) => (
        <div key={i} className="flex items-center gap-2 text-sm">
          <span className="text-gray-600">
            {key.parentField} → {key.childField}
          </span>
          <button
            onClick={() => removeKey(i)}
            className="text-red-500 hover:text-red-700 text-xs"
          >
            ×
          </button>
        </div>
      ))}
      <div className="flex gap-2">
        <input
          type="text"
          placeholder="Parent field"
          value={parentField}
          onChange={(e) => setParentField(e.target.value)}
          className="flex-1 px-2 py-1 text-sm border rounded"
        />
        <input
          type="text"
          placeholder="Child field"
          value={childField}
          onChange={(e) => setChildField(e.target.value)}
          className="flex-1 px-2 py-1 text-sm border rounded"
        />
        <button
          onClick={addKey}
          className="px-2 py-1 text-sm bg-blue-500 text-white rounded hover:bg-blue-600"
        >
          Add
        </button>
      </div>
    </div>
  );
}
