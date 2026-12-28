package main

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"tt-platform-api/internal/db/sqlc"
	"tt-platform-api/internal/features/clients"
	"tt-platform-api/internal/platform/rls"
)

// seedClient is one invented client. Every name, address, handle and number is made up;
// emails use the reserved example.test domain, phones the UK drama range
// +447700900000-999 (never allocated to real subscribers) and handles the tp.demo. prefix.
type seedClient struct {
	Name, Email, Phone, Instagram string
}

// demoClients is the demo studio's client list: a fixed literal, so every run (and the
// web end-to-end tests) sees the same 24 people. Mostly Portuguese, some Spanish and
// Brazilian, a couple English.
var demoClients = []seedClient{
	{"Ana Ferreira", "ana.ferreira@example.test", "+447700900101", "tp.demo.ana.tattoo.fan"},
	{"Beatriz Santos", "beatriz.santos@example.test", "+447700900102", "tp.demo.bia.ink.pt"},
	{"Carlos Oliveira", "carlos.oliveira@example.test", "+447700900103", "tp.demo.carlos.blackwork"},
	{"Diogo Martins", "diogo.martins@example.test", "+447700900104", "tp.demo.diogo.m.ink"},
	{"Inês Rodrigues", "ines.rodrigues@example.test", "+447700900105", "tp.demo.ines.linework"},
	{"João Pereira", "joao.pereira@example.test", "+447700900106", "tp.demo.joao.p.tattoos"},
	{"Marta Costa", "marta.costa@example.test", "+447700900107", "tp.demo.marta.fineline"},
	{"Miguel Sousa", "miguel.sousa@example.test", "+447700900108", "tp.demo.miguel.sousa.ink"},
	{"Sofia Almeida", "sofia.almeida@example.test", "+447700900109", "tp.demo.sofia.flash.lover"},
	{"Tiago Carvalho", "tiago.carvalho@example.test", "+447700900110", "tp.demo.tiago.carv.ink"},
	{"Rita Gomes", "rita.gomes@example.test", "+447700900111", "tp.demo.rita.botanical"},
	{"Pedro Ribeiro", "pedro.ribeiro@example.test", "+447700900112", "tp.demo.pedro.old.school"},
	{"Catarina Lopes", "catarina.lopes@example.test", "+447700900113", "tp.demo.cat.lopes.tattoo"},
	{"Rui Teixeira", "rui.teixeira@example.test", "+447700900114", "tp.demo.rui.t.ink"},
	{"Joana Monteiro", "joana.monteiro@example.test", "+447700900115", "tp.demo.joana.dotwork"},
	{"Francisco Moreira", "francisco.moreira@example.test", "+447700900116", "tp.demo.chico.moreira.ink"},
	{"Lucía Fernández", "lucia.fernandez@example.test", "+447700900117", "tp.demo.lucia.tinta"},
	{"Javier Ortega", "javier.ortega@example.test", "+447700900118", "tp.demo.javi.ortega.ink"},
	{"Carmen Navarro", "carmen.navarro@example.test", "+447700900119", "tp.demo.carmen.realismo"},
	{"Gabriela Nascimento", "gabriela.nascimento@example.test", "+447700900120", "tp.demo.gabi.nasc.tattoo"},
	{"Rafael Cardoso", "rafael.cardoso@example.test", "+447700900121", "tp.demo.rafa.cardoso.ink"},
	{"Larissa Barbosa", "larissa.barbosa@example.test", "+447700900122", "tp.demo.lari.barbosa.arte"},
	{"Emily Carter", "emily.carter@example.test", "+447700900123", "tp.demo.emily.carter.ink"},
	{"Oliver Bennett", "oliver.bennett@example.test", "+447700900124", "tp.demo.oli.bennett.tattoo"},
}

// reminded is the demo studio's one client without an email, whom staff remind by hand. Not one
// of demoClients, which are told apart by their emails.
var reminded = seedClient{Name: "Vasco Antunes", Phone: "+447700900125", Instagram: "tp.demo.vasco.antunes"}

// seedReminded makes sure the demo studio has reminded. An upsert by email would add another on
// every run, so it is found as the client of a session is: by phone.
func seedReminded(ctx context.Context, runner *rls.Runner, demoID uuid.UUID) error {
	err := runner.WithTenant(ctx, rls.System(demoID), func(q *sqlc.Queries) error {
		_, err := remindedID(ctx, q, demoID)
		return err
	})
	if err != nil {
		return fmt.Errorf("client %s: %w", reminded.Name, err)
	}
	return nil
}

func remindedID(ctx context.Context, q *sqlc.Queries, demoID uuid.UUID) (uuid.UUID, error) {
	id, _, err := clients.MatchOrCreateIn(ctx, q, demoID, clients.Contact{
		Name: reminded.Name, Phone: reminded.Phone, Instagram: reminded.Instagram,
	})
	return id, err
}
