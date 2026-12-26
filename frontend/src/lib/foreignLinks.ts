/**
 * Keeps the window on the pages of the app. A web view may otherwise open a link
 * that the user drops on it. Text can still be dropped into an input.
 */
export function refuseDroppedLinks(target: Pick<EventTarget, "addEventListener"> = window) {
  for (const type of ["dragover", "drop"]) {
    target.addEventListener(type, (event) => {
      if (!takesText(event.target)) event.preventDefault();
    });
  }
}

function takesText(target: EventTarget | null): boolean {
  return target instanceof HTMLInputElement || target instanceof HTMLTextAreaElement;
}
