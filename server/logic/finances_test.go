package logic

import (
	"reflect"
	"testing"
	"time"

	cps "registro/sql/camps"
	ds "registro/sql/dossiers"
	fs "registro/sql/files"
	pr "registro/sql/personnes"
	sh "registro/sql/shared"
	tu "registro/utils/testutils"
)

var (
	eur = ds.NewEuros
	chf = ds.NewFrancsuisses
)

func TestLoadDossiersFinancesAidesFiles(t *testing.T) {
	db := tu.NewTestDB(t, "../migrations/create_1_tables.sql",
		"../migrations/create_2_json_funcs.sql", "../migrations/create_3_constraints.sql",
		"../migrations/init.sql")
	defer db.Remove()

	pe, err := pr.Personne{}.Insert(db)
	tu.AssertNoErr(t, err)
	pe2, err := pr.Personne{}.Insert(db)
	tu.AssertNoErr(t, err)
	taux, err := ds.Taux{Euros: 1000}.Insert(db)
	tu.AssertNoErr(t, err)
	dossier, err := ds.Dossier{IdResponsable: pe.Id, IdTaux: taux.Id}.Insert(db)
	tu.AssertNoErr(t, err)
	camp, err := cps.Camp{IdTaux: taux.Id}.Insert(db)
	tu.AssertNoErr(t, err)
	part, err := cps.Participant{IdCamp: camp.Id, IdPersonne: pe.Id, IdDossier: dossier.Id, IdTaux: taux.Id}.Insert(db)
	tu.AssertNoErr(t, err)
	part2, err := cps.Participant{IdCamp: camp.Id, IdPersonne: pe2.Id, IdDossier: dossier.Id, IdTaux: taux.Id}.Insert(db)
	tu.AssertNoErr(t, err)
	structure, err := cps.Structureaide{}.Insert(db)
	tu.AssertNoErr(t, err)
	aide, err := cps.Aide{IdParticipant: part.Id, IdStructureaide: structure.Id}.Insert(db)
	tu.AssertNoErr(t, err)

	pending, err := fs.File{}.Insert(db)
	tu.AssertNoErr(t, err)
	err = (fs.FileAide{IdFile: pending.Id, IdParticipant: part2.Id}).Insert(db)
	tu.AssertNoErr(t, err)
	attached, err := fs.File{}.Insert(db)
	tu.AssertNoErr(t, err)
	err = (fs.FileAide{IdFile: attached.Id, IdParticipant: part.Id, IdAide: aide.Id.Opt()}).Insert(db)
	tu.AssertNoErr(t, err)

	ld, err := LoadDossiersFinances(db, dossier.Id)
	tu.AssertNoErr(t, err)
	df := ld.For(dossier.Id)
	tu.Assert(t, df.aidesFiles[aide.Id].Id == attached.Id)
	tu.Assert(t, df.aidesFilesAttente[part2.Id].Id == pending.Id)
}

