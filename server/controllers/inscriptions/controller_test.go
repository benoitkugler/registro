package inscriptions

import (
	"database/sql"
	"fmt"
	"net/url"
	"slices"
	"testing"
	"time"

	"registro/config"
	"registro/crypto"
	cps "registro/sql/camps"
	ds "registro/sql/dossiers"
	ev "registro/sql/events"
	in "registro/sql/inscriptions"
	pr "registro/sql/personnes"
	"registro/sql/shared"
	"registro/utils"
	tu "registro/utils/testutils"
)

func TestController_load(t *testing.T) {
	db := tu.NewTestDB(t, "../../migrations/create_1_tables.sql",
		"../../migrations/create_2_json_funcs.sql", "../../migrations/create_3_constraints.sql",
		"../../migrations/init.sql")
	defer db.Remove()

	const duree = 5
	now := time.Now()
	debut := now.Add((-duree - 2) * 24 * time.Hour) // camp terminé
	_, err := cps.Camp{IdTaux: 1, DateDebut: shared.NewDateFrom(debut), Duree: duree, Statut: cps.Ouvert}.Insert(db)
	tu.AssertNoErr(t, err)
	_, err = cps.Camp{IdTaux: 1, DateDebut: shared.NewDateFrom(debut), Duree: duree, Statut: cps.Ferme}.Insert(db)
	tu.AssertNoErr(t, err)
	c3, err := cps.Camp{IdTaux: 1, DateDebut: shared.NewDateFrom(now), Duree: duree, Statut: cps.Ouvert, Places: 0, Nom: "C3"}.Insert(db)
	tu.AssertNoErr(t, err)
	_, err = cps.Camp{IdTaux: 1, DateDebut: shared.NewDateFrom(now), Duree: duree, Statut: cps.Ferme}.Insert(db)
	tu.AssertNoErr(t, err)
	c5, err := cps.Camp{IdTaux: 1, DateDebut: shared.NewDateFrom(now), Duree: duree, Statut: cps.VisibleFerme, Nom: "C5"}.Insert(db)
	tu.AssertNoErr(t, err)

	p1, err := pr.Personne{}.Insert(db)
	tu.AssertNoErr(t, err)
	_, err = cps.Equipier{IdCamp: c3.Id, IdPersonne: p1.Id, Roles: cps.Roles{cps.Direction}}.Insert(db)
	tu.AssertNoErr(t, err)

	ct := NewController(db.DB, crypto.Encrypter{}, config.SMTP{}, config.Asso{})

	t.Run("loadCamps", func(t *testing.T) {
		camps, list, err := ct.LoadCamps()
		tu.AssertNoErr(t, err)
		tu.Assert(t, slices.Equal(camps.IdTauxs(), []ds.IdTaux{1, 1}))
		tu.Assert(t, len(list) == 2)
		tu.Assert(t, list[0].Id == c3.Id && list[1].Id == c5.Id)
		tu.Assert(t, list[0].IsComplet)
		tu.Assert(t, list[0].Slug == fmt.Sprintf("c3-%d", time.Now().Year()))
		tu.Assert(t, !list[0].IsClosed && list[1].IsClosed)
	})

	t.Run("decodePreinscription", func(t *testing.T) {
		resp, err := pr.Personne{Identite: pr.Identite{Nom: "nom_resp"}}.Insert(ct.db)
		tu.AssertNoErr(t, err)
		part, err := pr.Personne{}.Insert(ct.db)
		tu.AssertNoErr(t, err)

		pre := preinscription{IdResponsable: resp.Id, IdParticipants: utils.NewSet(resp.Id, part.Id)}
		preinsc, err := ct.key.EncryptJSON(pre)
		tu.AssertNoErr(t, err)
		out, err := ct.decodePreinscription(preinsc)
		tu.AssertNoErr(t, err)
		tu.Assert(t, out.Responsable.Nom == "nom_resp")

		data, err := ct.initInscription(preinsc)
		tu.AssertNoErr(t, err)
		tu.Assert(t, data.InitialInscription.Responsable.Nom == "nom_resp")
	})
}

