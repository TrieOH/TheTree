import { cleanup, fireEvent, render } from "@solidjs/testing-library";
import { Avatar } from "@trieoh/ui-solid";
import { flush } from "solid-js";
import { afterEach, expect, it, vi } from "vitest";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const parts = (container: HTMLElement) => ({
  initials: container.querySelector("span > span"),
  picture: container.querySelector("img"),
});

it("keeps the initials until the picture is there, never an empty circle", () => {
  const { container } = render(() => <Avatar name="Ana Beatriz" src="/a.png" />);
  const { initials, picture } = parts(container);
  expect(initials?.textContent).toBe("AB");
  expect(initials?.className).not.toContain("opacity-0");
  expect(picture?.className).toContain("opacity-0");

  fireEvent.load(picture!);
  flush();
  expect(parts(container).picture).toBe(picture);
  expect(picture?.className).not.toContain("opacity-0");
  expect(initials?.className).toContain("opacity-0");
});

it("draws a picture that was already downloaded at once, with no fade", () => {
  vi.spyOn(HTMLImageElement.prototype, "complete", "get").mockReturnValue(true);
  vi.spyOn(HTMLImageElement.prototype, "naturalWidth", "get").mockReturnValue(64);
  const { container } = render(() => <Avatar name="Ana Beatriz" src="/a.png" />);
  flush();
  const { initials, picture } = parts(container);
  expect(initials).toBeNull();
  expect(picture?.className).not.toMatch(/opacity-0|transition/);
});

it("goes back to the initials when the picture does not load", () => {
  const { container } = render(() => <Avatar name="Ana Beatriz" src="/a.png" />);
  fireEvent.error(parts(container).picture!);
  flush();
  expect(parts(container).picture).toBeNull();
  expect(parts(container).initials?.textContent).toBe("AB");
});
