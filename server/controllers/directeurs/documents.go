package directeurs

import (
	"database/sql"
	"errors"
	"fmt"
	"iter"
	"slices"

	"registro/config"
	"registro/controllers/backoffice"
	fsAPI "registro/controllers/files"
	"registro/generators/pdfcreator"
	"registro/logic"
	"registro/mails"
	cps "registro/sql/camps"
	ds "registro/sql/dossiers"
	fs "registro/sql/files"
	pr "registro/sql/personnes"
	"registro/utils"

	"github.com/labstack/echo/v5"
)

var errNoDir = errors.New("Aucun directeur n'est déclaré pour ce camp !")

type DocumentsOut struct {
	Ready     bool
	ToShow    cps.DocumentsToShow
	AskedDocs config.AskedDocs
	// false for associations where the Centre sends the documents:
	// unlocking then only notifies the Centre.
	DirecteursSendDocuments bool
	// à télécharger (n'inclut pas la lettre)
	FilesToDownload []logic.PublicFile
	CampDemandes    []DemandeDirecteur
	// indique si une lettre a été généré (au format PDF)
	HasLettre bool
	// public and private
	AvailableDemandes []DemandeDirecteur
}

type DemandeDirecteur struct {
	Demande fs.Demande
	File    logic.PublicFile // valid if Demande.IdFile is non zero
}

func (ct *Controller) DocumentsGet(c *echo.Context) error {
	user := JWTUser(c)
	out, err := ct.getDocuments(user)
	if err != nil {
		return err
	}
	return c.JSON(200, out)
}

func (ct *Controller) getDocuments(id cps.IdCamp) (DocumentsOut, error) {
	camp, err := cps.SelectCamp(ct.db, id)
	if err != nil {
		return DocumentsOut{}, utils.SQLError(err)
	}
	directeur, _, err := ct.findDirecteur(camp.Id)
	if err != nil {
		return DocumentsOut{}, err
	}

	toDownload, err := fs.SelectFileCampsByIdCamps(ct.db, id)
	if err != nil {
		return DocumentsOut{}, utils.SQLError(err)
	}
	availableDemandes, err := fs.SelectAllDemandes(ct.db)
	if err != nil {
		return DocumentsOut{}, utils.SQLError(err)
	}
	// select available demandes
	for id, demande := range availableDemandes {
		isBuiltin := demande.Categorie != 0
		toOther := demande.IdDirecteur.Valid && demande.IdDirecteur.Id != directeur.Id
		// only custom and owned by us
		if isBuiltin || toOther {
			delete(availableDemandes, id)
		}
	}

	links, err := fs.SelectDemandeCampsByIdCamps(ct.db, id)
	if err != nil {
		return DocumentsOut{}, utils.SQLError(err)
	}
	appliedDemandes, err := fs.SelectDemandes(ct.db, links.IdDemandes()...)
	if err != nil {
		return DocumentsOut{}, utils.SQLError(err)
	}
	files, err := fs.SelectFiles(ct.db, slices.Concat(toDownload.IdFiles(), availableDemandes.IdFiles(), appliedDemandes.IdFiles())...)
	if err != nil {
		return DocumentsOut{}, utils.SQLError(err)
	}

	out := DocumentsOut{
		Ready:                   camp.DocumentsReady,
		ToShow:                  camp.DocumentsToShow,
		AskedDocs:               ct.asso.AskedDocs,
		DirecteursSendDocuments: ct.asso.DirecteursSendDocuments,
	}
	for _, link := range toDownload {
		if link.IsLettre {
			out.HasLettre = true
			// special case, not included in the list
			continue
		}
		out.FilesToDownload = append(out.FilesToDownload, logic.NewPublicFile(ct.key, files[link.IdFile]))
	}
	for _, demande := range appliedDemandes {
		item := DemandeDirecteur{Demande: demande}
		if file := demande.IdFile; file.Valid {
			item.File = logic.NewPublicFile(ct.key, files[file.Id])
		}
		out.CampDemandes = append(out.CampDemandes, item)
	}
	for _, demande := range availableDemandes {
		item := DemandeDirecteur{Demande: demande}
		if file := demande.IdFile; file.Valid {
			item.File = logic.NewPublicFile(ct.key, files[file.Id])
		}
		out.AvailableDemandes = append(out.AvailableDemandes, item)
	}

	slices.SortFunc(out.FilesToDownload, func(a, b logic.PublicFile) int { return int(a.Id - b.Id) })
	slices.SortFunc(out.CampDemandes, func(a, b DemandeDirecteur) int { return int(a.Demande.Id - b.Demande.Id) })
	slices.SortFunc(out.AvailableDemandes, func(a, b DemandeDirecteur) int { return int(a.Demande.Id - b.Demande.Id) })

	return out, nil
}

