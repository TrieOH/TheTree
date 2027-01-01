/** 250 basis points are "2,5". */
export const feeText = (bps: number) =>
  (bps / 100).toLocaleString("pt-BR", { useGrouping: false });

/** The basis points of a percentage as it is typed, or NaN when it isn't one. */
export const readFee = (text: string) =>
  /^\d{1,3}([.,]\d{1,2})?$/.test(text.trim())
    ? Math.round(Number(text.trim().replace(",", ".")) * 100)
    : NaN;
