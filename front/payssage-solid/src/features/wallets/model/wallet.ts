export function feeLabel(bps: number) {
  if (!bps) return "Sem taxa";
  const fee = (bps / 10000).toLocaleString("pt-BR", {
    style: "percent",
    maximumFractionDigits: 2,
  });
  return "Taxa de " + fee;
}
