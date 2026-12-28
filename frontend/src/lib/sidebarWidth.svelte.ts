const key = "sidebar.width";
/** Leaves room for the buttons next to those of a macOS window, also in the smallest text size. */
export const narrowest = 220;
export const widest = 480;

/** How wide the user has made the sidebar. All windows begin with the width that was chosen last. */
export class SidebarWidth {
  /** In pixels, or undefined for the usual width of the style. */
  value = $state(read());

  change(width: number) {
    this.value = Math.round(Math.max(narrowest, Math.min(width, widest, innerWidth / 2)));
    localStorage.setItem(key, String(this.value));
  }

  /** Goes back to the usual width. */
  reset() {
    this.value = undefined;
    localStorage.removeItem(key);
  }
}

/** Another version of the app may have saved something else. */
function read(): number | undefined {
  const width = Number(localStorage.getItem(key));
  return width >= narrowest && width <= widest ? width : undefined;
}
