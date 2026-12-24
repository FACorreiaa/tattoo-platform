import type { ReactElement, RefObject } from "react";

import { m } from "@/paraglide/messages.js";

/**
 * A field for programs that fill in every field they find; the API throws away what comes with it filled. People never
 * meet it: it is off the screen, out of the tab order and hidden from screen readers. Nor should a browser or a
 * password manager fill it in for them, or their request would vanish without a word: its name and label are of no
 * contact detail, and each of them is told to leave it alone. It keeps its own value, so nothing the page does shows it.
 */
function Trap({ inputRef }: { inputRef: RefObject<HTMLInputElement | null> }): ReactElement {
  return (
    <div aria-hidden="true" className="sr-only">
      <label>
        {m.book_trap_label()}
        <input
          ref={inputRef}
          type="text"
          name="leave-empty"
          autoComplete="off"
          tabIndex={-1}
          data-1p-ignore=""
          data-bwignore=""
          data-lpignore="true"
          data-form-type="other"
        />
      </label>
    </div>
  );
}

export { Trap };
