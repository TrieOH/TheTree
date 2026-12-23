// `![The new page](../../assets/x.webp)` in a doc: the file is imported, so
// Vite bundles it and the page gets its built address.

interface MdNode {
  type: string;
  url?: string;
  alt?: string | null;
  children?: MdNode[];
  [key: string]: unknown;
}

const RELATIVE = /^\.{1,2}\//;

const importOf = (name: string, url: string): MdNode => ({
  type: "mdxjsEsm",
  value: `import ${name} from ${JSON.stringify(url)};`,
  data: {
    estree: {
      type: "Program",
      sourceType: "module",
      body: [
        {
          type: "ImportDeclaration",
          specifiers: [{ type: "ImportDefaultSpecifier", local: { type: "Identifier", name } }],
          source: { type: "Literal", value: url, raw: JSON.stringify(url) },
        },
      ],
    },
  },
});

const image = (name: string, alt: string): MdNode => ({
  type: "mdxJsxTextElement",
  name: "img",
  attributes: [
    {
      type: "mdxJsxAttribute",
      name: "src",
      value: {
        type: "mdxJsxAttributeValueExpression",
        value: name,
        data: {
          estree: {
            type: "Program",
            sourceType: "module",
            body: [{ type: "ExpressionStatement", expression: { type: "Identifier", name } }],
          },
        },
      },
    },
    { type: "mdxJsxAttribute", name: "alt", value: alt },
    { type: "mdxJsxAttribute", name: "loading", value: "lazy" },
  ],
  children: [],
});

export function remarkImages() {
  return (tree: MdNode) => {
    const imports: MdNode[] = [];
    const visit = (node: MdNode) => {
      if (!node.children) return;
      node.children = node.children.map((child) => {
        if (child.type !== "image" || !RELATIVE.test(child.url ?? "")) {
          visit(child);
          return child;
        }
        const name = `docImage${imports.length}`;
        imports.push(importOf(name, child.url!));
        return image(name, child.alt ?? "");
      });
    };
    visit(tree);
    tree.children = [...imports, ...(tree.children ?? [])];
  };
}
