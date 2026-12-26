import { Loading } from "solid-js";
import type { JSX } from "@solidjs/web";
import { cleanup, fireEvent, render, screen } from "@solidjs/testing-library";
import { QueryClient, TanStackQueryProvider } from "@trieoh/front-core-solid";
import { afterEach, expect, it, vi } from "vitest";
import { programKeys } from "@/features/programs/api/query-keys";
import { Route } from "@/routes/admin/events/$eventId_.editions.$editionId/programs/$programId.occurrences/index";

vi.mock("@tanstack/solid-router", async (original) => ({
  ...await original<typeof import("@tanstack/solid-router")>(),
  createFileRoute: () => (options: unknown) => ({
    options,
    useParams: () => () => ({ eventId: "event", editionId: "ed", programId: "p" }),
  }),
  useNavigate: () => vi.fn(),
}));

afterEach(cleanup);

it("opens the first occurrence form from the empty schedule", async () => {
  const client = new QueryClient({ defaultOptions: { queries: { staleTime: Infinity } } });
  client.setQueryData(programKeys.byEdition("ed"), [{ id: "p", name: "Palestra", kind: "activity" }]);
  client.setQueryData(programKeys.occurrences("ed"), []);
  const Page = Route.options.component as () => JSX.Element;
  render(() => <TanStackQueryProvider client={client}><Loading><Page /></Loading></TanStackQueryProvider>);

  await fireEvent.click(await screen.findByRole("button", { name: "Nova ocorrência" }));
  expect(await screen.findByText("Novo Horário")).toBeInTheDocument();
  expect(screen.getByRole("button", { name: "Adicionar" })).toBeInTheDocument();
});
