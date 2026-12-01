package directeurs

import (
	"os"
	"testing"

	"registro/config"
	"registro/controllers/backoffice"
	filesAPI "registro/controllers/files"
	cps "registro/sql/camps"
	ds "registro/sql/dossiers"
	"registro/sql/files"
	pr "registro/sql/personnes"
	tu "registro/utils/testutils"
)

func createFileFor(db ds.DB, idPersonne pr.IdPersonne, idDemande files.IdDemande) (files.File, error) {
	file, err := files.File{}.Insert(db)
	if err != nil {
		return files.File{}, err
	}
	err = files.FilePersonne{IdFile: file.Id, IdPersonne: idPersonne, IdDemande: idDemande}.Insert(db)
	if err != nil {
		return files.File{}, err
	}
	return file, nil
}

func TestDocuments(t *testing.T) {
	db := tu.NewTestDB(t, "../../migrations/create_1_tables.sql",
		"../../migrations/create_2_json_funcs.sql", "../../migrations/create_3_constraints.sql",
		"../../migrations/init.sql")
	defer db.Remove()

	asso, smtp := loadEnv(t)

	camp, err := cps.Camp{IdTaux: 1}.Insert(db)
	tu.AssertNoErr(t, err)

	pe1, err := pr.Personne{Identite: pr.Identite{Mail: "dummy@free.fr", Prenom: "Benoit", Nom: "Dupont"}}.Insert(db)
	tu.AssertNoErr(t, err)

	pe2, err := pr.Personne{}.Insert(db)
	tu.AssertNoErr(t, err)

	pe3, err := pr.Personne{}.Insert(db) // not in the camp
	tu.AssertNoErr(t, err)

	dossier, err := ds.Dossier{IdTaux: 1, IdResponsable: pe1.Id}.Insert(db)
	tu.AssertNoErr(t, err)

	pa1, err := cps.Participant{IdPersonne: pe1.Id, IdCamp: camp.Id, IdDossier: dossier.Id, IdTaux: 1, Statut: cps.Inscrit}.Insert(db)
	tu.AssertNoErr(t, err)
	pa2, err := cps.Participant{IdPersonne: pe2.Id, IdCamp: camp.Id, IdDossier: dossier.Id, IdTaux: 1, Statut: cps.Inscrit}.Insert(db)
	tu.AssertNoErr(t, err)

	ct, err := NewController(db.DB, "", "", files.NewFileSystem(os.TempDir()), smtp, asso, config.Immich{})
	tu.AssertNoErr(t, err)

	t.Run("DirecteursSendDocuments setting", func(t *testing.T) {
		original := ct.asso.DirecteursSendDocuments
		defer func() {
			ct.asso.DirecteursSendDocuments = original
		}()

		ct.asso.DirecteursSendDocuments = false
		docs, err := ct.getDocuments(camp.Id)
		tu.AssertNoErr(t, err)
		tu.Assert(t, !docs.DirecteursSendDocuments)

		ct.asso.DirecteursSendDocuments = true
		docs, err = ct.getDocuments(camp.Id)
		tu.AssertNoErr(t, err)
		tu.Assert(t, docs.DirecteursSendDocuments)
	})

	t.Run("CarteId request setting", func(t *testing.T) {
		originalReq := ct.asso.AskedDocs
		defer func() {
			ct.asso.AskedDocs = originalReq
		}()

		ct.asso.AskedDocs.CarteId = true
		ct.asso.AskedDocs.FicheSanitaireMajeurs = true
		docs, err := ct.getDocuments(camp.Id)
		tu.AssertNoErr(t, err)
		tu.Assert(t, docs.AskedDocs.CarteId)
		tu.Assert(t, docs.AskedDocs.FicheSanitaireMajeurs)

		ct.asso.AskedDocs.CarteId = false
		ct.asso.AskedDocs.FicheSanitaireMajeurs = false
		docs, err = ct.getDocuments(camp.Id)
		tu.AssertNoErr(t, err)
		tu.Assert(t, !docs.AskedDocs.CarteId)
		tu.Assert(t, !docs.AskedDocs.FicheSanitaireMajeurs)
	})

	t.Run("files to download", func(t *testing.T) {
		file1, err := ct.uploadToDownload(camp.Id, tu.PngData, "test.png")
		tu.AssertNoErr(t, err)

		_, err = ct.uploadToDownload(camp.Id, tu.PngData, "test2.png")
		tu.AssertNoErr(t, err)

		err = ct.updateToShow(camp.Id, cps.DocumentsToShow{LettreDirecteur: true, ListeVetements: false, ListeParticipants: true})
		tu.AssertNoErr(t, err)

		docs, err := ct.getDocuments(camp.Id)
		tu.AssertNoErr(t, err)
		tu.Assert(t, len(docs.FilesToDownload) == 2)
		tu.Assert(t, docs.FilesToDownload[0].Id != 0 && docs.FilesToDownload[1].Id != 0)
		tu.Assert(t, docs.ToShow.LettreDirecteur)

		_, err = filesAPI.Delete(ct.db, ct.key, ct.files, file1.Key)
		tu.AssertNoErr(t, err)

		docs, err = ct.getDocuments(camp.Id)
		tu.AssertNoErr(t, err)
		tu.Assert(t, len(docs.FilesToDownload) == 1)
	})

	t.Run("files to upload", func(t *testing.T) {
		demande, err := ct.createDemande(camp.Id)
		tu.AssertErr(t, err) // no directeur

		_, err = ct.createEquipier("", EquipiersCreateIn{
			CreatePersonne: true,
			Roles:          cps.Roles{cps.Direction},
		}, camp.Id)
		tu.AssertNoErr(t, err)

		demande, err = ct.createDemande(camp.Id)
		tu.AssertNoErr(t, err)

		demande.Demande.Description = "Un doc hyper important !"
		err = ct.updateDemande(camp.Id, demande.Demande)
		tu.AssertNoErr(t, err)

		_, err = ct.uploadDemandeFile(camp.Id, demande.Demande.Id, tu.PngData, "test.png")
		tu.AssertNoErr(t, err)

		_, err = ct.applyDemande(camp.Id, demande.Demande.Id)
		tu.AssertNoErr(t, err)

		err = ct.unapplyDemande(camp.Id, demande.Demande.Id)
		tu.AssertNoErr(t, err)

		_, err = ct.applyDemande(camp.Id, demande.Demande.Id)
		tu.AssertNoErr(t, err)

		err = ct.deleteDemande(camp.Id, demande.Demande.Id)
		tu.AssertNoErr(t, err)
	})

	t.Run("retrieve files", func(t *testing.T) {
		demande1, err := ct.createDemande(camp.Id)
		tu.AssertNoErr(t, err)
		_, err = ct.applyDemande(camp.Id, demande1.Demande.Id)
		tu.AssertNoErr(t, err)

		demande2, err := ct.createDemande(camp.Id)
		tu.AssertNoErr(t, err)
		_, err = ct.applyDemande(camp.Id, demande2.Demande.Id)
		tu.AssertNoErr(t, err)

		_, err = createFileFor(ct.db, pe1.Id, demande1.Demande.Id)
		tu.AssertNoErr(t, err)
		_, err = createFileFor(ct.db, pe2.Id, demande1.Demande.Id)
		tu.AssertNoErr(t, err)
		_, err = createFileFor(ct.db, pe3.Id, demande1.Demande.Id)
		tu.AssertNoErr(t, err)

		_, err = createFileFor(ct.db, pe1.Id, demande2.Demande.Id)
		tu.AssertNoErr(t, err)
		_, err = createFileFor(ct.db, pe3.Id, demande2.Demande.Id)
		tu.AssertNoErr(t, err)

		original := ct.asso.AskedDocs.CarteId
		defer func() { ct.asso.AskedDocs.CarteId = original }()

		ct.asso.AskedDocs.CarteId = false
		docs, err := ct.loadParticipantsFiles(camp.Id)
		tu.AssertNoErr(t, err)
		tu.Assert(t, len(docs.Demandes) == 3)
		tu.Assert(t, len(docs.Participants) == 2)

		ct.asso.AskedDocs.CarteId = true
		docs, err = ct.loadParticipantsFiles(camp.Id)
		tu.AssertNoErr(t, err)
		tu.Assert(t, len(docs.Demandes) == 4)
		hasCarteId := false
		for _, demande := range docs.Demandes {
			hasCarteId = hasCarteId || demande.Categorie == files.CarteId
		}
		tu.Assert(t, hasCarteId)

		files, _, err := ct.selectFilesForDemande(camp.Id, demande1.Demande.Id)
		tu.AssertNoErr(t, err)
		tu.Assert(t, len(files) == 2)
	})

	t.Run("relance", func(t *testing.T) {
		err = ct.relanceDocuments("", []cps.IdParticipant{pa1.Id, pa2.Id})
		tu.AssertNoErr(t, err)
	})
}