func TestDossierFinance_Bilan(t *testing.T) {
	taux := ds.Taux{Euros: 1000, FrancsSuisse: 2000}
	camps := cps.Camps{
		1: cps.Camp{Prix: eur(200), Duree: 10},
		2: cps.Camp{Prix: chf(150)},
	}
	df := DossierFinance{
		Dossier: Dossier{camps: camps}, Taux: taux,
		paiements: ds.Paiements{
			1: ds.Paiement{IsRemboursement: true, Montant: eur(100)},
			2: ds.Paiement{IsRemboursement: false, Montant: eur(200)},
			3: ds.Paiement{IsRemboursement: false, Montant: chf(300)},
		},
	}

	// simple
	df.Participants = cps.Participants{
		1: cps.Participant{Id: 1, IdCamp: 1, Statut: cps.Inscrit},
		2: cps.Participant{Id: 2, IdCamp: 2, Statut: cps.Inscrit},
		3: cps.Participant{Id: 3, IdCamp: 2, Statut: cps.Inscrit},
		4: cps.Participant{Id: 4, IdCamp: 2, Statut: cps.AStatuer},
	}
	bilan := df.Bilan()
	tu.Assert(t, reflect.DeepEqual(bilan, BilanFinances{
		map[cps.IdParticipant]BilanParticipant{
			1: {eur(200), eur(200), "", cps.Remises{}, AideResolved{}},
			2: {chf(150), chf(150), "", cps.Remises{}, AideResolved{}},
			3: {chf(150), chf(150), "", cps.Remises{}, AideResolved{}},
		},
		40000, 15000, 35000, 0, 0, ds.FrancsSuisse,
	}))
	tu.Assert(t, bilan.Inscrits[1].ResolvedRemises(taux) == chf(0))

	// avec aides
	df.Participants = cps.Participants{
		1: cps.Participant{Id: 1, IdCamp: 1, Statut: cps.Inscrit},
		2: cps.Participant{Id: 2, IdCamp: 2, Statut: cps.Inscrit},
		3: cps.Participant{Id: 3, IdCamp: 2, Statut: cps.Inscrit},
		4: cps.Participant{Id: 4, IdCamp: 2, Statut: cps.AStatuer},
	}
	df.aides = map[cps.IdParticipant]cps.Aide{
		1: {Valeur: eur(20)},
	}
	bilan = df.Bilan()
	tu.Assert(t, reflect.DeepEqual(bilan, BilanFinances{
		map[cps.IdParticipant]BilanParticipant{
			1: {eur(200), eur(200), "", cps.Remises{}, AideResolved{Valid: true, Montant: eur(20)}},
			2: {chf(150), chf(150), "", cps.Remises{}, AideResolved{}},
			3: {chf(150), chf(150), "", cps.Remises{}, AideResolved{}},
		},
		40000 - 1000, 15000, 35000, 0, 1000, ds.FrancsSuisse,
	}))
	tu.Assert(t, bilan.Inscrits[1].ResolvedRemises(taux) == chf(0))

	// avec remises
	df.Participants = cps.Participants{
		1: cps.Participant{Id: 1, IdCamp: 1, Statut: cps.Inscrit, Remises: cps.Remises{
			Speciale:  eur(10),
			Equipiers: 10,
			Famille:   5,
		}},
		2: cps.Participant{Id: 2, IdCamp: 2, Statut: cps.Inscrit},
		3: cps.Participant{Id: 3, IdCamp: 2, Statut: cps.Inscrit},
		4: cps.Participant{Id: 4, IdCamp: 2, Statut: cps.AStatuer},
	}
	df.aides = nil
	bilan = df.Bilan()
	tu.Assert(t, reflect.DeepEqual(bilan, BilanFinances{
		map[cps.IdParticipant]BilanParticipant{
			1: {eur(200), eur(200), "", cps.Remises{
				Speciale:  eur(10),
				Equipiers: 10,
				Famille:   5,
			}, AideResolved{}},
			2: {chf(150), chf(150), "", cps.Remises{}, AideResolved{}},
			3: {chf(150), chf(150), "", cps.Remises{}, AideResolved{}},
		},
		40000 - 500 - 1500, 15000, 35000, 0, 0, ds.FrancsSuisse,
	}))
	tu.Assert(t, bilan.Inscrits[1].ResolvedRemises(taux) == chf(20))

	// avec remises et aides
	df.Participants = cps.Participants{
		1: cps.Participant{Id: 1, IdCamp: 1, Statut: cps.Inscrit, Remises: cps.Remises{
			Speciale:  eur(10),
			Equipiers: 5,
			Famille:   5,
		}},
	}
	df.aides = map[cps.IdParticipant]cps.Aide{
		1: {Valeur: eur(20)},
	}
	bilan = df.Bilan()
	tu.Assert(t, reflect.DeepEqual(df.Bilan(), BilanFinances{
		map[cps.IdParticipant]BilanParticipant{
			1: {eur(200), eur(200), "", cps.Remises{
				Speciale:  eur(10),
				Equipiers: 5,
				Famille:   5,
			}, AideResolved{Valid: true, Montant: eur(20)}},
		},
		10000 - 1000 - 500 - 900, 0, 35000, 0, 1000, ds.FrancsSuisse,
	}))
	tu.Assert(t, bilan.Inscrits[1].ResolvedRemises(taux) == chf(14))

	// avec fond soutien
	df = DossierFinance{
		Dossier: Dossier{camps: camps}, Taux: taux,
		paiements: ds.Paiements{
			1: ds.Paiement{IsRemboursement: true, Montant: eur(100), Payeur: ds.PayeurFondSoutien},
			2: ds.Paiement{IsRemboursement: false, Montant: eur(200), Payeur: ds.PayeurFondSoutien},
			3: ds.Paiement{IsRemboursement: false, Montant: chf(300)},
		},
	}
	df.Participants = cps.Participants{
		1: cps.Participant{Id: 1, IdCamp: 1, Statut: cps.Inscrit},
	}
	tu.Assert(t, reflect.DeepEqual(df.Bilan(), BilanFinances{
		map[cps.IdParticipant]BilanParticipant{
			1: {eur(200), eur(200), "", cps.Remises{}, AideResolved{}},
		},
		10000, 0, 35000, 5000, 0, ds.FrancsSuisse,
	}))
}

