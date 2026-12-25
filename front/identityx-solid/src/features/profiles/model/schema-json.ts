type ParsedSchema =
  | { valid: true; value: Record<string, unknown> }
  | { valid: false; message: string; line: number; offset: number };

class JsonProblem extends Error {
  constructor(
    message: string,
    readonly offset: number,
  ) {
    super(message);
  }
}

/** Reads the schema, or says in plain words what is wrong and where. */
export function parseSchemaJson(text: string): ParsedSchema {
  const problem = (message: string, offset: number): ParsedSchema => ({
    valid: false,
    message,
    offset,
    line: text.slice(0, offset).split("\n").length,
  });

  try {
    const value: unknown = JSON.parse(text);
    if (typeof value === "object" && value !== null && !Array.isArray(value))
      return { valid: true, value: value as Record<string, unknown> };
    return problem("A schema must start with { and end with }.", 0);
  } catch {
    const found = findProblem(text);
    return problem(
      found?.message ?? "This is not valid JSON.",
      found?.offset ?? 0,
    );
  }
}

const SCALAR =
  /(?:true|false|null|-?(?:0|[1-9]\d*)(?:\.\d+)?(?:[eE][+-]?\d+)?)(?![\w.])/y;
const STRING = /"(?:[^"\\\n\r\t]|\\(?:["\\/bfnrt]|u[\da-fA-F]{4}))*"/y;

// Browsers word these errors differently and most leave out the position.
function findProblem(text: string): JsonProblem | undefined {
  let at = 0;
  // Where the last thing that made sense ended: a missing comma belongs there.
  let done = 0;

  const fail = (message: string, offset = at): never => {
    throw new JsonProblem(message, offset);
  };
  const peek = () => {
    while (/[ \t\r\n]/.test(text[at] ?? "")) at++;
    if (text[at] === "/") fail("JSON has no comments. Remove this one.");
    return text[at];
  };
  const read = (pattern: RegExp) => {
    pattern.lastIndex = at;
    const found = pattern.exec(text)?.[0];
    if (!found) return false;
    at += found.length;
    done = at;
    return true;
  };

  function string() {
    if (read(STRING)) return;
    const line = text.slice(at + 1).split("\n", 1)[0].replace(/\\./g, "");
    fail(
      line.includes('"')
        ? "This text has a character JSON does not accept."
        : "This text has no closing quote.",
    );
  }

  function list(close: "}" | "]", item: () => void) {
    at++;
    if (peek() === close) {
      at++;
      done = at;
      return;
    }
    for (;;) {
      item();
      const next = peek();
      if (next === close) {
        at++;
        done = at;
        return;
      }
      if (next === undefined) fail(`A closing ${close} is missing.`, done);
      if (next !== ",") fail("A comma is missing after this.", done);
      const comma = at++;
      if (peek() === close) fail(`Remove the comma before ${close}.`, comma);
    }
  }

  function property() {
    const next = peek();
    if (next === undefined) fail("A closing } is missing.", done);
    if (next !== '"') fail("Property names need double quotes.");
    string();
    if (peek() !== ":") fail("A colon is missing after this name.", done);
    at++;
    value();
  }

  function value() {
    const next = peek();
    if (next === "{") return list("}", property);
    if (next === "[") return list("]", value);
    if (next === '"') return string();
    if (read(SCALAR)) return;
    if (next === undefined) fail("The value is missing here.", done);
    if (next === "'") fail("Use double quotes instead of single ones.");
    if (/[\w$]/.test(next)) fail("Text values need double quotes.");
    fail("A value is missing here.");
  }

  try {
    if (peek() === undefined) fail("The schema is empty.", 0);
    value();
    if (peek() !== undefined) fail("Remove what comes after the schema.");
  } catch (error) {
    if (error instanceof JsonProblem) return error;
    throw error;
  }
}