func (ct *Controller) DocumentsUpdateToShow(c *echo.Context) error {
	user := JWTUser(c)

	var args cps.DocumentsToShow
	if err := c.Bind(&args); err != nil {
		return err
	}
	err := ct.updateToShow(user, args)
	if err != nil {
		return err
	}
	return c.NoContent(200)
}

func (ct *Controller) updateToShow(id cps.IdCamp, args cps.DocumentsToShow) error {
	camp, err := cps.SelectCamp(ct.db, id)
	if err != nil {
		return utils.SQLError(err)
	}
	camp.DocumentsToShow = args
	_, err = camp.Update(ct.db)
	if err != nil {
		return utils.SQLError(err)
	}
	return nil
}

func (ct *Controller) DocumentsUploadToDownload(c *echo.Context) error {
	user := JWTUser(c)

	header, err := c.FormFile("document")
	if err != nil {
		return err
	}
	content, filename, err := fsAPI.ReadUpload(header)
	if err != nil {
		return err
	}
	out, err := ct.uploadToDownload(user, content, filename)
	if err != nil {
		return err
	}
	return c.JSON(200, out)
}

func (ct *Controller) uploadToDownload(idCamp cps.IdCamp, content []byte, filename string) (logic.PublicFile, error) {
	var (
		file fs.File
		err  error
	)
	err = utils.InTx(ct.db, func(tx *sql.Tx) error {
		// create a new file, and the associated metadata
		file, err = fs.File{}.Insert(tx)
		if err != nil {
			return err
		}
		err = fs.FileCamp{IdFile: file.Id, IdCamp: idCamp, IsLettre: false}.Insert(tx)
		if err != nil {
			return err
		}
		file, err = fs.UploadFile(ct.files, tx, file, content, filename)
		if err != nil {
			return err
		}
		return nil
	})

	return logic.NewPublicFile(ct.key, file), nil
}

func (ct *Controller) DocumentsDeleteToDownload(c *echo.Context) error {
	key := c.QueryParam("key")
	_, err := fsAPI.Delete(ct.db, ct.key, ct.files, key)
	if err != nil {
		return err
	}
	return c.NoContent(200)
}

// DocumentsApplyDemande applique une demande déjà existante au séjour
func (ct *Controller) DocumentsApplyDemande(c *echo.Context) error {
	user := JWTUser(c)
	idDemande, err := utils.QueryParamInt[fs.IdDemande](c, "idDemande")
	if err != nil {
		return err
	}
	out, err := ct.applyDemande(user, idDemande)
	if err != nil {
		return err
	}
	return c.JSON(200, out)
}

func (ct *Controller) applyDemande(idCamp cps.IdCamp, idDemande fs.IdDemande) (DemandeDirecteur, error) {
	demande, err := fs.SelectDemande(ct.db, idDemande)
	if err != nil {
		return DemandeDirecteur{}, utils.SQLError(err)
	}
	// TODO: we should check if the directeur is allowed to use
	// this demande
	out := DemandeDirecteur{Demande: demande}
	if fi := demande.IdFile; fi.Valid {
		file, err := fs.SelectFile(ct.db, fi.Id)
		if err != nil {
			return DemandeDirecteur{}, utils.SQLError(err)
		}
		out.File = logic.NewPublicFile(ct.key, file)
	}
	err = fs.DemandeCamp{IdCamp: idCamp, IdDemande: idDemande}.Insert(ct.db)
	if err != nil {
		return DemandeDirecteur{}, utils.SQLError(err)
	}
	return out, nil
}

