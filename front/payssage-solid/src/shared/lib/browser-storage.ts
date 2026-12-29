/** The browser may not let the page keep anything. It works all the same. */
export function readStored(name: string) {
  try {
    return localStorage.getItem(name);
  } catch {
    return null;
  }
}
/** Without storage, the choice lasts until the page is closed. */
export function store(name: string, value: string) {
  try {
    localStorage.setItem(name, value);
  } catch {
    // Nothing depends on it.
  }
}
