package main

// seedClient is one invented client. Every name, address, handle and number is made up;
// emails use the reserved example.test domain.
type seedClient struct {
	Name, Email, Phone, Instagram string
}

// demoClients is the demo studio's client list: a fixed literal, so every run (and the
// web end-to-end tests) sees the same 24 people. Mostly Portuguese, some Spanish and
// Brazilian, a couple English.
var demoClients = []seedClient{
	{"Ana Ferreira", "ana.ferreira@example.test", "+351912000101", "@ana.tattoo.fan"},
	{"Beatriz Santos", "beatriz.santos@example.test", "+351912000102", "@bia.ink.pt"},
	{"Carlos Oliveira", "carlos.oliveira@example.test", "+351912000103", "@carlos.blackwork"},
	{"Diogo Martins", "diogo.martins@example.test", "+351912000104", "@diogo.m.ink"},
	{"Inês Rodrigues", "ines.rodrigues@example.test", "+351912000105", "@ines.linework"},
	{"João Pereira", "joao.pereira@example.test", "+351912000106", "@joao.p.tattoos"},
	{"Marta Costa", "marta.costa@example.test", "+351912000107", "@marta.fineline"},
	{"Miguel Sousa", "miguel.sousa@example.test", "+351912000108", "@miguel.sousa.ink"},
	{"Sofia Almeida", "sofia.almeida@example.test", "+351912000109", "@sofia.flash.lover"},
	{"Tiago Carvalho", "tiago.carvalho@example.test", "+351912000110", "@tiago.carv.ink"},
	{"Rita Gomes", "rita.gomes@example.test", "+351912000111", "@rita.botanical"},
	{"Pedro Ribeiro", "pedro.ribeiro@example.test", "+351912000112", "@pedro.old.school"},
	{"Catarina Lopes", "catarina.lopes@example.test", "+351912000113", "@cat.lopes.tattoo"},
	{"Rui Teixeira", "rui.teixeira@example.test", "+351912000114", "@rui.t.ink"},
	{"Joana Monteiro", "joana.monteiro@example.test", "+351912000115", "@joana.dotwork"},
	{"Francisco Moreira", "francisco.moreira@example.test", "+351912000116", "@chico.moreira.ink"},
	{"Lucía Fernández", "lucia.fernandez@example.test", "+34600000117", "@lucia.tinta"},
	{"Javier Ortega", "javier.ortega@example.test", "+34600000118", "@javi.ortega.ink"},
	{"Carmen Navarro", "carmen.navarro@example.test", "+34600000119", "@carmen.realismo"},
	{"Gabriela Nascimento", "gabriela.nascimento@example.test", "+5511912000120", "@gabi.nasc.tattoo"},
	{"Rafael Cardoso", "rafael.cardoso@example.test", "+5521912000121", "@rafa.cardoso.ink"},
	{"Larissa Barbosa", "larissa.barbosa@example.test", "+5511912000122", "@lari.barbosa.arte"},
	{"Emily Carter", "emily.carter@example.test", "+447700900123", "@emily.carter.ink"},
	{"Oliver Bennett", "oliver.bennett@example.test", "+447700900124", "@oli.bennett.tattoo"},
}