func TestDossierFinance_Acompte(t *testing.T) {
	taux := ds.Taux{Euros: 1000, FrancsSuisse: 2000}
	camps := cps.Camps{
		1: cps.Camp{Prix: eur(200), Duree: 10, DemandeAcompte: true},
		2: cps.Camp{Prix: chf(150)},
	}
	df := DossierFinance{
		Dossier: Dossier{
			camps: camps,
			Participants: cps.Participants{
				1: {Id: 1, IdCamp: 1, Statut: cps.Inscrit},
				2: {Id: 2, IdCamp: 2, Statut: cps.Inscrit},
			},
		},
		Taux: taux,
	}

	// 10 % du prix du séjour avec acompte, converti dans la devise du bilan
	ac := df.acompte(df.Bilan(), 10)
	tu.Assert(t, ac.Requis)
	tu.Assert(t, ac.Du == taux.Convertible(eur(20)).Convert(df.Bilan().currency))
	tu.Assert(t, ac.Restant == ac.Du)
	tu.Assert(t, df.PaiementMode(10, false) == PaiementAcompte)

	// une fois l'acompte réglé, le solde complet est demandé
	df.paiements = ds.Paiements{1: {Montant: ac.Du}}
	tu.Assert(t, df.acompte(df.Bilan(), 10).Restant == ds.Montant{Currency: ac.Du.Currency})
	tu.Assert(t, df.PaiementMode(10, false) == PaiementTotal)

	// tant qu'une participation est à statuer, aucun paiement
	df.Participants[2] = cps.Participant{Id: 2, IdCamp: 2, Statut: cps.AStatuer}
	tu.Assert(t, df.PaiementMode(10, false) == PaiementDesactive)

	// sans camp demandant un acompte, le paiement total est requis
	df.Participants[2] = cps.Participant{Id: 2, IdCamp: 2, Statut: cps.Inscrit}
	camps[1] = cps.Camp{Prix: eur(200), Duree: 10}
	tu.Assert(t, !df.acompte(df.Bilan(), 10).Requis)
	tu.Assert(t, df.PaiementMode(10, false) == PaiementTotal)
}

func TestDossierFinance_PaiementAttenteJustificatif(t *testing.T) {
	df := DossierFinance{
		Dossier: Dossier{
			camps: cps.Camps{
				1: cps.Camp{Prix: eur(200), Duree: 10, DemandeAcompte: true},
			},
			Participants: cps.Participants{
				1: cps.Participant{Id: 1, IdCamp: 1, Statut: cps.Inscrit},
			},
		},
		Taux:              ds.Taux{Euros: 1000},
		aidesFilesAttente: map[cps.IdParticipant]fs.File{1: {Id: 42}},
	}

	tu.Assert(t, df.PaiementMode(10, false) == PaiementDesactive)

	df.aidesFilesAttente = nil
	tu.Assert(t, df.PaiementMode(10, false) == PaiementAcompte)
}

