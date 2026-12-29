import {
  createSchema,
  Schema,
  minLength,
} from "@trieoh/front-core-solid/effect-schema";

const walletName = createSchema(Schema.Trim.pipe(minLength(1)));

export function walletInput(name: string, org?: string) {
  const result = walletName.safeParse(name);
  if (!result.success) return;
  return org
    ? { name: result.data, organization_id: org }
    : { name: result.data };
}

export function feeLabel(bps: number) {
  if (!bps) return "Sem taxa";
  const fee = (bps / 10000).toLocaleString("pt-BR", {
    style: "percent",
    maximumFractionDigits: 2,
  });
  return "Taxa de " + fee;
}
