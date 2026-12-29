import { cleanup, render, waitFor } from "@solidjs/testing-library";
import {
  createQueryClient,
  type PagedQuery,
  TanStackQueryProvider,
  usePagedQuery,
} from "@trieoh/front-core-solid";
import { createSignal, flush } from "solid-js";
import { afterEach, expect, it, vi } from "vitest";

afterEach(cleanup);

/** Three pages of each list: a1, a2, a3. */
function open() {
  const ask = vi.fn(async (list: string, cursor?: string) => {
    const page = Number(cursor ?? 1);
    return {
      items: [`${list}${page}`],
      next_cursor: page < 3 ? String(page + 1) : null,
    };
  });
  const [list, setList] = createSignal("a");
  let pages!: PagedQuery<string>;
  function List() {
    pages = usePagedQuery((cursor) => {
      const name = list();
      return { queryKey: [name, cursor], queryFn: () => ask(name, cursor) };
    });
    return <p>{pages.items().join()}</p>;
  }
  const { container } = render(() => (
    <TanStackQueryProvider client={createQueryClient()}>
      <List />
    </TanStackQueryProvider>
  ));
  const shows = (text: string) =>
    waitFor(() => {
      expect(container.textContent).toBe(text);
      expect(pages.turning()).toBe(false);
    });
  return { ask, setList, shows, pages };
}

it("goes forward to the last page and back", async () => {
  const { pages, shows, ask } = open();
  await shows("a1");
  pages.previous();
  await shows("a1");
  pages.next();
  await shows("a2");
  pages.next();
  await shows("a3");
  expect(pages.page()).toBe(3);
  expect(pages.hasNext()).toBe(false);
  pages.next();
  pages.goTo(1);
  await shows("a1");
  expect(pages.page()).toBe(1);
  expect(ask).toHaveBeenCalledTimes(3);
});

it("opens one page when next is pressed twice before it arrives", async () => {
  const { pages, shows } = open();
  await shows("a1");
  pages.next();
  flush();
  expect(pages.turning()).toBe(true);
  pages.next();
  await shows("a2");
  expect(pages.page()).toBe(2);
});

it("starts from the first page of each list, also when it returns to one", async () => {
  const { pages, shows, setList } = open();
  await shows("a1");
  pages.next();
  await shows("a2");
  setList("b");
  await shows("b1");
  setList("a");
  await shows("a1");
  expect(pages.page()).toBe(1);
});

it("has the next page ready when it was warmed", async () => {
  const { pages, shows, ask } = open();
  await shows("a1");
  pages.warmNext();
  await waitFor(() => expect(ask).toHaveBeenCalledTimes(2));
  await shows("a1");
  pages.next();
  await shows("a2");
  expect(ask).toHaveBeenCalledTimes(2);
});