func TestDossierFinance_RequireDemandePaiement(t *testing.T) {
	taux := ds.Taux{Euros: 1000, FrancsSuisse: 2000}
	camps := cps.Camps{
		1: cps.Camp{Prix: eur(200), Duree: 10, DemandeAcompte: true},
		2: cps.Camp{Prix: chf(150)},
	}
	df := DossierFinance{
		Dossier: Dossier{
			camps: camps,
			Participants: cps.Participants{
				1: {Id: 1, IdCamp: 1, Statut: cps.Inscrit},
				2: {Id: 2, IdCamp: 2, Statut: cps.Inscrit},
			},
		},
		Taux: taux,
	}

	// sans demande de paiement, seul l'acompte est demandé
	tu.Assert(t, df.PaiementMode(10, true) == PaiementAcompte)

	// une fois l'acompte réglé, le solde reste bloqué
	ac := df.acompte(df.Bilan(), 10)
	df.paiements = ds.Paiements{1: {Montant: ac.Du}}
	tu.Assert(t, df.PaiementMode(10, true) == PaiementDesactive)

	// sans acompte à régler, aucun paiement n'est affiché
	delete(camps, 1)
	delete(df.Participants, 1)
	df.paiements = nil
	tu.Assert(t, df.PaiementMode(10, true) == PaiementDesactive)
	tu.Assert(t, df.PaiementMode(10, false) == PaiementTotal)

	// l'envoi de la demande de paiement débloque le solde
	df.Events = Events{{Id: 1, Content: DemandePaiementEvt{}}}
	tu.Assert(t, df.PaiementMode(10, true) == PaiementTotal)
}

func TestDossierFinance_MontantsPayesParDevise(t *testing.T) {
	df := DossierFinance{paiements: ds.Paiements{
		1: {Montant: eur(100)},
		2: {Montant: chf(80), Payeur: ds.PayeurFondSoutien},
		3: {Montant: eur(25), IsRemboursement: true},
		4: {Montant: chf(10), IsRemboursement: true},
	}}

	got := df.MontantsPayesParDevise()
	tu.Assert(t, got[ds.Euros] == 7500)
	tu.Assert(t, got[ds.FrancsSuisse] == 7000)
}

