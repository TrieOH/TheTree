import path from "node:path";
import { API, SignatureKind, SymbolFlags } from "typescript/unstable/async";
import {
  isBinaryExpression,
  isPropertyAccessExpression,
  isStringLiteral,
  isNumericLiteral,
  SyntaxKind,
  type Node,
} from "typescript/unstable/ast";
import type { Plugin } from "vite";

export function apiReference(): Plugin {
  const moduleId = "virtual:api-reference";
  const resolvedId = `\0${moduleId}`;
  return {
    name: "trieoh-components-api-reference",
    resolveId(id) {
      if (id === moduleId) return resolvedId;
    },
    async load(id) {
      if (id !== resolvedId) return;
      const entry = path.resolve(
        import.meta.dirname,
        "../../../lib/ts/ui-solid/src/index.ts",
      );
      const api = new API();
      try {
        const snapshot = await api.updateSnapshot({
          openProjects: [path.resolve(import.meta.dirname, "../tsconfig.json")],
        });
        const project = snapshot.getProjects()[0];
        const { program, checker } = project;
        const source = (await program.getSourceFile(entry))!;
        const reference: Record<
          string,
          {
            name: string;
            type: string;
            required: boolean;
            defaultValue?: string;
            description: string;
          }[]
        > = {};
        for (const file of await program.getSourceFileNames()) {
          if (file.includes("/ui-solid/src/")) this.addWatchFile(file);
        }
        for (const symbol of await checker.getExportsOfModule(
          (await checker.getSymbolAtLocation(source))!,
        )) {
          const component = await checker.getTypeOfSymbolAtLocation(symbol, source);
          const signature = (
            await checker.getSignaturesOfType(component, SignatureKind.Call)
          )[0];
          const parameter = (await signature?.getParameters())?.[0];
          if (!parameter || !/^[A-Z]/.test(symbol.name)) continue;
          const defaults = new Map<string, string>();
          const collectDefaults = (node: Node) => {
            if (
              isBinaryExpression(node) &&
              node.operatorToken.kind === SyntaxKind.QuestionQuestionToken &&
              isPropertyAccessExpression(node.left) &&
              node.left.expression.getText() === parameter.name &&
              (isStringLiteral(node.right) ||
                isNumericLiteral(node.right) ||
                node.right.kind === SyntaxKind.TrueKeyword ||
                node.right.kind === SyntaxKind.FalseKeyword)
            ) {
              defaults.set(node.left.name.getText(), node.right.getText());
            }
            node.forEachChild(collectDefaults);
          };
          const implementation = await signature.declaration?.resolve();
          if (implementation) collectDefaults(implementation);
          const props = await checker.getTypeOfSymbolAtLocation(
            parameter,
            (await parameter.valueDeclaration!.resolve())!,
          );
          reference[symbol.name] = [];
          for (const prop of await checker.getPropertiesOfType(props)) {
            const declaration = prop.valueDeclaration ?? prop.declarations?.[0];
            if (!declaration || !declaration.path.includes("/ui-solid/src/"))
              continue;
            const node = (await declaration.resolve())!;
            const type = await checker.getTypeOfSymbolAtLocation(prop, node);
            reference[symbol.name].push({
              name: prop.name,
              type: await checker.typeToString(type, node),
              required: !(prop.flags & SymbolFlags.Optional),
              defaultValue: defaults.get(prop.name),
              description: await prop.getDocumentationComment(checker),
            });
          }
        }
        return `export default ${JSON.stringify(reference)}`;
      } finally {
        await api.close();
      }
    },
    handleHotUpdate(context) {
      if (!context.file.includes("/ui-solid/src/")) return;
      const module = context.server.moduleGraph.getModuleById(resolvedId);
      if (module) {
        context.server.moduleGraph.invalidateModule(module);
        return [...context.modules, module];
      }
    },
  };
}