// DocumentsUnapplyDemande remove the link object, not the demande it self
func (ct *Controller) DocumentsUnapplyDemande(c *echo.Context) error {
	user := JWTUser(c)
	idDemande, err := utils.QueryParamInt[fs.IdDemande](c, "idDemande")
	if err != nil {
		return err
	}
	err = ct.unapplyDemande(user, idDemande)
	if err != nil {
		return err
	}
	return c.NoContent(200)
}

func (ct *Controller) unapplyDemande(id cps.IdCamp, idDemande fs.IdDemande) error {
	err := fs.DemandeCamp{IdCamp: id, IdDemande: idDemande}.Delete(ct.db)
	if err != nil {
		return utils.SQLError(err)
	}
	return nil
}

// DocumentsCreateDemande creates a new [Demande], linked to
// the directeur.
// It returns an error if there is no directeur.
func (ct *Controller) DocumentsCreateDemande(c *echo.Context) error {
	user := JWTUser(c)
	out, err := ct.createDemande(user)
	if err != nil {
		return err
	}
	return c.JSON(200, out)
}

func (ct *Controller) createDemande(id cps.IdCamp) (DemandeDirecteur, error) {
	directeur, hasDirecteur, err := ct.findDirecteur(id)
	if err != nil {
		return DemandeDirecteur{}, err
	}
	if !hasDirecteur {
		return DemandeDirecteur{}, errNoDir
	}
	demande, err := fs.Demande{
		IdDirecteur: directeur.Id.Opt(),
		Categorie:   fs.NoBuiltin,
		MaxDocs:     1,
	}.Insert(ct.db)
	if err != nil {
		return DemandeDirecteur{}, utils.SQLError(err)
	}
	return DemandeDirecteur{Demande: demande}, nil
}

func (ct *Controller) DocumentsUpdateDemande(c *echo.Context) error {
	user := JWTUser(c)
	var args fs.Demande
	if err := c.Bind(&args); err != nil {
		return err
	}
	err := ct.updateDemande(user, args)
	if err != nil {
		return err
	}
	return c.NoContent(200)
}

func (ct *Controller) checkDemandeOwner(idCamp cps.IdCamp, idDemande fs.IdDemande) (fs.Demande, error) {
	dir, hasDirecteur, err := ct.findDirecteur(idCamp)
	if err != nil {
		return fs.Demande{}, err
	}
	if !hasDirecteur {
		return fs.Demande{}, errNoDir
	}
	demande, err := fs.SelectDemande(ct.db, idDemande)
	if err != nil {
		return fs.Demande{}, utils.SQLError(err)
	}
	// only allow updates on private, owned [Demande]s
	if !demande.IdDirecteur.Is(dir.Id) {
		return fs.Demande{}, errors.New("access forbidden")
	}
	return demande, nil
}

func (ct *Controller) updateDemande(id cps.IdCamp, args fs.Demande) error {
	demande, err := ct.checkDemandeOwner(id, args.Id)
	if err != nil {
		return err
	}
	demande.Description = args.Description
	demande.MaxDocs = args.MaxDocs
	demande.Nationnalite = args.Nationnalite
	_, err = demande.Update(ct.db)
	if err != nil {
		return utils.SQLError(err)
	}
	return nil
}

// DocumentsDeleteDemande deletes the Demande and all associated files,
// if any.
func (ct *Controller) DocumentsDeleteDemande(c *echo.Context) error {
	user := JWTUser(c)
	id, err := utils.QueryParamInt[fs.IdDemande](c, "idDemande")
	if err != nil {
		return err
	}
	err = ct.deleteDemande(user, id)
	if err != nil {
		return err
	}
	return c.NoContent(200)
}

func (ct *Controller) deleteDemande(user cps.IdCamp, id fs.IdDemande) error {
	demande, err := ct.checkDemandeOwner(user, id)
	if err != nil {
		return err
	}
	links, err := fs.SelectFilePersonnesByIdDemandes(ct.db, demande.Id)
	if err != nil {
		return utils.SQLError(err)
	}
	filesToDelete := links.IdFiles()
	if file := demande.IdFile; file.Valid {
		filesToDelete = append(filesToDelete, file.Id)
	}
	return utils.InTx(ct.db, func(tx *sql.Tx) error {
		_, err = fs.DeleteFilesByIDs(tx, filesToDelete...)
		if err != nil {
			return err
		}
		_, err = fs.DeleteDemandeById(tx, id)
		if err != nil {
			return err
		}
		err = ct.files.Delete(filesToDelete...) // contenu
		if err != nil {
			return err
		}
		return nil
	})
}

