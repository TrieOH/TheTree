import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@solidjs/testing-library";
import { createSignal } from "solid-js";
import { afterEach, expect, it, vi } from "vitest";
import { SettingToggle } from "@/features/account/ui/SettingToggle";

afterEach(cleanup);

function setup(save: (next: boolean) => void | Promise<void>) {
  const [saved, setSaved] = createSignal(true);
  render(() => (
    <SettingToggle
      icon={<i />}
      title="Public profile"
      description={(on) => (on ? "Anyone can see it." : "It is hidden.")}
      checked={saved()}
      onChange={async (next) => {
        await save(next);
        setSaved(next);
      }}
    />
  ));
  return () =>
    screen.getByRole<HTMLInputElement>("switch", { name: "Public profile" });
}

it("switches from the text of the row and keeps the description in step", async () => {
  const save = vi.fn();
  const toggle = setup(save);

  fireEvent.click(screen.getByText("Public profile"));

  await waitFor(() => expect(toggle().disabled).toBe(false));
  expect(save).toHaveBeenCalledWith(false);
  expect(toggle().checked).toBe(false);
  expect(screen.getByText("It is hidden.")).toBeTruthy();
});

it("goes back and says why when it could not be saved", async () => {
  const toggle = setup(() => Promise.reject({ success: false, code: 503 }));

  fireEvent.click(toggle());

  await waitFor(() =>
    expect(screen.getByRole("status").textContent).toBe(
      "Not saved. The server isn't responding.",
    ),
  );
  expect(toggle().checked).toBe(true);
  expect(toggle().disabled).toBe(false);
  expect(screen.getByText("Anyone can see it.")).toBeTruthy();
});
