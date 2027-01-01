import { describe, expect, test } from "bun:test";
import {
  curlFor,
  variablesFor,
  operations,
  routes,
} from "../src/features/home/operations";

describe("Exemplos do terminal", () => {
  test.each(operations)(
    "$title usa a rota e a credencial esperadas",
    (operation) => {
      const command = curlFor(operation);
      expect(variablesFor(operation)).not.toContain("undefined");
      expect(command).toStartWith(
        "curl -X " + operation.method + ' "$BASE_URL/',
      );
      expect(command).not.toMatch(/\{[a-z_]+\}/);
      expect(command).toContain(
        operation.auth === "user"
          ? "Authorization: Bearer $USER_TOKEN"
          : "X-API-Key: $WALLET_KEY",
      );
      expect(command.includes("Content-Type: application/json")).toBe(
        !!operation.body,
      );
      if (operation.method === "GET") expect(command).not.toContain("-d '");
    },
  );

  test("o Pix usa o vendedor e o documento do ambiente", () => {
    const command = curlFor(routes.createPix);
    expect(command).toContain("/wallets/$WALLET_ID/intents");
    expect(command).toContain('"$SELLER_ID"');
    expect(command).toContain('"$DOC"');
    expect(routes.createPix.response.status).toBe("pending");
  });
});

// Use the checked-in feature contracts even on a fresh clone without generated clients.
const features = [
  "intents",
  "wallet_keys",
  "webhook_deliveries",
  "webhook_endpoints",
  "oauth",
];
const paths = {};
for (const feature of features) {
  const file = Bun.file(
    import.meta.dir +
      "/../../../api/payssage/internal/features/" +
      feature +
      "/spec.yml",
  );
  const source = await file.text();
  // Strip the generator's YAML shorthands, retaining the referenced model names.
  const spec = Bun.YAML.parse(
    source.replace(/!(?:path|body|json|list)\b */g, ""),
  );
  Object.assign(paths, spec.paths);
}
test.each(operations)(
  "$title corresponde à especificação do Payssage",
  (op) => {
    const endpoint = paths[op.path]?.[op.method.toLowerCase()];
    expect(endpoint).toBeDefined();
    expect(endpoint.responses).toHaveProperty(String(op.status));
    expect(Boolean(endpoint.requestBody)).toBe(Boolean(op.body));
    const auth = op.auth === "wallet" ? "apiKeyAuth" : "bearerAuth";
    expect(endpoint.security ?? [{ bearerAuth: [] }]).toContainEqual({
      [auth]: [],
    });
    if (op.body)
      expect(
        JSON.parse(op.body.replaceAll(/'"\$\w+"'/g, "example")),
      ).toBeObject();
  },
);
test("o histórico contém uma lista de eventos em items", () => {
  expect(routes.history.response.items[0].what).toBe("created");
});
