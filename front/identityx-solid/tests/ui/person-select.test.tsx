import { cleanup, fireEvent, render, screen } from "@solidjs/testing-library";
import { afterEach, expect, it, vi } from "vitest";
import { PersonSelect } from "@/features/profiles/ui/PersonSelect";

afterEach(cleanup);

const people = [
  {
    id: "0197a0e2-0000-7000-8000-000000000001",
    name: "ana",
    email: "ana@example.test",
  },
  {
    id: "0197a0e2-0000-7000-8000-000000000002",
    name: "bruno@example.test",
    email: "bruno@example.test",
  },
];

it.each(["@ana", "ana@example", "8000-000000000001"])(
  "finds a person by %s and gives back the id",
  async (query) => {
    const choose = vi.fn();
    render(() => (
      <PersonSelect
        caption="User"
        placeholder="Choose who"
        people={people}
        value=""
        onChange={choose}
        emptyMessage="Nobody"
      />
    ));

    fireEvent.click(screen.getByRole("button", { name: "User" }));
    fireEvent.input(await screen.findByPlaceholderText(/handle, email/), {
      target: { value: query },
    });
    await Promise.resolve();

    // jsdom can't show popovers, so the list counts as hidden here.
    const options = screen.getAllByRole("option", { hidden: true });
    expect(options).toHaveLength(1);
    fireEvent.click(options[0]);
    expect(choose).toHaveBeenCalledWith(people[0].id);
  },
);