func TestController_chercheMail(t *testing.T) {
	db := tu.NewTestDB(t, "../../migrations/create_1_tables.sql",
		"../../migrations/create_2_json_funcs.sql", "../../migrations/create_3_constraints.sql",
		"../../migrations/init.sql")
	defer db.Remove()

	ct := NewController(db.DB, crypto.Encrypter{}, config.SMTP{}, config.Asso{})

	got, _ := ct.chercheMail("")
	tu.Assert(t, len(got.responsables) == 0)
	p1, err := pr.Personne{Identite: pr.Identite{Mail: "xx@free.fr", DateNaissance: shared.NewDate(2000, 1, 1)}}.Insert(ct.db)
	tu.AssertNoErr(t, err)
	p2, err := pr.Personne{}.Insert(ct.db)
	tu.AssertNoErr(t, err)
	p3, err := pr.Personne{}.Insert(ct.db)
	tu.AssertNoErr(t, err)
	_, err = pr.Personne{}.Insert(ct.db)
	tu.AssertNoErr(t, err)

	camp, err := cps.Camp{IdTaux: 1}.Insert(db)
	tu.AssertNoErr(t, err)

	dossier, err := ds.Dossier{IdTaux: 1, IdResponsable: p1.Id}.Insert(ct.db)
	tu.AssertNoErr(t, err)
	_, err = ds.Dossier{IdTaux: 1, IdResponsable: p1.Id}.Insert(ct.db)
	tu.AssertNoErr(t, err)

	_, err = cps.Participant{IdCamp: camp.Id, IdDossier: dossier.Id, IdTaux: 1, IdPersonne: p2.Id}.Insert(ct.db)
	tu.AssertNoErr(t, err)
	_, err = cps.Participant{IdCamp: camp.Id, IdDossier: dossier.Id, IdTaux: 1, IdPersonne: p3.Id}.Insert(ct.db)
	tu.AssertNoErr(t, err)

	out, err := ct.chercheMail("xx@free.fr ")
	tu.AssertNoErr(t, err)
	tu.Assert(t, len(out.responsables) == 1)
	tu.Assert(t, slices.Equal(utils.MapKeysSorted(out.idsParticipants), []pr.IdPersonne{p2.Id, p3.Id}))

	links, err := ct.buildPreinscription("localhost", out)
	tu.AssertNoErr(t, err)
	tu.Assert(t, len(links) == 1)

	u, err := url.Parse(string(links[0].Lien))
	tu.AssertNoErr(t, err)
	insc, err := ct.decodePreinscription(u.Query().Get(preinscriptionKey))
	tu.AssertNoErr(t, err)
	tu.Assert(t, insc.Responsable.DateNaissance == shared.NewDate(2000, 1, 1))
}

func loadEnv(t *testing.T) (config.Asso, config.SMTP) {
	tu.LoadEnv(t, "../../env.sh")

	asso, err := config.NewAsso()
	tu.AssertNoErr(t, err)
	creds, err := config.NewSMTP(false)
	tu.AssertNoErr(t, err)
	return asso, creds
}

func answeredAllergy(b bool) sql.NullBool {
	return sql.NullBool{Bool: b, Valid: true}
}

