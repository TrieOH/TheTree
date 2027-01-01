import { createFileRoute } from "@tanstack/solid-router";
import { authTokenSearchSchema } from "@/features/auth/model/search";
import { ConfirmEmailChange } from "@/features/auth/ui/ConfirmEmailChange";
import { CoinPage } from "@/features/home/CoinPage";

export const Route = createFileRoute("/confirm-email-change")({
  validateSearch: authTokenSearchSchema,
  component: Confirm,
});

function Confirm() {
  const search = Route.useSearch();
  return (
    <CoinPage back>
      <ConfirmEmailChange token={search().token} />
    </CoinPage>
  );
}
