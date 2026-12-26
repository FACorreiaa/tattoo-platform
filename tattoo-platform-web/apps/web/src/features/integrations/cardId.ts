/** The card's place on the settings page: the id of its heading, for a link to it. */
const CARD_ID = "agenda-calendar";

/** A card's heading, wherever in the card this is asked; null when there is no card. The calendar's unless told. */
function cardHeading(id: string = CARD_ID): HTMLElement | null {
  return document.querySelector<HTMLElement>(`#${id}`);
}

export { CARD_ID, cardHeading };