func TestDossierFinance_DispatchPaiements(t *testing.T) {
	tests := []struct {
		name string
		df   DossierFinance
		want map[cps.IdParticipant]ds.Montant
	}{
		{
			name: "taux EUR/CHF, paiements EUR et CHF",
			df: DossierFinance{
				Dossier: Dossier{
					camps: cps.Camps{
						1: cps.Camp{Prix: eur(200), Duree: 10},
						2: cps.Camp{Prix: chf(150)},
					},
					Participants: cps.Participants{
						1: cps.Participant{Id: 1, IdCamp: 1, Statut: cps.Inscrit},
						2: cps.Participant{Id: 2, IdCamp: 2, Statut: cps.Inscrit},
						3: cps.Participant{Id: 3, IdCamp: 2, Statut: cps.Inscrit},
						4: cps.Participant{Id: 4, IdCamp: 2, Statut: cps.AStatuer},
					},
				},
				Taux: ds.Taux{Euros: 1000, FrancsSuisse: 2000},
				paiements: ds.Paiements{
					1: {Montant: eur(100), IsRemboursement: true},
					2: {Montant: eur(200)},
					3: {Montant: chf(300)},
				},
			},
			want: map[cps.IdParticipant]ds.Montant{1: chf(87.50), 2: chf(131.25), 3: chf(131.25)},
		},
		{
			name: "taux EUR seulement, paiements EUR",
			df: DossierFinance{
				Dossier: Dossier{
					camps: cps.Camps{
						1: cps.Camp{Prix: eur(200)},
						2: cps.Camp{Prix: eur(100)},
					},
					Participants: cps.Participants{
						1: cps.Participant{Id: 1, IdCamp: 1, Statut: cps.Inscrit},
						2: cps.Participant{Id: 2, IdCamp: 2, Statut: cps.Inscrit},
					},
				},
				Taux: ds.Taux{Euros: 1000},
				paiements: ds.Paiements{
					1: {Montant: eur(200)},
					2: {Montant: eur(50), IsRemboursement: true},
				},
			},
			want: map[cps.IdParticipant]ds.Montant{1: eur(100.00), 2: eur(50.00)},
		},
		{
			name: "taux EUR/CHF, paiements CHF",
			df: DossierFinance{
				Dossier: Dossier{
					camps: cps.Camps{
						1: cps.Camp{Prix: eur(100)},
						2: cps.Camp{Prix: eur(300)},
					},
					Participants: cps.Participants{
						1: cps.Participant{Id: 1, IdCamp: 1, Statut: cps.Inscrit},
						2: cps.Participant{Id: 2, IdCamp: 2, Statut: cps.Inscrit},
					},
				},
				Taux: ds.Taux{Euros: 1000, FrancsSuisse: 2000},
				paiements: ds.Paiements{
					1: {Montant: chf(200)},
					2: {Montant: chf(50)},
				},
			},
			want: map[cps.IdParticipant]ds.Montant{1: chf(62.50), 2: chf(187.50)},
		},
		{
			name: "taux EUR/CHF, paiements EUR",
			df: DossierFinance{
				Dossier: Dossier{
					camps: cps.Camps{
						1: cps.Camp{Prix: chf(100)},
						2: cps.Camp{Prix: chf(300)},
					},
					Participants: cps.Participants{
						1: cps.Participant{Id: 1, IdCamp: 1, Statut: cps.Inscrit},
						2: cps.Participant{Id: 2, IdCamp: 2, Statut: cps.Inscrit},
					},
				},
				Taux: ds.Taux{Euros: 1000, FrancsSuisse: 2000},
				paiements: ds.Paiements{
					1: {Montant: eur(150)},
					2: {Montant: eur(50)},
				},
			},
			want: map[cps.IdParticipant]ds.Montant{1: chf(25.00), 2: chf(75.00)},
		},
		{
			name: "aucun inscrit",
			df: DossierFinance{
				Dossier: Dossier{
					camps: cps.Camps{1: cps.Camp{Prix: chf(100)}},
					Participants: cps.Participants{
						1: cps.Participant{Id: 1, IdCamp: 1, Statut: cps.AStatuer},
					},
				},
				Taux: ds.Taux{Euros: 1000, FrancsSuisse: 2000},
				paiements: ds.Paiements{
					1: {Montant: chf(50)},
				},
			},
			want: nil,
		},
		{
			name: "avec reste",
			df: DossierFinance{
				Dossier: Dossier{
					camps: cps.Camps{1: cps.Camp{Prix: chf(100)}},
					Participants: cps.Participants{
						1: cps.Participant{Id: 1, IdCamp: 1, Statut: cps.Inscrit},
						2: cps.Participant{Id: 2, IdCamp: 1, Statut: cps.Inscrit},
						3: cps.Participant{Id: 3, IdCamp: 1, Statut: cps.Inscrit},
					},
				},
				Taux: ds.Taux{Euros: 1000, FrancsSuisse: 2000},
				paiements: ds.Paiements{
					1: {Montant: eur(200)},
					2: {Montant: chf(400)},
				},
			},
			want: map[cps.IdParticipant]ds.Montant{1: chf(166.66), 2: chf(166.66), 3: chf(166.68)},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			bilan := tt.df.Bilan()
			byCurrency := bilan.DispatchPaiementsByCurrency(tt.df.Taux, tt.df.MontantsPayesParDevise())
			var got map[cps.IdParticipant]ds.Montant
			if byCurrency != nil {
				got = make(map[cps.IdParticipant]ds.Montant, len(byCurrency))
				for id, mc := range byCurrency {
					got[id] = tt.df.Taux.Convertible(mc.Agg(tt.df.Taux)).Convert(bilan.currency)
				}
			}
			tu.Assert(t, reflect.DeepEqual(got, tt.want))
		})
	}
}

