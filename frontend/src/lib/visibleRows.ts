import type { Attachment } from "svelte/attachments";
import type { RowDetails } from "./rowDetails.svelte";

/** Tells what the details of a list are needed for, while the user scrolls. */
export class VisibleRows<Row> {
  #observer: IntersectionObserver | undefined;
  #rows = new WeakMap<Element, Row>();

  constructor(readonly details: Pick<RowDetails<Row, unknown>, "show" | "hide">) {}

  /** Watches the element that shows a row. It must be in an element with the class scroll. */
  watch = (row: Row): Attachment<HTMLElement> => (element) => {
    this.#observer ??= new IntersectionObserver(
      (entries) => {
        for (const e of entries) this.details[e.isIntersecting ? "show" : "hide"](this.#rows.get(e.target)!);
      },
      { root: element.closest(".scroll"), rootMargin: "120px" },
    );
    this.#rows.set(element, row);
    this.#observer.observe(element);
    return () => {
      this.#observer?.unobserve(element);
      this.details.hide(row);
    };
  };

  stop() {
    this.#observer?.disconnect();
  }
}