func TestReview(t *testing.T) {
	db := tu.NewTestDB(t, "../../migrations/create_1_tables.sql",
		"../../migrations/create_2_json_funcs.sql", "../../migrations/create_3_constraints.sql",
		"../../migrations/init.sql")
	defer db.Remove()

	asso, smtp := loadEnv(t)

	camp, err := cps.Camp{IdTaux: 1}.Insert(db)
	tu.AssertNoErr(t, err)

	pe1, err := pr.Personne{Identite: pr.Identite{Mail: "dummy@free.fr", Prenom: "Benoit", Nom: "Dupont"}}.Insert(db)
	tu.AssertNoErr(t, err)

	dossier, err := ds.Dossier{IdTaux: 1, IdResponsable: pe1.Id}.Insert(db)
	tu.AssertNoErr(t, err)

	pa1, err := cps.Participant{IdPersonne: pe1.Id, IdCamp: camp.Id, IdDossier: dossier.Id, IdTaux: 1, Statut: cps.Inscrit}.Insert(db)
	tu.AssertNoErr(t, err)
	ct, err := NewController(db.DB, "", "", files.NewFileSystem(os.TempDir()), smtp, asso, config.Immich{})
	tu.AssertNoErr(t, err)

	ct.asso.AskedDocs.FicheSanitaireMajeurs = true
	ct.asso.AskedDocs.CarteId = false

	_, err = ct.createEquipier("", EquipiersCreateIn{
		CreatePersonne: true,
		Roles:          cps.Roles{cps.Direction},
	}, camp.Id)
	tu.AssertNoErr(t, err)

	demande1, err := ct.createDemande(camp.Id)
	tu.AssertNoErr(t, err)
	_, err = ct.applyDemande(camp.Id, demande1.Demande.Id)
	tu.AssertNoErr(t, err)

	added, err := createFileFor(ct.db, pe1.Id, demande1.Demande.Id)
	tu.AssertNoErr(t, err)

	_, err = ct.reviewParticipantFile("", camp.Id+1, ParticipantFileReviewIn{
		IdParticipant: pa1.Id,
	})
	tu.AssertErr(t, err)

	out, err := ct.reviewParticipantFile("test.fr", camp.Id, ParticipantFileReviewIn{
		IdParticipant: pa1.Id, IdFile: added.Id.Opt(), Accepted: false, Reason: "xxx",
	})
	tu.AssertNoErr(t, err)
	tu.Assert(t, out.Notif == RejectionMailSent)

	out, err = ct.reviewParticipantFile("test.fr", camp.Id, ParticipantFileReviewIn{
		IdParticipant: pa1.Id, IdFile: added.Id.Opt(), Accepted: true,
	})
	tu.AssertNoErr(t, err)
	tu.Assert(t, out.Notif == NoOp)

	// fiche sanitaire
	err = pr.Fichesanitaire{IdPersonne: pa1.IdPersonne}.Insert(db)
	tu.AssertNoErr(t, err)
	out, err = ct.reviewParticipantFile("test.fr", camp.Id, ParticipantFileReviewIn{
		IdParticipant: pa1.Id, Accepted: false, Reason: "xxx",
	})
	tu.Assert(t, out.Notif == RejectionMailSent)
	tu.AssertNoErr(t, err)
	out, err = ct.reviewParticipantFile("test.fr", camp.Id, ParticipantFileReviewIn{
		IdParticipant: pa1.Id, Accepted: true,
	})
	tu.AssertNoErr(t, err)
	tu.Assert(t, out.Notif == NoOp)

	vaccin, _, err := filesAPI.DemandesVaccinEtCarteId(ct.db)
	tu.AssertNoErr(t, err)
	addedVaccin, err := createFileFor(ct.db, pe1.Id, vaccin.Id)
	tu.AssertNoErr(t, err)
	out, err = ct.reviewParticipantFile("test.fr", camp.Id, ParticipantFileReviewIn{
		IdParticipant: pa1.Id, IdFile: addedVaccin.Id.Opt(), Accepted: true,
	})
	tu.AssertNoErr(t, err)
	tu.Assert(t, out.Notif == CompletionMailSent)
}

