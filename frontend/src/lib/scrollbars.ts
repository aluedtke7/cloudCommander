/**
 * Makes scroll bars narrow if they are always visible. Where the system only
 * shows them while scrolling, they stay as they are: a style of our own would
 * make them permanent.
 */
export function narrowScrollbars() {
  const probe = document.createElement("div");
  probe.style.cssText = "position: absolute; visibility: hidden; width: 100px; height: 100px; overflow: scroll";
  document.body.append(probe);
  const permanent = probe.offsetWidth > probe.clientWidth;
  probe.remove();
  document.documentElement.classList.toggle("narrow-scrollbars", permanent);
}
