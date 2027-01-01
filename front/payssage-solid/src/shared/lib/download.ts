/** Hands a file made of text to the browser. */
export function saveText(name: string, text: string, type = "text/csv") {
  // Spreadsheets only read accents right when the file starts with this mark.
  const url = URL.createObjectURL(
    new Blob(["\uFEFF", text], { type: `${type};charset=utf-8` }),
  );
  const link = document.createElement("a");
  link.href = url;
  link.download = name;
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

/** "Loja online" becomes "loja-online", for the name of a file. */
export const fileSlug = (name: string) =>
  name
    .normalize("NFD")
    .replace(/[\u0300-\u036f]/g, "")
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-|-$/g, "") || "carteira";
