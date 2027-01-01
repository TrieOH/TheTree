import type {
  Notification,
  NotificationKind,
  NotificationList,
} from "@trieoh/payssage-api/schemas";

/** What happened. The name of the wallet or organization comes after it. */
export const notificationTexts: Record<NotificationKind, string> = {
  seller_disconnected: "Um vendedor se desconectou",
  webhook_failing: "Um webhook está falhando",
  dispute_opened: "Uma disputa foi aberta",
  dispute_lost: "Uma disputa foi perdida",
  high_refunds: "Um vendedor devolveu muitos pagamentos",
  invitation: "Você recebeu um convite",
  invitation_accepted: "Um convite foi aceito",
  transfer_offered: "Você recebeu uma oferta de transferência",
  transfer_accepted: "Uma transferência foi aceita",
  deleted: "Algo foi excluído e será apagado em 30 dias",
  replace_keys: "Troque as chaves de uma carteira",
};

/** The page where someone can do something about it. */
export function notificationLink({
  kind,
  reference_id: id,
  details,
}: Pick<Notification, "kind" | "reference_id" | "details">) {
  const wallet = { org: details.organization_id, wallet: details.wallet_id };
  if (details.wallet_id)
    switch (kind) {
      case "dispute_opened":
      case "dispute_lost":
        return {
          to: "/admin/transactions/$intentId",
          params: { intentId: id },
          search: wallet,
        } as const;
      case "seller_disconnected":
      case "high_refunds":
        return { to: "/admin/sellers", search: wallet } as const;
      case "webhook_failing":
        return {
          to: "/admin/webhooks",
          search: { ...wallet, endpoint: id },
        } as const;
      case "replace_keys":
        return { to: "/admin/keys", search: wallet } as const;
      // It can still be restored there, by who owns it.
      case "deleted":
        return {
          to: "/admin/wallets",
          search: { org: details.organization_id },
        } as const;
      default:
        return undefined;
    }
  if (kind === "invitation")
    return { to: "/admin/organizations", search: {} } as const;
  if (kind === "invitation_accepted" && details.organization_id)
    return {
      to: "/admin/organizations/$organizationId",
      params: { organizationId: details.organization_id },
      search: { org: details.organization_id },
    } as const;
  if (kind === "deleted")
    return {
      to: "/admin/organizations",
      search: { status: "deleted" },
    } as const;
  return undefined;
}

/** What the button that opens that page says. */
export const notificationActions: Partial<Record<NotificationKind, string>> = {
  dispute_opened: "Ver pagamento",
  dispute_lost: "Ver pagamento",
  seller_disconnected: "Ver vendedores",
  high_refunds: "Ver vendedores",
  webhook_failing: "Ver webhook",
  replace_keys: "Ver chaves",
  deleted: "Ver excluídas",
  invitation: "Ver convite",
  invitation_accepted: "Ver equipe",
};

/** A page of the list after one of them was read, or all. */
export function markRead(
  page: NotificationList,
  read_at: string,
  id?: string,
): NotificationList {
  return {
    ...page,
    unread_count: id ? Math.max(0, page.unread_count - 1) : 0,
    items: page.items.map((item) =>
      item.read_at || (id && item.id !== id) ? item : { ...item, read_at },
    ),
  };
}
