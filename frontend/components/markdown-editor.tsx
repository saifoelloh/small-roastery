"use client";

import { Bold, Heading3, Italic, Link2, List, ListOrdered } from "lucide-react";
import { EditorContent, useEditor, useEditorState } from "@tiptap/react";
import { Markdown } from "@tiptap/markdown";
import StarterKit from "@tiptap/starter-kit";
import { useState } from "react";

export type MarkdownEditorLabels = { toolbar: string; bold: string; italic: string; heading: string; bulletList: string; orderedList: string; link: string; linkPrompt: string };

const btn = "inline-flex min-h-11 min-w-11 items-center justify-center rounded-lg text-bean hover:bg-sand/60 aria-pressed:bg-sand";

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

  return (
    <div className="mt-1 rounded-lg border border-sand bg-white focus-within:outline-2 focus-within:outline-clay">
      <div role="toolbar" aria-label={labels.toolbar} className="flex flex-wrap gap-1 border-b border-sand p-1">
        {items.map(({ key, label: l, Icon, run }) => (
          <button key={key} type="button" aria-label={l} title={l} aria-pressed={active?.[key] ?? false} onMouseDown={(e) => e.preventDefault()} onClick={run} className={btn}>
            <Icon aria-hidden size={18} />
          </button>
        ))}
      </div>
      <EditorContent editor={editor} />
      <input type="hidden" name={name} value={md} />
    </div>
  );
}
