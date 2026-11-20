import type { JSX } from "@solidjs/web";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@solidjs/testing-library";
import { createSignal } from "solid-js";
import { afterEach, expect, it, vi } from "vitest";

const state = vi.hoisted(() => ({
  read: () => ({} as { q?: string; status?: string }),
  write: (_value: unknown) => {},
}));
const editions = Array.from({ length: 15 }, (_, index) => ({
  id: `edition-${index}`, event_id: "casa", name: `Casa ${2010 + index}`, slug: String(2010 + index),
  starts_at: `${2010 + index}-01-01T09:00:00Z`, ends_at: `${2010 + index}-01-03T18:00:00Z`,
  status: "past", is_draft: false, location_name: index === 0 ? "Curitiba" : "Campus",
}));
editions.push({
  id: "edition-current", event_id: "casa", name: "Casa atual", slug: "atual",
  starts_at: new Date(Date.now() - 86_400_000).toISOString(),
  ends_at: new Date(Date.now() + 86_400_000).toISOString(),
  status: "active", is_draft: false, location_name: "Campus",
});
vi.mock("@tanstack/solid-router", async (original) => ({
  ...await original<typeof import("@tanstack/solid-router")>(),
  createFileRoute: () => (options: unknown) => ({ options, useParams: () => () => ({ slug: "casa" }), useSearch: () => state.read, useNavigate: () => (options: { search: unknown }) => state.write(options.search) }),
  Link: (props: { children?: JSX.Element }) => <a href="#edition">{props.children}</a>,
}));
vi.mock("@/features/events/api", () => ({ publicEventBySlugQueryOptions: () => ({ source: "event" }) }));
vi.mock("@/features/editions/api", () => ({ allPublicEditionsQueryOptions: () => ({ source: "editions" }) }));
vi.mock("@trieoh/front-core-solid", async (original) => ({
  ...await original<typeof import("@trieoh/front-core-solid")>(),
  useQuery: (options: () => { source: string }) => () => ({ data: options().source === "event" ? { id: "casa", slug: "casa", full_name: "Casa" } : editions, isLoading: false }),
}));
import { Route } from "@/routes/events/$slug/editions";
const Page = Route.options.component as () => JSX.Element;
afterEach(cleanup);

it("paginates the directory and searches across pages by year or location", async () => {
  const [search, setSearch] = createSignal({});
  state.read = search;
  state.write = (value) => { setSearch(value as never); };
  await (Page as typeof Page & { preload?: () => Promise<void> }).preload?.();
  render(() => <Page />);
  const catalog = within(screen.getByRole("region", { name: "Catálogo de edições" }));
  const featured = screen.getByRole("region", { name: "Edição em destaque" });
  expect(within(featured).getByRole("heading", { name: "Casa atual" })).toBeInTheDocument();
  expect(catalog.queryByRole("heading", { name: "Casa atual" })).not.toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Em andamento" })).not.toBeInTheDocument();
  expect(catalog.getAllByRole("heading", { level: 3 })).toHaveLength(6);
  fireEvent.click(catalog.getByRole("button", { name: "Próxima página" }));
  await waitFor(() => expect(catalog.getByRole("heading", { name: "Casa 2018" })).toBeInTheDocument());
  await fireEvent.input(catalog.getByRole("searchbox"), { target: { value: "Curitiba" } });
  await waitFor(() => expect(catalog.getAllByRole("heading", { level: 3 })).toHaveLength(1));
  expect(catalog.getByRole("heading", { name: "Casa 2010" })).toBeInTheDocument();
  await fireEvent.input(catalog.getByRole("searchbox"), { target: { value: "2012" } });
  await waitFor(() => expect(catalog.getByRole("heading", { name: "Casa 2012" })).toBeInTheDocument());
  fireEvent.click(screen.getByRole("button", { name: "Próximas" }));
  await waitFor(() => expect(catalog.getByText("Nenhuma edição encontrada")).toBeInTheDocument());
  expect(screen.getByRole("region", { name: "Edição em destaque" })).toBe(featured);
  expect(within(featured).getByRole("heading", { name: "Casa atual" })).toBeInTheDocument();
  fireEvent.click(catalog.getByRole("button", { name: "Limpar filtros" }));
  await waitFor(() => expect(catalog.getAllByRole("heading", { level: 3 })).toHaveLength(6));
});