func Test_pc_prixBase(t *testing.T) {
	inscription := time.Now()
	debut := sh.NewDate(2026, time.July, 1)
	gridAge := cps.PrixParAge{{AgeMax: 10, Prix: 5000}, {AgeMax: 18, Prix: 8000}}
	type fields struct {
		optPart       cps.OptionPrixParticipant
		optCamp       cps.OptionPrixCamp
		optQF         cps.PrixQuotientFamilial
		prix          cps.Montant
		duree         int
		qf            int
		dateNaissance sh.Date
	}
	tests := []struct {
		fields fields
		want   cps.Montant
		want1  string
	}{
		// Simple
		{fields{prix: eur(100)}, eur(100), ""},
		// QF
		{fields{prix: eur(100), qf: 100}, eur(100), ""},
		{fields{prix: eur(100), optQF: cps.DefaultPrixQuotientFamilial()}, eur(100), ""},
		{fields{prix: eur(100), optQF: cps.DefaultPrixQuotientFamilial(), qf: 100}, eur(20), "QF 100"},
		{fields{prix: eur(100), optQF: cps.DefaultPrixQuotientFamilial(), qf: 400}, eur(40), "QF 400"},
		{fields{prix: eur(100), optQF: cps.DefaultPrixQuotientFamilial(), qf: 600}, eur(60), "QF 600"},
		{fields{prix: eur(100), optQF: cps.DefaultPrixQuotientFamilial(), qf: 1000}, eur(100), "QF 1000"},
		// QF avec une grille personnalisée
		{fields{prix: eur(100), optQF: cps.PrixQuotientFamilial{{QuotientMin: 0, Pourcentage: 50}, {QuotientMin: 500, Pourcentage: 100}}, qf: 100}, eur(50), "QF 100"},
		{fields{prix: eur(100), optQF: cps.PrixQuotientFamilial{{QuotientMin: 0, Pourcentage: 50}, {QuotientMin: 500, Pourcentage: 100}}, qf: 600}, eur(100), "QF 600"},
		// QF désactivé (grille vide)
		{fields{prix: eur(100), optQF: cps.PrixQuotientFamilial{}, qf: 100}, eur(100), ""},
		// Option rapide
		{fields{prix: eur(100), optCamp: cps.OptionPrixCamp{Active: cps.PrixInscriptionRapide, InscriptionRapide: cps.InscriptionRapide{Prix: 8000, Limite: sh.Date(inscription.Add(-5 * 24 * time.Hour))}}}, eur(100), ""},
		{fields{prix: eur(100), optCamp: cps.OptionPrixCamp{Active: cps.PrixInscriptionRapide, InscriptionRapide: cps.InscriptionRapide{Prix: 8000, Limite: sh.Date(inscription)}}}, eur(80), "Inscription rapide"},
		{fields{prix: eur(100), optCamp: cps.OptionPrixCamp{Active: cps.PrixInscriptionRapide, InscriptionRapide: cps.InscriptionRapide{Prix: 8000, Limite: sh.Date(inscription.Add(5 * 24 * time.Hour))}}}, eur(80), "Inscription rapide"},
		// Option jours
		{fields{prix: eur(100), optCamp: cps.OptionPrixCamp{Active: cps.PrixJour, PrixParJour: 2000}}, eur(100), ""},
		{fields{prix: eur(100), optCamp: cps.OptionPrixCamp{Active: cps.PrixJour, PrixParJour: 2000}, optPart: cps.OptionPrixParticipant{Jour: cps.JoursPresence{}}}, eur(100), ""},
		{fields{prix: eur(100), optCamp: cps.OptionPrixCamp{Active: cps.PrixJour, PrixParJour: 2000}, optPart: cps.OptionPrixParticipant{Jour: cps.JoursPresence{0, 1, 2, 3}}}, eur(80), "4 jours"},
		{fields{prix: eur(100), optCamp: cps.OptionPrixCamp{Active: cps.PrixJour, PrixParJour: 2000}, optPart: cps.OptionPrixParticipant{Jour: cps.JoursPresence{0, 2}}}, eur(40), "2 jours"},
		// Option prix par âge
		{fields{prix: eur(100), optCamp: cps.OptionPrixCamp{Active: cps.PrixAge, PrixParAge: gridAge}, dateNaissance: sh.NewDate(2020, time.July, 1)}, eur(50), "Âge 6 ans"},
		{fields{prix: eur(100), optCamp: cps.OptionPrixCamp{Active: cps.PrixAge, PrixParAge: gridAge}, dateNaissance: sh.NewDate(2021, time.July, 1)}, eur(50), "Âge 5 ans"},
		{fields{prix: eur(100), optCamp: cps.OptionPrixCamp{Active: cps.PrixAge, PrixParAge: gridAge}, dateNaissance: sh.NewDate(2016, time.July, 1)}, eur(80), "Âge 10 ans"},
		{fields{prix: eur(100), optCamp: cps.OptionPrixCamp{Active: cps.PrixAge, PrixParAge: gridAge}, dateNaissance: sh.NewDate(2000, time.July, 1)}, eur(100), ""},
		// Mélange
		{
			fields{
				prix: eur(100), optCamp: cps.OptionPrixCamp{Active: cps.PrixJour, PrixParJour: 2000},
				optPart: cps.OptionPrixParticipant{Jour: cps.JoursPresence{0, 2}},
				optQF:   cps.DefaultPrixQuotientFamilial(), qf: 100,
			}, eur(8), "2 jours - QF 100",
		}, // 40 * 20%
		{
			fields{
				prix: eur(100), optCamp: cps.OptionPrixCamp{Active: cps.PrixAge, PrixParAge: gridAge},
				optQF: cps.DefaultPrixQuotientFamilial(), qf: 100,
				dateNaissance: sh.NewDate(2020, time.July, 1),
			}, eur(10), "Âge 6 ans - QF 100",
		}, // 50 * 20%
	}
	for _, tt := range tests {
		p := partExt{
			Participant: cps.Participant{OptionPrix: tt.fields.optPart, QuotientFamilial: tt.fields.qf},
			Camp: cps.Camp{
				OptionPrix:             tt.fields.optCamp,
				OptionQuotientFamilial: tt.fields.optQF,
				Prix:                   tt.fields.prix, Duree: tt.fields.duree,
				DateDebut: debut,
			},
			dateNaissance: tt.fields.dateNaissance,
			inscription:   inscription,
		}
		got, got1 := p.prixBase()
		tu.Assert(t, got == tt.want)
		tu.Assert(t, got1 == tt.want1)
	}
}