func TestController_saveInscription(t *testing.T) {
	db := tu.NewTestDB(t, "../../migrations/create_1_tables.sql",
		"../../migrations/create_2_json_funcs.sql", "../../migrations/create_3_constraints.sql",
		"../../migrations/init.sql")
	defer db.Remove()

	cfg, creds := loadEnv(t)

	taux2, err := ds.Taux{Euros: 1000}.Insert(db)
	tu.AssertNoErr(t, err)
	camp, err := cps.Camp{IdTaux: 1, DateDebut: shared.NewDateFrom(time.Now()), Duree: 3, Statut: cps.Ouvert}.Insert(db)
	tu.AssertNoErr(t, err)
	camp2, err := cps.Camp{IdTaux: taux2.Id, DateDebut: shared.NewDateFrom(time.Now()), Duree: 3, Statut: cps.Ouvert}.Insert(db)
	tu.AssertNoErr(t, err)
	pers, err := pr.Personne{}.Insert(db)
	tu.AssertNoErr(t, err)
	dossier, err := ds.Dossier{IdTaux: 1, IdResponsable: pers.Id}.Insert(db)
	tu.AssertNoErr(t, err)
	_, err = cps.Participant{IdPersonne: pers.Id, IdCamp: camp.Id, IdTaux: camp.IdTaux, IdDossier: dossier.Id}.Insert(db)
	tu.AssertNoErr(t, err)

	ct := NewController(db.DB, crypto.Encrypter{}, creds, cfg)

	err = ct.saveInscription("", Inscription{})
	tu.AssertErr(t, err)

	// allergies are mandatory
	err = ct.saveInscription("", Inscription{
		Responsable: in.ResponsableLegal{
			Nom: "Kug", Prenom: "Ben",
			DateNaissance: shared.NewDate(2000, 1, 1),
		},
		Participants: []Participant{
			{IdCamp: camp.Id, DateNaissance: shared.Date(time.Now())},
		},
	})
	tu.AssertErr(t, err)

	// insc with inconsitent taux
	err = ct.saveInscription("", Inscription{
		Responsable: in.ResponsableLegal{
			Nom: "Kug", Prenom: "Ben",
			DateNaissance: shared.NewDate(2000, 1, 1),
		},
		Participants: []Participant{
			{IdCamp: camp.Id, DateNaissance: shared.Date(time.Now()), AllergiesAlimentaires: answeredAllergy(false)},
			{IdCamp: camp2.Id, DateNaissance: shared.Date(time.Now()), AllergiesAlimentaires: answeredAllergy(false)},
		},
	})
	tu.AssertErr(t, err)

	err = ct.saveInscription("localhost", Inscription{
		Responsable: in.ResponsableLegal{
			Nom: "Kug", Prenom: "Ben",
			DateNaissance: shared.NewDate(2000, 1, 1),
		},
		Participants: []Participant{
			{IdCamp: camp.Id, DateNaissance: shared.Date(time.Now()), AllergiesAlimentaires: answeredAllergy(false)},
			{IdCamp: camp.Id, DateNaissance: shared.Date(time.Now()), AllergiesAlimentaires: answeredAllergy(false)},
		},
	})
	tu.AssertNoErr(t, err)
}

func buildAndConfirme(ct *Controller, publicInsc Inscription) (in.Inscription, ds.Dossier, map[cps.IdCamp][]string, error) {
	insc, participants, err := ct.BuildInscription(publicInsc)
	if err != nil {
		return insc, ds.Dossier{}, nil, err
	}
	err = utils.InTx(ct.db, func(tx *sql.Tx) error {
		insc, err = in.Create(tx, insc, participants)
		return err
	})
	if err != nil {
		return insc, ds.Dossier{}, nil, err
	}

	out, notifs, err := ConfirmeInscription(ct.db, insc.Id)
	return insc, out, notifs, err
}