func (ct *Controller) DocumentsUploadDemandeFile(c *echo.Context) error {
	user := JWTUser(c)

	idDemande, err := utils.QueryParamInt[fs.IdDemande](c, "idDemande")
	if err != nil {
		return err
	}
	header, err := c.FormFile("document")
	if err != nil {
		return err
	}
	content, filename, err := fsAPI.ReadUpload(header)
	if err != nil {
		return err
	}
	out, err := ct.uploadDemandeFile(user, idDemande, content, filename)
	if err != nil {
		return err
	}
	return c.JSON(200, out)
}

func (ct *Controller) uploadDemandeFile(user cps.IdCamp, idDemande fs.IdDemande, content []byte, filename string) (logic.PublicFile, error) {
	demande, err := ct.checkDemandeOwner(user, idDemande)
	if err != nil {
		return logic.PublicFile{}, err
	}
	var file fs.File
	err = utils.InTx(ct.db, func(tx *sql.Tx) error {
		// create a new file, and the associated metadata
		file, err = fs.File{}.Insert(tx)
		if err != nil {
			return err
		}
		demande.IdFile = file.Id.Opt()
		_, err = demande.Update(tx)
		if err != nil {
			return err
		}
		file, err = fs.UploadFile(ct.files, tx, file, content, filename)
		if err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return logic.PublicFile{}, err
	}

	return logic.NewPublicFile(ct.key, file), nil
}

func (ct *Controller) DocumentsDeleteDemandeFile(c *echo.Context) error {
	key := c.QueryParam("key")
	_, err := fsAPI.Delete(ct.db, ct.key, ct.files, key)
	if err != nil {
		return err
	}
	return c.NoContent(200)
}

// download API

func (ct *Controller) ParticipantsLoadFiles(c *echo.Context) error {
	user := JWTUser(c)
	out, err := ct.loadParticipantsFiles(user)
	if err != nil {
		return err
	}
	return c.JSON(200, out)
}

func (ct *Controller) loadParticipantsFiles(id cps.IdCamp) (fsAPI.ParticipantsFiles, error) {
	loader, err := fsAPI.LoadParticipantsFiles(ct.db, ct.key, []cps.IdCamp{id}, ct.asso.AskedDocs)
	if err != nil {
		return fsAPI.ParticipantsFiles{}, err
	}
	return loader.For(id), nil
}

type ParticipantFileReviewIn struct {
	IdParticipant cps.IdParticipant

	IdFile fs.OptIdFile // If null, this means Fichesanitaire

	Accepted bool
	Reason   string
}

func (ct *Controller) ParticipantsReviewFile(c *echo.Context) error {
	user := JWTUser(c)
	var args ParticipantFileReviewIn
	if err := c.Bind(&args); err != nil {
		return err
	}
	out, err := ct.reviewParticipantFile(c.Request().Host, user, args)
	if err != nil {
		return err
	}
	return c.JSON(200, out)
}

type ReviewFileOut struct {
	Notif ReviewNotif
	Files fsAPI.ParticipantFiles
}

type ReviewNotif uint8

const (
	NoOp ReviewNotif = iota
	RejectionMailSent
	CompletionMailSent
)

func (ct *Controller) reviewParticipantFile(host string, idCamp cps.IdCamp, args ParticipantFileReviewIn) (ReviewFileOut, error) {
	participant, err := cps.SelectParticipant(ct.db, args.IdParticipant)
	if err != nil {
		return ReviewFileOut{}, utils.SQLError(err)
	}
	if participant.IdCamp != idCamp {
		return ReviewFileOut{}, errors.New("inconsistent idParticipant")
	}

	before, err := ct.loadParticipantsFiles(idCamp)
	if err != nil {
		return ReviewFileOut{}, err
	}
	filesBefore := before.GetParticipant(args.IdParticipant)
	wasComplete := filesBefore.IsComplete

	status := pr.FileReviewRejected
	if args.Accepted {
		status = pr.FileReviewValidated
	}
	// handle file or fiche sanitaire
	var docContext mails.DocumentContext
	if args.IdFile.Valid { // "regular" file
		idFile := args.IdFile.Id
		file, idTarget := filesBefore.GetFile(idFile)

		file.ReviewStatus = status
		_, err = file.Update(ct.db)
		if err != nil {
			return ReviewFileOut{}, utils.SQLError(err)
		}
		demande := before.Demandes[idTarget]
		docContext = mails.DocumentContext{DemandeTitle: demande.Title(), FileName: file.NomClient}
	} else { // fiche sanitaire
		filesBefore.Fichesanitaire.ReviewStatus = status
		err = utils.InTx(ct.db, func(tx *sql.Tx) error {
			_, err = pr.DeleteFichesanitairesByIdPersonnes(tx, participant.IdPersonne)
			if err != nil {
				return err
			}
			err = filesBefore.Fichesanitaire.Insert(tx)
			return err
		})
		if err != nil {
			return ReviewFileOut{}, err
		}
		docContext = mails.DocumentContext{IsFicheSanitaire: true}
	}

	after, err := ct.loadParticipantsFiles(idCamp)
	if err != nil {
		return ReviewFileOut{}, err
	}
	filesAfter := after.GetParticipant(args.IdParticipant)
	isComplete := filesAfter.IsComplete

	// notify either on rejection or when a non complete participant is now complet
	var action ReviewNotif
	if !args.Accepted {
		action = RejectionMailSent
	} else if !wasComplete && isComplete {
		action = CompletionMailSent
	}
	if action != NoOp {
		err = ct.sendParticipantFileReviewEmails(host, idCamp, participant, docContext, args.Reason, action)
	}
	return ReviewFileOut{action, filesAfter}, err
}

func (ct *Controller) sendParticipantFileReviewEmails(host string, idCamp cps.IdCamp, participant cps.Participant, context mails.DocumentContext, reason string, action ReviewNotif) error {
	dossier, err := logic.LoadDossier(ct.db, participant.IdDossier)
	if err != nil {
		return err
	}
	responsable := dossier.Responsable()
	participantP := dossier.PersonneFor(participant)
	camp := dossier.Camps()[idCamp]
	mailer := mails.NewMailer(ct.smtp, ct.asso.MailsSettings)

	var ccs []string
	if participantP.Mail != "" && participantP.Mail != responsable.Mail {
		ccs = append(ccs, participantP.Mail)
	}
	if action == RejectionMailSent {
		url := logic.EspacePersoURL(ct.key, host, dossier.Dossier.Id, utils.QP("origine", "document-refuse"))
		html, err := mails.NotifieDocumentRefuse(ct.asso, mails.NewContact(&responsable), camp.Label(), participantP.PrenomN(),
			context, reason, url)
		if err != nil {
			return err
		}
		if err := mailer.SendMail(responsable.Mail, fmt.Sprintf("Document à remplacer - %s", camp.Label()), html, ccs, nil); err != nil {
			return err
		}
	} else if action == CompletionMailSent {
		url := logic.EspacePersoURL(ct.key, host, dossier.Dossier.Id, utils.QP("origine", "documents-valides"))
		html, err := mails.NotifieDocumentsValides(ct.asso, mails.NewContact(&responsable), camp.Label(), participantP.PrenomN(), url)
		if err != nil {
			return err
		}
		if err := mailer.SendMail(responsable.Mail, fmt.Sprintf("Documents validés - %s", camp.Label()), html, ccs, nil); err != nil {
			return err
		}
	}
	return nil
}

// DocumentsStreamFiles télécharge tous les fichiers pour une [Demande],
// dans une archive .ZIP
func (ct *Controller) DocumentsStreamFiles(c *echo.Context) error {
	user := JWTUser(c)
	idDemande, err := utils.QueryParamInt[fs.IdDemande](c, "idDemande")
	if err != nil {
		return err
	}
	files, archiveName, err := ct.selectFilesForDemande(user, idDemande)
	if err != nil {
		return err
	}
	return fsAPI.StreamZip(c.Response(), archiveName, func(yield func(fsAPI.ZipItem, error) bool) {
		for _, file := range files {
			content, err := ct.files.Load(file.file.Id, false)
			if err != nil {
				yield(fsAPI.ZipItem{}, err)
				return
			}
			if !yield(fsAPI.ZipItem{Name: file.zipName(), Content: content}, nil) {
				return
			}
		}
	})
}

type ownedFile struct {
	file  fs.File
	owner pr.Personne
}

// prefix the owner
func (of ownedFile) zipName() string {
	return fmt.Sprintf("%s (%d) %s", of.owner.NOMPrenom(), of.file.Id, of.file.NomClient)
}

func (ct *Controller) selectFilesForDemande(idCamp cps.IdCamp, idDemande fs.IdDemande) ([]ownedFile, string, error) {
	demande, err := fs.SelectDemande(ct.db, idDemande)
	if err != nil {
		return nil, "", utils.SQLError(err)
	}

	// personnes et fichiers
	camp, err := cps.LoadCamp(ct.db, idCamp)
	if err != nil {
		return nil, "", err
	}
	personnes := camp.Personnes(true)
	links, err := fs.SelectFilePersonnesByIdPersonnes(ct.db, personnes.IDs()...)
	if err != nil {
		return nil, "", utils.SQLError(err)
	}
	files, err := fs.SelectFiles(ct.db, links.ByIdDemande()[idDemande].IdFiles()...)
	if err != nil {
		return nil, "", utils.SQLError(err)
	}

	toPersonne := links.ByIdFile()
	out := make([]ownedFile, 0, len(files))
	for id, file := range files {
		idPersonne := toPersonne[id].IdPersonne
		out = append(out, ownedFile{file, personnes[idPersonne]})
	}

	archiveName := fmt.Sprintf("Fichiers %s %s.zip", camp.Camp.Label(), demande.Title())
	return out, archiveName, nil
}

func (ct *Controller) DocumentsDownloadFichesSanitaires(c *echo.Context) error {
	user := JWTUser(c)
	content, name, err := ct.renderFichesSanitaires(user)
	if err != nil {
		return err
	}
	mimeType := fsAPI.SetBlobHeader(c, content, name)
	return c.Blob(200, mimeType, content)
}

// ignore les fiches vides et, sauf si configuré, les participants majeurs
func (ct *Controller) renderFichesSanitaires(idCamp cps.IdCamp) ([]byte, string, error) {
	camp, err := cps.LoadCamp(ct.db, idCamp)
	if err != nil {
		return nil, "", err
	}
	dossiers, err := ds.SelectDossiers(ct.db, camp.IdDossiers(true).Keys()...)
	if err != nil {
		return nil, "", utils.SQLError(err)
	}
	participants := camp.Participants(true)
	personnes := camp.Personnes(true)
	tmp, err := pr.SelectFichesanitairesByIdPersonnes(ct.db, personnes.IDs()...)
	if err != nil {
		return nil, "", utils.SQLError(err)
	}
	fiches := tmp.ByIdPersonne()

	loader, err := fsAPI.LoadDemandes(ct.db, ct.asso.AskedDocs, idCamp)
	if err != nil {
		return nil, "", err
	}

	responsables, err := pr.SelectPersonnes(ct.db, dossiers.IdResponsables()...)
	if err != nil {
		return nil, "", utils.SQLError(err)
	}

	var list []pdfcreator.FicheSanitaire
	for _, part := range participants {
		fiche, hasFiche := fiches[part.Participant.IdPersonne]
		required := loader.ForParticipant(fsAPI.ParticipantDemandesArgs{
			IdCamp:   idCamp,
			AgeCamp:  camp.Camp,
			Personne: part.Personne,
			Statut:   part.Participant.Statut,
		}).FicheSanitaire
		if !hasFiche || !required {
			continue
		}
		dossier := dossiers[part.Participant.IdDossier]
		responsable := responsables[dossier.IdResponsable]
		list = append(list, pdfcreator.FicheSanitaire{
			Personne:         part.Personne.Identite,
			FicheSanitaire:   fiche,
			Responsable:      responsable.Identite,
			IsOwnResponsable: part.Personne.Id == dossier.IdResponsable,
		})
	}
	content, err := pdfcreator.CreateFicheSanitaires(ct.asso, list)
	if err != nil {
		return nil, "", err
	}
	name := fmt.Sprintf("Fiches sanitaires %s.pdf", camp.Camp.Label())
	return content, name, nil
}

func (ct *Controller) ParticipantsRelanceDocuments(c *echo.Context) error {
	var args []cps.IdParticipant
	if err := c.Bind(&args); err != nil {
		return err
	}
	err := ct.relanceDocuments(c.Request().Host, args)
	if err != nil {
		return err
	}
	return c.NoContent(200)
}

func (ct *Controller) relanceDocuments(host string, idParticipants []cps.IdParticipant) error {
	participants, err := cps.SelectParticipants(ct.db, idParticipants...)
	if err != nil {
		return utils.SQLError(err)
	}
	dossiers, err := logic.LoadDossiers(ct.db, participants.IdDossiers())
	if err != nil {
		return err
	}
	pool, err := mails.NewPool(ct.smtp, ct.asso.MailsSettings, nil)
	if err != nil {
		return err
	}
	defer pool.Close()

	for _, participant := range participants {
		dossier := dossiers.For(participant.IdDossier)
		responsable := dossier.Responsable()
		camp := dossier.Camps()[participant.IdCamp]
		personne := dossier.PersonneFor(participant)
		url := logic.EspacePersoURL(ct.key, host, dossier.Dossier.Id, utils.QP("origine", "relance-documents"))

		html, err := mails.RelanceDocuments(ct.asso, mails.NewContact(&responsable), camp.Label(), personne.Prenom, url)
		if err != nil {
			return err
		}
		var ccs []string
		if personne.Mail != "" {
			ccs = append(ccs, personne.Mail)
		}

		err = pool.SendMail(responsable.Mail, "Documents du séjour", html, ccs, nil)
		if err != nil {
			return err
		}
	}
	return nil
}

// Send API

func (ct *Controller) DocumentsUnlock(c *echo.Context) error {
	user := JWTUser(c)

	camp, err := cps.SelectCamp(ct.db, user)
	if err != nil {
		return utils.SQLError(err)
	}
	// always unlock
	camp.DocumentsReady = true
	_, err = camp.Update(ct.db)
	if err != nil {
		return utils.SQLError(err)
	}

	return c.NoContent(200)
}

func (ct *Controller) DocumentsUnlockAndSend(c *echo.Context) error {
	user := JWTUser(c)
	it, err := ct.unlockAndSendDocuments(c.Request().Host, user)
	if err != nil {
		return err
	}
	return utils.StreamJSON(c.Response(), it)
}

// send to every dossier with an inscrit, or just notify the centre
func (ct *Controller) unlockAndSendDocuments(host string, idCamp cps.IdCamp) (iter.Seq2[backoffice.SendProgress, error], error) {
	camp, err := cps.LoadCamp(ct.db, idCamp)
	if err != nil {
		return nil, err
	}

	// unlock
	camp.Camp.DocumentsReady = true
	_, err = camp.Camp.Update(ct.db)
	if err != nil {
		return nil, utils.SQLError(err)
	}

	if !ct.asso.DirecteursSendDocuments {
		// the Centre will send the documents from the backoffice :
		// only notify it that the directeur has finished editing them
		return func(yield func(backoffice.SendProgress, error) bool) {
			err := ct.notifieDocumentsPrets(host, camp.Camp)
			yield(backoffice.SendProgress{Current: 1, Total: 1}, err)
		}, nil
	}

	dossiers := utils.NewSet[ds.IdDossier]()
	for _, part := range camp.Participants(true) {
		dossiers.Add(part.Participant.IdDossier)
	}
	idDossiers := dossiers.Keys()

	return backoffice.SendDocumentsCamp(ct.db, ct.key, ct.asso, ct.smtp, host, backoffice.SendDocumentsCampIn{IdCamp: idCamp, IdDossiers: idDossiers})
}

// notifieDocumentsPrets sends a single mail to the Centre, which is then
// responsible for sending the camp documents from the backoffice.
func (ct *Controller) notifieDocumentsPrets(host string, camp cps.Camp) error {
	url := utils.BuildUrl(host, "/backoffice/inscriptions", utils.QP("tab", "doss"))
	body, err := mails.NotifieDocumentsPrets(ct.asso, camp.Label(), url)
	if err != nil {
		return err
	}
	subject := fmt.Sprintf("Documents du séjour %s à envoyer", camp.Label())
	return mails.NewMailer(ct.smtp, ct.asso.MailsSettings).SendMail(
		ct.asso.ContactMail,
		subject,
		body,
		nil,
		nil,
	)
}
