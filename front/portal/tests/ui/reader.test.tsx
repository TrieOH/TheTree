import { render } from "@solidjs/testing-library";
import { flush } from "solid-js";
import { afterEach, describe, expect, it, vi } from "vitest";
import { createReader } from "@/shared/charts/reader";

// jsdom has no layout, so the test says what is under the finger.
let under: Element | null = null;
document.elementFromPoint = () => under;
afterEach(() => (under = null));

function setup(tapFirst = false) {
  const opened = vi.fn();
  const view = render(() => {
    const reader = createReader("test");
    return (
      <div>
        <output>{reader.part() ?? "nothing"}</output>
        <div ref={reader.ref} data-testid="chart">
          <button type="button" data-part="a" data-tap-first={tapFirst ? "" : undefined} onClick={opened} />
          <button type="button" data-part="b" data-tap-first={tapFirst ? "" : undefined} onClick={opened} />
        </div>
        <button type="button" data-testid="outside" />
      </div>
    );
  });
  const [a, b] = view.container.querySelectorAll("[data-part]");
  const send = (type: string, target: Element, pointerType: string) => {
    const event = new MouseEvent(type, { bubbles: type !== "pointerleave", cancelable: true });
    Object.defineProperty(event, "pointerType", { value: pointerType });
    target.dispatchEvent(event);
    flush();
  };
  const click = (target: Element) => {
    target.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true }));
    flush();
  };
  /** A finger landing on `from` and lifting from `to`. */
  const touch = (from: Element, to = from) => {
    under = from;
    send("pointerover", from, "touch");
    send("pointerdown", from, "touch");
    under = to;
    // Every move goes to where the finger landed, as in a browser.
    if (to !== from) send("pointermove", from, "touch");
    send("pointerup", from, "touch");
    send("pointerleave", chart, "touch");
    if (to === from) click(from);
  };
  const chart = view.getByTestId("chart");
  return { a, b, chart, opened, send, click, touch, outside: view.getByTestId("outside"), read: () => view.container.querySelector("output")!.textContent };
}

describe("createReader", () => {
  it("keeps what a finger read after it lifts", () => {
    const { a, touch, read } = setup();
    touch(a);
    expect(read()).toBe("a");
  });

  it("follows a finger that slides, though its events go to where it landed", () => {
    const { a, b, touch, read } = setup();
    touch(a, b);
    expect(read()).toBe("b");
  });

  it("goes back to what it was when the finger was only scrolling the page", () => {
    const { a, b, chart, send, touch, read } = setup();
    touch(a);
    under = b;
    send("pointerdown", b, "touch");
    expect(read()).toBe("b");
    send("pointercancel", chart, "touch");
    expect(read()).toBe("a");
  });

  it("lets go when something else is tapped", () => {
    const { a, touch, click, outside, read } = setup();
    touch(a);
    click(outside);
    expect(read()).toBe("nothing");
  });

  it("stays while another chart is read, unless it covers the page", () => {
    const parts: Record<string, () => string | null> = {};
    const chart = (name: string, alone = false) => {
      const reader = createReader(name, { alone });
      parts[name] = reader.part;
      return (
        <div ref={reader.ref}>
          <i data-part={name} data-testid={name} />
        </div>
      );
    };
    const view = render(() => (
      <>
        {chart("graph")}
        {chart("board", true)}
        {chart("other")}
      </>
    ));
    for (const name of ["graph", "board", "other"]) {
      const target = view.getByTestId(name);
      under = target;
      const down = new MouseEvent("pointerdown", { bubbles: true });
      Object.defineProperty(down, "pointerType", { value: "touch" });
      target.dispatchEvent(down);
      target.dispatchEvent(new MouseEvent("click", { bubbles: true }));
      flush();
    }
    expect([parts.graph(), parts.board(), parts.other()]).toEqual(["graph", null, "other"]);
  });

  it("reads on the first tap and opens on the second", () => {
    const { a, b, touch, opened } = setup(true);
    touch(a);
    expect(opened).not.toHaveBeenCalled();
    touch(b);
    expect(opened).not.toHaveBeenCalled();
    touch(b);
    expect(opened).toHaveBeenCalledOnce();
  });

  it("with a mouse, reads what it's over, opens at once, and forgets on leaving", () => {
    const { a, chart, send, click, opened, read } = setup(true);
    send("pointerover", a, "mouse");
    expect(read()).toBe("a");
    send("pointerdown", a, "mouse");
    click(a);
    expect(opened).toHaveBeenCalledOnce();
    send("pointerleave", chart, "mouse");
    expect(read()).toBe("nothing");
  });
});