func TestController_confirmeInscription(t *testing.T) {
	db := tu.NewTestDB(t, "../../migrations/create_1_tables.sql",
		"../../migrations/create_2_json_funcs.sql", "../../migrations/create_3_constraints.sql",
		"../../migrations/init.sql")
	defer db.Remove()

	cfg, smtp := loadEnv(t)

	camp, err := cps.Camp{IdTaux: 1, DateDebut: shared.NewDateFrom(time.Now()), Duree: 3, Statut: cps.Ouvert}.Insert(db)
	tu.AssertNoErr(t, err)
	camp2, err := cps.Camp{IdTaux: 1, DateDebut: shared.NewDateFrom(time.Now()), Duree: 3, Statut: cps.Ouvert}.Insert(db)
	tu.AssertNoErr(t, err)
	_, err = cps.Groupe{IdCamp: camp.Id, Fin: shared.NewDateFrom(time.Now().Add(-50 * 24 * time.Hour))}.Insert(db)
	tu.AssertNoErr(t, err)

	dir, err := pr.Personne{Identite: pr.Identite{Mail: "dummy"}}.Insert(db)
	tu.AssertNoErr(t, err)
	_, err = cps.Equipier{IdCamp: camp.Id, IdPersonne: dir.Id, Roles: cps.Roles{cps.Direction}}.Insert(db)
	tu.AssertNoErr(t, err)

	ct := NewController(db.DB, crypto.Encrypter{}, smtp, cfg)

	t.Run("simple", func(t *testing.T) {
		insc, dossier, notifs, err := buildAndConfirme(ct, Inscription{
			Responsable: in.ResponsableLegal{
				Nom: "Kug", Prenom: "Ben",
				DateNaissance: shared.NewDate(2000, 1, 1),
			},
			Participants: []Participant{
				{IdCamp: camp.Id, DateNaissance: shared.Date(time.Now()), Nom: "Kug", Prenom: "Loic", AllergiesAlimentaires: answeredAllergy(false)},
				{IdCamp: camp.Id, DateNaissance: shared.Date(time.Now()), Nom: "Kug", Prenom: "Sandra", AllergiesAlimentaires: answeredAllergy(false)},
			},
			Message: "Haha joli !",
		})
		tu.AssertNoErr(t, err)

		err = ct.sendNotifications(notifs, "localhost")
		tu.AssertNoErr(t, err)

		tu.Assert(t, dossier.MomentInscription.Equal(insc.DateHeure))

		insc, err = in.SelectInscription(ct.db, insc.Id)
		tu.AssertNoErr(t, err)
		tu.Assert(t, insc.ConfirmedAsDossier.Valid == true)

		respo, err := pr.SelectPersonne(ct.db, dossier.IdResponsable)
		tu.AssertNoErr(t, err)
		tu.Assert(t, !respo.IsTemp)
		tu.Assert(t, respo.Publicite.PubEte && respo.Publicite.PubHiver)

		events, err := ev.SelectEventsByIdDossiers(ct.db, dossier.Id)
		tu.AssertNoErr(t, err)
		tu.Assert(t, len(events) == 1) //  message

		// already confirmed : just redirect
		dossier, _, err = ConfirmeInscription(ct.db, insc.Id)
		tu.AssertNoErr(t, err)

		// check we are allowed to delete the dossier
		_, err = ds.DeleteDossierById(ct.db, dossier.Id)
		tu.AssertNoErr(t, err)
	})

	t.Run("allergies from inscription", func(t *testing.T) {
		resp := in.ResponsableLegal{
			Nom: "Allerg", Prenom: "Parent",
			DateNaissance: shared.NewDate(1990, 1, 1),
		}
		identiteA := pr.Identite{
			Nom: "Allerg", Prenom: "Aline", Sexe: pr.Woman,
			DateNaissance: shared.NewDate(2015, 1, 1),
		}
		identiteB := pr.Identite{
			Nom: "Allerg", Prenom: "Bertrand", Sexe: pr.Man,
			DateNaissance: shared.NewDate(2016, 1, 1),
		}
		identiteC := pr.Identite{
			Nom: "Allerg", Prenom: "Chantal", Sexe: pr.Woman,
			DateNaissance: shared.NewDate(2017, 1, 1),
		}

		// Chantal already has a fiche with real medical information,
		// Aline has an empty one.
		persC, err := pr.Personne{Identite: identiteC}.Insert(db)
		tu.AssertNoErr(t, err)
		tu.AssertNoErr(t, pr.Fichesanitaire{
			IdPersonne:            persC.Id,
			AllergiesAlimentaires: "Arachides",
		}.Insert(db))
		persA, err := pr.Personne{Identite: identiteA}.Insert(db)
		tu.AssertNoErr(t, err)
		tu.AssertNoErr(t, pr.Fichesanitaire{IdPersonne: persA.Id}.Insert(db))

		partA, partB, partC := newParticipant(identiteA), newParticipant(identiteB), newParticipant(identiteC)
		partA.IdCamp, partB.IdCamp, partC.IdCamp = camp.Id, camp.Id, camp.Id
		partA.AllergiesAlimentaires = answeredAllergy(true)
		partB.AllergiesAlimentaires = answeredAllergy(false)
		partC.AllergiesAlimentaires = answeredAllergy(true)

		_, dossier, _, err := buildAndConfirme(ct, Inscription{
			Responsable:  resp,
			Participants: []Participant{partA, partB, partC},
		})
		tu.AssertNoErr(t, err)

		participants, err := cps.SelectParticipantsByIdDossiers(ct.db, dossier.Id)
		tu.AssertNoErr(t, err)
		idsByPrenom := make(map[string]pr.IdPersonne, len(participants))
		for _, part := range participants {
			pers, err := pr.SelectPersonne(ct.db, part.IdPersonne)
			tu.AssertNoErr(t, err)
			idsByPrenom[pers.Prenom] = pers.Id
		}

		aline, found, err := pr.SelectFichesanitaireByIdPersonne(ct.db, idsByPrenom["Aline"])
		tu.AssertNoErr(t, err)
		tu.Assert(t, found)
		tu.Assert(t, aline.AllergiesAlimentaires == inscriptionAllergyLabel)
		tu.Assert(t, aline.Modified.IsZero())

		_, found, err = pr.SelectFichesanitaireByIdPersonne(ct.db, idsByPrenom["Bertrand"])
		tu.AssertNoErr(t, err)
		tu.Assert(t, !found)

		chantal, found, err := pr.SelectFichesanitaireByIdPersonne(ct.db, idsByPrenom["Chantal"])
		tu.AssertNoErr(t, err)
		tu.Assert(t, found)
		tu.Assert(t, chantal.AllergiesAlimentaires == "Arachides")
	})

	// check that the same participant are
	// properly identified to the same profil
	t.Run("same profiles", func(t *testing.T) {
		resp := in.ResponsableLegal{
			Nom: "Kug", Prenom: "Ben", Sexe: pr.Woman,
			DateNaissance: shared.NewDate(2000, 1, 1),
		}
		p1 := Participant{IdCamp: camp.Id, Nom: resp.Nom, Prenom: resp.Prenom, Sexe: resp.Sexe, DateNaissance: resp.DateNaissance, AllergiesAlimentaires: answeredAllergy(false)}
		p2 := p1
		p2.IdCamp = camp2.Id

		_, dossier, _, err := buildAndConfirme(ct, Inscription{
			Responsable:  resp,
			Participants: []Participant{p1, p2},
		})
		tu.AssertNoErr(t, err)

		identified, err := cps.SelectParticipantsByIdDossiers(ct.db, dossier.Id)
		tu.AssertNoErr(t, err)
		tu.Assert(t, len(identified) == 2)
		ids := identified.IDs()
		pa1, pa2 := identified[ids[0]], identified[ids[1]]
		tu.Assert(t, pa1.IdPersonne == dossier.IdResponsable && pa2.IdPersonne == dossier.IdResponsable)
	})

	// check that two participant on the same camp
	// create a temp. profil
	t.Run("duplicate profil", func(t *testing.T) {
		resp := in.ResponsableLegal{
			Nom: "Kug", Prenom: "Aurore", Sexe: pr.Man,
			DateNaissance: shared.NewDate(2000, 1, 1),
		}
		p1 := Participant{IdCamp: camp.Id, Nom: resp.Nom, Prenom: resp.Prenom, Sexe: resp.Sexe, DateNaissance: resp.DateNaissance, AllergiesAlimentaires: answeredAllergy(false)}
		p2 := p1

		_, dossier, _, err := buildAndConfirme(ct, Inscription{
			Responsable:  resp,
			Participants: []Participant{p1, p2},
		})
		tu.AssertNoErr(t, err)

		identified, err := cps.SelectParticipantsByIdDossiers(ct.db, dossier.Id)
		tu.AssertNoErr(t, err)
		tu.Assert(t, len(identified) == 2)
		ids := utils.MapKeysSorted(identified)
		pa1, pa2 := identified[ids[0]], identified[ids[1]]
		tu.Assert(t, pa1.IdPersonne != pa2.IdPersonne)
		pe2, err := pr.SelectPersonne(ct.db, pa2.IdPersonne)
		tu.AssertNoErr(t, err)
		tu.Assert(t, pe2.IsTemp)
	})
}
