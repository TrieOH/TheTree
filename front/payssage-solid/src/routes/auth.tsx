import { createFileRoute, Outlet } from "@tanstack/solid-router";
import { AuthUIProvider } from "@trieoh/identityx-sdk-ts-solid";
import { CoinPage } from "@/features/home/CoinPage";

export const Route = createFileRoute("/auth")({
  component: () => (
    <CoinPage back>
      <AuthUIProvider compact locale="pt-BR">
        <Outlet />
      </AuthUIProvider>
    </CoinPage>
  ),
});
