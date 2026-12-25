/** The card's place on the settings page: the id of its heading, for a link to it. */
const CARD_ID = "agenda-calendar";

/** The card's heading, wherever in the card this is asked; null when there is no card. */
function cardHeading(): HTMLElement | null {
  return document.querySelector<HTMLElement>(`#${CARD_ID}`);
}

export { CARD_ID, cardHeading };
