import { Extension } from "@tiptap/react";
import { Plugin } from "@tiptap/pm/state";
import { TableCell, TableHeader } from "@tiptap/extension-table";

// A GFM cell holds inline content on one line, so a cell is a single paragraph (Enter does nothing there).
export const SingleParagraphCell = TableCell.extend({ content: "paragraph" });
export const SingleParagraphHeader = TableHeader.extend({ content: "paragraph" });

/**
 * A hard break in a cell would be saved as `<br>`, which the API rejects as raw HTML (CAT-12).
 * Shift+Enter and pasted line breaks inside a cell become a space instead.
 */
export const NoBreakInCells = Extension.create({
  name: "noBreakInCells",
  addProseMirrorPlugins() {
    return [
      new Plugin({
        appendTransaction(trs, _old, state) {
          if (!trs.some((t) => t.docChanged)) return null;
          const hits: number[] = [];
          state.doc.descendants((node, pos) => {
            if (node.type.name !== "hardBreak") return;
            const $pos = state.doc.resolve(pos);
            const cell = $pos.node($pos.depth - 1)?.type.name;
            if (cell === "tableCell" || cell === "tableHeader") hits.push(pos);
          });
          if (hits.length === 0) return null;
          const tr = state.tr;
          for (const pos of hits.reverse()) tr.replaceWith(pos, pos + 1, state.schema.text(" "));
          return tr;
        },
      }),
    ];
  },
});
