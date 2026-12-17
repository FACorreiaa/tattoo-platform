import { fireEvent, screen } from "@testing-library/react";

/** Sets the native date input labelled `label` to an ISO day (`2027-01-12`), as the browser's picker does. */
function typeDate(label: string, iso: string): void {
  fireEvent.change(screen.getByLabelText(label), { target: { value: iso } });
}

export { typeDate };
