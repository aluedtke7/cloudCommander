import type { Attachment } from "svelte/attachments";

/** Calls something once, when an element first gets on the screen. Until then, it need not ask AWS for its numbers. */
export function onceVisible(run: () => void): Attachment<HTMLElement> {
  return (element) => {
    const observer = new IntersectionObserver((entries) => {
      if (!entries.some((e) => e.isIntersecting)) return;
      observer.disconnect();
      run();
    });
    observer.observe(element);
    return () => observer.disconnect();
  };
}
