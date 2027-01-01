import { cn, Combobox } from "@trieoh/ui-solid";
import type { Wallet } from "@trieoh/payssage-api/schemas";
import { Show } from "solid-js";
import { useGroups } from "@/features/groups/api";
import { useSellers } from "@/features/sellers/api";
import { shortId } from "@/shared/lib/text";

/** A filter in a row of them, tinted while it is in use. */
export const filterClass = (on?: string) =>
  cn(
    "min-w-0 sm:w-40 sm:max-w-52 sm:grow",
    on && "[&>button]:border-accent/45 [&>button]:bg-accent/8",
  );

/** Whose payments, and of what. Each shows up once there is something to pick. */
export function PartyFilters(props: {
  wallet: Wallet;
  seller?: string;
  group?: string;
  onChange: (next: { seller?: string; group?: string }) => void;
}) {
  const sellers = useSellers(props.wallet);
  const groups = useGroups(props.wallet);
  const sellerOptions = () => [
    { value: "", label: "Todos os vendedores" },
    ...(sellers().data ?? []).map((seller) => ({
      value: seller.id,
      label: shortId(seller.id),
      keywords: `${seller.id} ${seller.provider_user_id}`,
    })),
  ];
  const groupOptions = () => [
    { value: "", label: "Todos os grupos" },
    ...(groups().data ?? []).map((group) => ({
      value: group.id,
      label: group.label || group.id,
      keywords: group.id,
    })),
  ];
  return (
    <>
      <Show when={sellerOptions().length > 2 || props.seller}>
        <Combobox
          class={cn(filterClass(props.seller), "sm:w-45")}
          aria-label="Vendedor"
          options={sellerOptions()}
          value={props.seller ?? ""}
          onChange={(seller) => props.onChange({ seller: seller || undefined })}
          placeholder="Todos os vendedores"
        />
      </Show>
      <Show when={groupOptions().length > 1 || props.group}>
        <Combobox
          class={filterClass(props.group)}
          aria-label="Grupo"
          options={groupOptions()}
          value={props.group ?? ""}
          onChange={(group) => props.onChange({ group: group || undefined })}
          placeholder="Todos os grupos"
        />
      </Show>
    </>
  );
}
