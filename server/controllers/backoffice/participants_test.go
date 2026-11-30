package backoffice

import (
	"strings"
	"testing"
	"time"

	cps "registro/sql/camps"
	ds "registro/sql/dossiers"
	fs "registro/sql/files"
	pr "registro/sql/personnes"
	"registro/sql/shared"
	tu "registro/utils/testutils"
)

func TestController_participants(t *testing.T) {
	db := tu.NewTestDB(t, "../../migrations/create_1_tables.sql",
		"../../migrations/create_2_json_funcs.sql", "../../migrations/create_3_constraints.sql",
		"../../migrations/init.sql")
	defer db.Remove()

	taux2, err := ds.Taux{Label: "autre", Euros: 1000, FrancsSuisse: 1560}.Insert(db)
	tu.AssertNoErr(t, err)

	pe1, err := pr.Personne{IsTemp: false, Identite: pr.Identite{DateNaissance: shared.Date(time.Now())}}.Insert(db)
	tu.AssertNoErr(t, err)

	camp1, err := cps.Camp{IdTaux: 1, Places: 20, AgeMin: 6, AgeMax: 12}.Insert(db)
	tu.AssertNoErr(t, err)
	camp2, err := cps.Camp{IdTaux: taux2.Id, Places: 20, AgeMin: 6, AgeMax: 12}.Insert(db)
	tu.AssertNoErr(t, err)
	camp3, err := cps.Camp{IdTaux: taux2.Id, Places: 20, AgeMin: 6, AgeMax: 12}.Insert(db)
	tu.AssertNoErr(t, err)

	structure, err := cps.Structureaide{}.Insert(db)
	tu.AssertNoErr(t, err)

	dossier1, err := ds.Dossier{IdResponsable: pe1.Id, IdTaux: 1, MomentInscription: time.Now()}.Insert(db)
	tu.AssertNoErr(t, err)

	asso, smtp := loadEnv(t)
	ct := Controller{db: db.DB, files: fs.NewFileSystem(t.TempDir()), smtp: smtp, asso: asso}

	part, err := ct.createParticipant(ParticipantsCreateIn{IdDossier: dossier1.Id, IdCamp: camp1.Id, IdPersonne: pe1.Id})
	tu.AssertNoErr(t, err)

	part.Participant.Statut = cps.Inscrit
	part.Participant.QuotientFamilial = 48
	err = ct.updateParticipant(part.Participant)
	tu.AssertNoErr(t, err)

	aide, err := ct.createAide(AidesCreateIn{IdParticipant: part.Participant.Id, IdStructure: structure.Id})
	tu.AssertNoErr(t, err)
	_, err = ct.uploadAideJustificatif(aide.Id, tu.PngData, "test.png")
	tu.AssertNoErr(t, err)

	files, err := fs.SelectAllFiles(ct.db)
	tu.AssertNoErr(t, err)
	tu.Assert(t, len(files) == 1)

	_, err = ct.createParticipant(ParticipantsCreateIn{IdDossier: dossier1.Id, IdCamp: camp2.Id, IdPersonne: pe1.Id})
	tu.AssertErr(t, err) // inconsistent taux

	err = ct.deleteParticipant(part.Participant.Id)
	tu.AssertNoErr(t, err)

	files, err = fs.SelectAllFiles(ct.db)
	tu.AssertNoErr(t, err)
	tu.Assert(t, len(files) == 0)

	p2, err := ct.createParticipant(ParticipantsCreateIn{IdDossier: dossier1.Id, IdCamp: camp2.Id, IdPersonne: pe1.Id})
	tu.AssertNoErr(t, err) // now the change of taux is OK
	// add a group
	g, err := cps.Groupe{IdCamp: camp2.Id}.Insert(db)
	tu.AssertNoErr(t, err)
	err = cps.GroupeParticipant{IdCamp: camp2.Id, IdGroupe: g.Id, IdParticipant: p2.Participant.Id}.Insert(db)
	tu.AssertNoErr(t, err)

	t.Run("move", func(t *testing.T) {
		err = ct.moveParticipant(ParticipantsMoveIn{Id: p2.Participant.Id, Target: camp1.Id})
		tu.AssertErr(t, err) // invalid taux

		err = ct.moveParticipant(ParticipantsMoveIn{Id: p2.Participant.Id, Target: camp2.Id})
		tu.AssertErr(t, err) // same camp

		p3, err := ct.createParticipant(ParticipantsCreateIn{IdDossier: dossier1.Id, IdCamp: camp3.Id, IdPersonne: pe1.Id})
		tu.AssertNoErr(t, err)

		err = ct.moveParticipant(ParticipantsMoveIn{Id: p2.Participant.Id, Target: camp3.Id})
		tu.AssertErr(t, err) // already in camp

		err = ct.deleteParticipant(p3.Participant.Id)
		tu.AssertNoErr(t, err)

		err = ct.moveParticipant(ParticipantsMoveIn{Id: p2.Participant.Id, Target: camp3.Id})
		tu.AssertNoErr(t, err)

		// check no more participant is in camp2 (see https://github.com/benoitkugler/registro/issues/234)
		ps, err := ct.getParticipants(camp2.Id)
		tu.AssertNoErr(t, err)
		tu.Assert(t, len(ps.Participants) == 0)
		ps, err = ct.getParticipants(camp3.Id)
		tu.AssertNoErr(t, err)
		tu.Assert(t, len(ps.Participants) == 1)
	})

	t.Run("place liberee", func(t *testing.T) {
		_, err = ct.setPlaceLiberee("localhost", p2.Participant.Id)
		tu.AssertNoErr(t, err)

		_, err = ct.setPlaceLiberee("localhost", p2.Participant.Id)
		tu.AssertErr(t, err) // already notified !
	})

	t.Run("delete and cleanup", func(t *testing.T) {
		err = ct.deleteParticipant(p2.Participant.Id)
		tu.AssertNoErr(t, err)

		assertExist := func(id pr.IdPersonne) {
			_, err := pr.SelectPersonne(db, id)
			tu.AssertNoErr(t, err)
		}

		pe1, err := pr.Personne{}.Insert(db)
		tu.AssertNoErr(t, err)
		pe2, err := pr.Personne{}.Insert(db)
		tu.AssertNoErr(t, err)

		dossier, err := ds.Dossier{IdResponsable: pe2.Id, IdTaux: camp2.IdTaux}.Insert(db)
		tu.AssertNoErr(t, err)
		part, err := ct.createParticipant(ParticipantsCreateIn{IdDossier: dossier.Id, IdCamp: camp2.Id, IdPersonne: pe1.Id})
		tu.AssertNoErr(t, err)

		err = ct.deleteParticipant(part.Participant.Id)
		tu.AssertNoErr(t, err)
		assertExist(pe2.Id) // participant validé : on garde le profil

		part, err = ct.createParticipant(ParticipantsCreateIn{IdDossier: dossier.Id, IdCamp: camp2.Id, IdPersonne: pe1.Id})
		tu.AssertNoErr(t, err)
		part2, err := ct.createParticipant(ParticipantsCreateIn{IdDossier: dossier.Id, IdCamp: camp3.Id, IdPersonne: pe1.Id})
		tu.AssertNoErr(t, err)
		err = ct.deleteParticipant(part.Participant.Id)
		tu.AssertNoErr(t, err)
		assertExist(pe2.Id) // personne utilisée ailleurs

		part2.Participant.Statut = cps.AStatuer
		_, err = part2.Participant.Update(ct.db)
		tu.AssertNoErr(t, err)
		err = ct.deleteParticipant(part2.Participant.Id)
		tu.AssertNoErr(t, err)
		_, err = pr.SelectPersonne(db, pe1.Id)
		tu.AssertErr(t, err) // deleted
	})
}

