"use client";

import { BetweenHorizontalEnd, BetweenVerticalEnd, Bold, Columns3, Heading3, Italic, Link2, List, ListOrdered, Rows3, Table as TableIcon, Trash2 } from "lucide-react";
import { type Editor, EditorContent, useEditor, useEditorState } from "@tiptap/react";
import { Markdown } from "@tiptap/markdown";
import StarterKit from "@tiptap/starter-kit";
import { TableKit } from "@tiptap/extension-table";
import { useState } from "react";
import { NoBreakInCells, SingleParagraphCell, SingleParagraphHeader } from "./markdown-table";

export type MarkdownEditorLabels = { toolbar: string; bold: string; italic: string; heading: string; bulletList: string; orderedList: string; link: string; linkPrompt: string; table: string; insertTable: string; addRow: string; addColumn: string; deleteRow: string; deleteColumn: string; deleteTable: string };

const btn = "inline-flex min-h-11 min-w-11 items-center justify-center rounded-lg text-bean hover:bg-sand/60 aria-pressed:bg-sand";

/** The first row is the GFM header row; a table cannot be saved without it. */
function inFirstRow(editor: Editor): boolean {
  const { $from } = editor.state.selection;
  for (let d = $from.depth; d > 0; d--) if ($from.node(d).type.name === "tableRow") return $from.index(d - 1) === 0;
  return false;
}

/**
 * WYSIWYG editor that stores Markdown. Only formats the server renders and accepts are offered;
 * the Markdown goes out through a hidden input named `name`, so it works inside a plain form.
 */
export function MarkdownEditor({ name, label, defaultValue = "", labels }: { name: string; label: string; defaultValue?: string; labels: MarkdownEditorLabels }) {
  const [md, setMd] = useState(defaultValue);
  const editor = useEditor({
    immediatelyRender: false,
    extensions: [
      StarterKit.configure({
        heading: { levels: [3] },
        link: { openOnClick: false, autolink: false },
        underline: false, strike: false, code: false, codeBlock: false, blockquote: false, horizontalRule: false,
      }),
      TableKit.configure({ tableCell: false, tableHeader: false }),
      SingleParagraphCell,
      SingleParagraphHeader,
      NoBreakInCells,
      Markdown,
    ],
    content: defaultValue,
    contentType: "markdown",
    editorProps: { attributes: { role: "textbox", "aria-multiline": "true", "aria-label": label, class: "md-body min-h-32 px-3 py-2 outline-none" } },
    onUpdate: ({ editor }) => setMd(editor.getMarkdown()),
  });
  const active = useEditorState({
    editor,
    selector: ({ editor }) => ({
      bold: !!editor?.isActive("bold"), italic: !!editor?.isActive("italic"), heading: !!editor?.isActive("heading", { level: 3 }),
      bulletList: !!editor?.isActive("bulletList"), orderedList: !!editor?.isActive("orderedList"), link: !!editor?.isActive("link"),
      table: !!editor?.isActive("table"), headerRow: !!editor && inFirstRow(editor),
    }),
  });

  function toggleLink() {
    if (!editor) return;
    if (editor.isActive("link")) return void editor.chain().focus().unsetLink().run();
    const href = window.prompt(labels.linkPrompt, "https://")?.trim();
    if (href) editor.chain().focus().setLink({ href }).run();
  }

  const items = [
    { key: "bold", label: labels.bold, Icon: Bold, run: () => editor?.chain().focus().toggleBold().run() },
    { key: "italic", label: labels.italic, Icon: Italic, run: () => editor?.chain().focus().toggleItalic().run() },
    { key: "heading", label: labels.heading, Icon: Heading3, run: () => editor?.chain().focus().toggleHeading({ level: 3 }).run() },
    { key: "bulletList", label: labels.bulletList, Icon: List, run: () => editor?.chain().focus().toggleBulletList().run() },
    { key: "orderedList", label: labels.orderedList, Icon: ListOrdered, run: () => editor?.chain().focus().toggleOrderedList().run() },
    { key: "link", label: labels.link, Icon: Link2, run: toggleLink },
  ] as const;
  const tableItems = [
    { key: "addRow", label: labels.addRow, Icon: BetweenHorizontalEnd, run: () => editor?.chain().focus().addRowAfter().run(), off: false },
    { key: "addColumn", label: labels.addColumn, Icon: BetweenVerticalEnd, run: () => editor?.chain().focus().addColumnAfter().run(), off: false },
    { key: "deleteRow", label: labels.deleteRow, Icon: Rows3, run: () => editor?.chain().focus().deleteRow().run(), off: active?.headerRow ?? false },
    { key: "deleteColumn", label: labels.deleteColumn, Icon: Columns3, run: () => editor?.chain().focus().deleteColumn().run(), off: false },
    { key: "deleteTable", label: labels.deleteTable, Icon: Trash2, run: () => editor?.chain().focus().deleteTable().run(), off: false },
  ];

  return (
    <div className="mt-1 rounded-lg border border-sand bg-white focus-within:outline-2 focus-within:outline-clay">
      <div role="toolbar" aria-label={labels.toolbar} className="flex flex-wrap gap-1 border-b border-sand p-1">
        {items.map(({ key, label: l, Icon, run }) => (
          <button key={key} type="button" aria-label={l} title={l} aria-pressed={active?.[key] ?? false} onMouseDown={(e) => e.preventDefault()} onClick={run} className={btn}>
            <Icon aria-hidden size={18} />
          </button>
        ))}
        <button type="button" aria-label={labels.insertTable} title={labels.insertTable} onMouseDown={(e) => e.preventDefault()} onClick={() => editor?.chain().focus().insertTable({ rows: 3, cols: 3, withHeaderRow: true }).run()} className={btn}>
          <TableIcon aria-hidden size={18} />
        </button>
        {active?.table && (
          <div role="group" aria-label={labels.table} className="flex flex-wrap gap-1 border-l border-sand pl-1">
            {tableItems.map(({ key, label: l, Icon, run, off }) => (
              <button key={key} type="button" aria-label={l} title={l} disabled={off} onMouseDown={(e) => e.preventDefault()} onClick={run} className={`${btn} disabled:cursor-not-allowed disabled:opacity-40`}>
                <Icon aria-hidden size={18} />
              </button>
            ))}
          </div>
        )}
      </div>
      <EditorContent editor={editor} />
      <input type="hidden" name={name} value={md} />
    </div>
  );
}
