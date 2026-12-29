import { createFileRoute } from "@tanstack/solid-router";
import { WalletDirectory } from "@/features/wallets/ui/WalletDirectory";

export const Route = createFileRoute("/admin/wallets")({
  component: WalletDirectory,
});