func TestController_shouldSendDeleteNotif(t *testing.T) {
	db := tu.NewTestDB(t, "../../migrations/create_1_tables.sql",
		"../../migrations/create_2_json_funcs.sql", "../../migrations/create_3_constraints.sql",
		"../../migrations/init.sql")
	defer db.Remove()

	ct := Controller{db: db.DB}

	camp, err := cps.Camp{IdTaux: 1, Places: 20, AgeMin: 6, AgeMax: 12}.Insert(db)
	tu.AssertNoErr(t, err)

	directeur, err := pr.Personne{Identite: pr.Identite{
		Nom: "Dupont", Prenom: "Claire", Sexe: pr.Woman, Mail: "directeur@example.fr",
		DateNaissance: shared.Date(time.Now()),
	}}.Insert(db)
	tu.AssertNoErr(t, err)
	dirEq, err := cps.Equipier{IdCamp: camp.Id, IdPersonne: directeur.Id, Roles: cps.Roles{cps.Direction}}.Insert(db)
	tu.AssertNoErr(t, err)

	createParticipant := func(prenom string, statut cps.StatutParticipant) cps.IdParticipant {
		t.Helper()
		personne, err := pr.Personne{Identite: pr.Identite{
			Nom: "Martin", Prenom: prenom, DateNaissance: shared.Date(time.Now()),
		}}.Insert(db)
		tu.AssertNoErr(t, err)
		dossier, err := ds.Dossier{IdResponsable: personne.Id, IdTaux: 1, MomentInscription: time.Now()}.Insert(db)
		tu.AssertNoErr(t, err)
		part, err := ct.createParticipant(ParticipantsCreateIn{
			IdDossier: dossier.Id, IdCamp: camp.Id, IdPersonne: personne.Id,
		})
		tu.AssertNoErr(t, err)
		part.Participant.Statut = statut
		_, err = part.Participant.Update(db)
		tu.AssertNoErr(t, err)
		return part.Participant.Id
	}

	// un participant non Inscrit ne déclenche pas de notification
	id := createParticipant("Lucas", cps.AStatuer)
	_, send, err := ct.shouldSendDeleteNotif("test.local", id, true)
	tu.AssertNoErr(t, err)
	tu.Assert(t, !send)

	// sans demande explicite, aucune notification
	id = createParticipant("Lucie", cps.Inscrit)
	_, send, err = ct.shouldSendDeleteNotif("test.local", id, false)
	tu.AssertNoErr(t, err)
	tu.Assert(t, !send)

	// un participant Inscrit notifie le directeur
	id = createParticipant("Lucas", cps.Inscrit)
	notif, send, err := ct.shouldSendDeleteNotif("test.local", id, true)
	tu.AssertNoErr(t, err)
	tu.Assert(t, send)
	tu.Assert(t, notif.directeur.Mail == "directeur@example.fr")
	tu.Assert(t, strings.Contains(notif.participant, "Lucas"))
	tu.Assert(t, strings.Contains(notif.participant, "MARTIN"))
	tu.Assert(t, notif.camp != "")
	tu.Assert(t, notif.url == "https://test.local/directeurs")

	// sans directeur, aucune notification
	_, err = cps.DeleteEquipierById(db, dirEq.Id)
	tu.AssertNoErr(t, err)
	id = createParticipant("Camille", cps.Inscrit)
	_, send, err = ct.shouldSendDeleteNotif("test.local", id, true)
	tu.AssertNoErr(t, err)
	tu.Assert(t, !send)
}
