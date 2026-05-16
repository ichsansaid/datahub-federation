"use client";

import { useCallback } from "react";
import Editor, { OnMount } from "@monaco-editor/react";

interface CodeEditorProps {
  value: string;
  onChange: (value: string) => void;
  language?: string;
  placeholder?: string;
  height?: string;
  readOnly?: boolean;
}

/**
 * Code editor component using Monaco Editor.
 * Configured for GraphQL by default with syntax highlighting.
 */
export function CodeEditor({
  value,
  onChange,
  language = "graphql",
  placeholder,
  height = "200px",
  readOnly = false,
}: CodeEditorProps) {
  const handleEditorMount: OnMount = useCallback((editor) => {
    // Focus the editor on mount
    editor.focus();
  }, []);

  const handleChange = useCallback(
    (val: string | undefined) => {
      onChange(val ?? "");
    },
    [onChange]
  );

  return (
    <div className="border border-gray-300 rounded-md overflow-hidden">
      <Editor
        height={height}
        language={language}
        value={value}
        onChange={handleChange}
        onMount={handleEditorMount}
        theme="vs-dark"
        options={{
          minimap: { enabled: false },
          fontSize: 13,
          lineNumbers: "on",
          scrollBeyondLastLine: false,
          wordWrap: "on",
          tabSize: 2,
          automaticLayout: true,
          readOnly,
          placeholder,
          padding: { top: 12, bottom: 12 },
          renderLineHighlight: "line",
          scrollbar: {
            verticalScrollbarSize: 8,
            horizontalScrollbarSize: 8,
          },
        }}
        loading={
          <div className="flex items-center justify-center h-full bg-gray-900 text-gray-400 text-sm">
            Loading editor...
          </div>
        }
      />
    </div>
  );
}
