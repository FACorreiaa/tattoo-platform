/** Puts `text` on the clipboard. False where the browser has none or refuses: offer the text to copy by hand. */
async function copyText(text: string): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    return false;
  }
}

export { copyText };