func TestUnlockAndSendDocumentsDisabled(t *testing.T) {
	db := tu.NewTestDB(t, "../../migrations/create_1_tables.sql",
		"../../migrations/create_2_json_funcs.sql", "../../migrations/create_3_constraints.sql",
		"../../migrations/init.sql")
	defer db.Remove()

	asso, smtp := loadEnv(t)
	asso.DirecteursSendDocuments = false

	camp, err := cps.Camp{IdTaux: 1}.Insert(db)
	tu.AssertNoErr(t, err)
	personne, err := pr.Personne{Identite: pr.Identite{Mail: "dummy@free.fr", Prenom: "Benoit", Nom: "Dupont"}}.Insert(db)
	tu.AssertNoErr(t, err)
	dossier, err := ds.Dossier{IdTaux: 1, IdResponsable: personne.Id}.Insert(db)
	tu.AssertNoErr(t, err)
	_, err = cps.Participant{IdPersonne: personne.Id, IdCamp: camp.Id, IdDossier: dossier.Id, IdTaux: 1, Statut: cps.Inscrit}.Insert(db)
	tu.AssertNoErr(t, err)

	ct, err := NewController(db.DB, "", "", files.NewFileSystem(os.TempDir()), smtp, asso, config.Immich{})
	tu.AssertNoErr(t, err)

	it, err := ct.unlockAndSendDocuments("localhost:1323", camp.Id)
	tu.AssertNoErr(t, err)
	var progress []backoffice.SendProgress
	for p, err := range it {
		tu.AssertNoErr(t, err)
		progress = append(progress, p)
	}
	tu.Assert(t, len(progress) == 1)
	tu.Assert(t, progress[0].Current == 1 && progress[0].Total == 1)

	updated, err := cps.SelectCamp(db.DB, camp.Id)
	tu.AssertNoErr(t, err)
	tu.Assert(t, updated.DocumentsReady)
}
