"use client";

import { useState, useCallback } from "react";
import { TemplateNode, TemplateState, JoinKey } from "../domain/template.entity";
import { ValidationError, validateTemplate } from "../domain/template.validator";
import { addNode } from "../useCases/add-node";
import { removeNode } from "../useCases/remove-node";

export function useTemplateBuilder(initialRoot?: TemplateNode) {
  const [state, setState] = useState<TemplateState>({
    root: initialRoot ?? null,
    selectedNodePath: [],
    isDirty: false,
  });
  const [errors, setErrors] = useState<ValidationError[]>([]);

  const setRoot = useCallback((root: TemplateNode) => {
    setState({ root, selectedNodePath: [], isDirty: true });
  }, []);

  const addChild = useCallback(
    (path: number[], entity: string, joinOn: JoinKey[]) => {
      if (!state.root) return;
      const newNode: TemplateNode = { entity, joinOn, children: [] };
      const updated = addNode(state.root, path, newNode);
      setState((prev) => ({ ...prev, root: updated, isDirty: true }));
    },
    [state.root]
  );

  const removeChild = useCallback(
    (path: number[]) => {
      if (!state.root) return;
      const updated = removeNode(state.root, path);
      setState((prev) => ({ ...prev, root: updated, isDirty: true }));
    },
    [state.root]
  );

  const selectNode = useCallback((path: number[]) => {
    setState((prev) => ({ ...prev, selectedNodePath: path }));
  }, []);

  const validate = useCallback(() => {
    const validationErrors = validateTemplate(state.root);
    setErrors(validationErrors);
    return validationErrors.length === 0;
  }, [state.root]);

  return {
    state,
    errors,
    setRoot,
    addChild,
    removeChild,
    selectNode,
    validate,
  };
}