func TestDispatchPaiementsByCurrency(t *testing.T) {
	df := DossierFinance{
		Dossier: Dossier{
			camps: cps.Camps{
				1: cps.Camp{Prix: eur(200), Duree: 10},
				2: cps.Camp{Prix: chf(150)},
			},
			Participants: cps.Participants{
				1: cps.Participant{Id: 1, IdCamp: 1, Statut: cps.Inscrit},
				2: cps.Participant{Id: 2, IdCamp: 2, Statut: cps.Inscrit},
				3: cps.Participant{Id: 3, IdCamp: 2, Statut: cps.Inscrit},
			},
		},
		Taux: ds.Taux{Euros: 1000, FrancsSuisse: 2000},
	}
	recu := ds.MultiCurrencies{}
	recu.AddM(eur(100))
	recu.AddM(chf(300))

	bilan := df.Bilan()
	got := bilan.DispatchPaiementsByCurrency(df.Taux, recu)

	// Nets in bilan currency (CHF): 100, 150, 150, total 400.
	// Each currency is split independently by these shares.
	want := map[cps.IdParticipant]ds.MultiCurrencies{
		1: {2500, 7500},
		2: {3750, 11250},
		3: {3750, 11250},
	}
	tu.Assert(t, reflect.DeepEqual(got, want))
}
