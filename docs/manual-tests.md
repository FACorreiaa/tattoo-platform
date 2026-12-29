# Trying the app by hand

What to set up, press and look for when testing the live app. Add a section when a feature needs
more than opening a page. The automated journeys are in `tattoo-platform-web/apps/web/e2e/`.

A live studio's page is public: whatever a test opens there, visitors see. Use a studio of the team's
own when you can, and undo the test afterwards (last section).

## Booking a guest artist

**State on 2026-12-29, `loulopesbeta`:** online booking is off, with no services and no artist who can
be booked. So nothing about guests shows there yet.

You need two email addresses: the owner's, and one for the guest that does not belong to the studio's
team. A third, or a phone number, plays the client.

### Set it up, as the owner

1. **A service.** `/app/services`, "Adicionar serviço". Fill it in, tick "Pode ser marcado online", save.
2. **Online booking.** `/app/agenda/settings`, "Marcação online": tick "Abrir a marcação online", then
   "Guardar marcação online". Note the notice ("Antecedência mínima, em horas") and how many days
   ahead it opens ("Até quantos dias à frente"): the guest's days must fall between the two. While
   something is missing, the card lists it.
3. **The invitation.** `/app/guests`, "Convidar um artista". Start it in a few days, past the notice.
   **Tick "Anunciar na página do estúdio":** it cannot be ticked later. For a visit already invited
   without it, cancel that one and invite again.
4. **The guest's hours.** On the same screen, "Horário" beside the guest opens their hours. Set at least
   one weekday that falls within the visit, check "Nome público", tick "Aceita marcações online", save.

### Accept, as the guest

5. Open the link in the invitation email in another browser or a private window, and press "Aceitar".
   Only the guest can do this. Until they do, the visit is not on the studio's page.

### Try it

| As | Do | Expect |
|---|---|---|
| Visitor | Open `/{slug}` | The guest and their dates, with "Marcar" |
| Visitor | "Marcar", then the service | The guest is chosen already, and only days of the visit have times |
| Visitor | "Enviar pedido" | A private link on the screen, and an email if you typed an address |
| Owner | Look at the mail | A mail about the request. The guest gets none: they see it in the app |
| Guest | `/app/agenda` | The request, with "Confirmar" and "Recusar" |
| Guest | "Confirmar" | A confirmed session. The client gets a mail, if they left an address |
| Guest | Look at another artist's session | Its time and the artist's name, never the client |
| Visitor | Ask the guest for a quote on `/{slug}/intake` | The request is in the guest's "Pedidos" |

### When it does not show

- **The guest is not on the page:** the invitation is not accepted, or the visit is not announced.
- **"Pedir orçamento" instead of "Marcar":** online booking is off, the guest has no hours on a day of
  the visit, "Aceita marcações online" is off, or every day is inside the notice or past how far ahead
  booking opens.
- **"Marcar" with no times on the first day:** their hours that day are inside the notice (known).
- **The guest cannot open the console:** access opens 14 days before the visit and closes 7 days after
  it, unless the owner changed that at the end of `/app/guests`.

### Put it back

1. Cancel the test sessions on `/app/agenda` first. Cancelling a visit cancels none of its sessions.
2. Cancel the visit on `/app/guests`. The guest loses access at once, and it cannot be undone.
3. Turn "Abrir a marcação online" off, and archive the service, if the studio is not ready to use them.
4. Erase the test client, on their page (the owner alone).
