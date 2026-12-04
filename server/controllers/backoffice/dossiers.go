package backoffice

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"registro/config"
	filesAPI "registro/controllers/files"
	"registro/logic"
	"registro/logic/search"
	"registro/mails"
	cps "registro/sql/camps"
	ds "registro/sql/dossiers"
	evs "registro/sql/events"
	"registro/sql/files"
	in "registro/sql/inscriptions"
	pr "registro/sql/personnes"
	"registro/utils"

	"github.com/labstack/echo/v5"
)

var OffuscateurVirements = newOffuscateur[ds.IdDossier]("IN", 8, 3)

type offuscateur[T ~int64] struct {
	prefix  string
	m, a, b T // m * b > a
}

// newOffuscateur panics if m < 2 or b < 2 or if prefix is empty
func newOffuscateur[T ~int64](prefix string, m, b T) offuscateur[T] {
	if m < 2 || b < 2 || prefix == "" {
		panic("invalid Offuscateur parameters")
	}
	a := m*b - 1
	return offuscateur[T]{prefix, m, a, b}
}

func (o offuscateur[T]) Mask(id T) string {
	v := (id+o.b)*o.m - o.a
	return fmt.Sprintf("%s%04d", o.prefix, v)
}

func (o offuscateur[T]) Unmask(code string) (id T, ok bool) {
	noPrefix := strings.TrimPrefix(code, o.prefix)
	if len(noPrefix) == len(code) {
		return 0, false
	}
	entry, err := strconv.ParseInt(noPrefix, 10, 64)
	if err != nil {
		return 0, false
	}
	a := T(entry) + o.a
	if a%o.m != 0 {
		return 0, false
	}
	return a/o.m - o.b, true
}

type QueryAttente uint8

const (
	EmptyQA         QueryAttente = iota // Indifférent
	AvecAttente                         // Avec liste d'attente
	AvecInscrits                        // Avec inscrits
	AvecAttenteOnly                     // Seulement avec liste d'attente
)

// Flag
type QueryReglement uint8

const (
	EmptyQR QueryReglement = 0               // Indifférent
	Zero    QueryReglement = 1 << (iota - 1) // Non commencé
	Partiel                                  // En cours
	Total                                    // Complété
)

func (qr QueryReglement) match(statut logic.StatutPaiement) bool {
	var flag QueryReglement = 1 << (statut - 1)
	return qr&flag != 0
}

// The zero value defaults to returning everything
type SearchDossierIn struct {
	Pattern           string // Responsable et participants
	IdCamp            evs.OptIdCamp
	Attente           QueryAttente
	Reglement         QueryReglement
	SortByNewMessages bool
	OnlyFondSoutien   bool
	OnlyNotifications bool
}

type SearchDossierOut struct {
	Dossiers []DossierHeader // passing the query
	Total    int             // all dossiers in the DB, not just passing the query
}

// DossiersSearch returns a list of [Dossier] headers
// matching the given query, sorted by activity time (defined by the messages)
func (ct *Controller) DossiersSearch(c *echo.Context) error {
	_, isFondSoutien := JWTUser(c)
	var args SearchDossierIn
	if err := c.Bind(&args); err != nil {
		return err
	}
	out, err := ct.searchDossiers(args, isFondSoutien)
	if err != nil {
		return err
	}
	return c.JSON(200, out)
}

type DossierHeader struct {
	Id            ds.IdDossier
	Responsable   string
	Participants  string
	NewMessages   int
	Notifications int // fichiers à valider (justificatifs et attestation QF)
}

func newDossierHeader(dossier logic.Dossier, isFondSoutien bool, notifications int) DossierHeader {
	return DossierHeader{
		Id:            dossier.Dossier.Id,
		Responsable:   dossier.Responsable().PrenomNOM(),
		Participants:  dossier.ParticipantsLabels(),
		NewMessages:   len(dossier.Events.UnreadMessagesFor(isFondSoutien)),
		Notifications: notifications,
	}
}

const byIdPrefix = "id:"

// isIdQuery tries for the special Virement label or an Id pattern
func isIdQuery(pattern string) (ds.IdDossier, bool) {
	pattern = strings.TrimSpace(pattern)
	idDossier, isVirementLabel := OffuscateurVirements.Unmask(pattern)
	if isVirementLabel {
		return idDossier, true
	}
	if after, ok := strings.CutPrefix(strings.ToLower(pattern), byIdPrefix); ok {
		id, err := strconv.ParseInt(after, 10, 64)
		if err == nil {
			return ds.IdDossier(id), true
		}
	}
	return 0, false
}

func loadAndFilter(db ds.DB, query SearchDossierIn) ([]logic.DossierFinance, int, error) {
	dossiers, err := ds.SelectAllDossiers(db)
	if err != nil {
		return nil, 0, utils.SQLError(err)
	}
	allDossiersCount := len(dossiers)

	if idDossier, isId := isIdQuery(query.Pattern); isId {
		if dossier, has := dossiers[idDossier]; has {
			dossiers = ds.Dossiers{idDossier: dossier}
			query = SearchDossierIn{} // reset the query to force the match
		}
	}

	ids := dossiers.IDs()

	data, err := logic.LoadDossiersFinances(db, ids...)
	if err != nil {
		return nil, 0, err
	}

	queryText := search.NewQuery(query.Pattern)

	var filtered []logic.DossierFinance
	for _, id := range ids {
		dossier := data.For(id)
		if match(dossier, queryText, query.IdCamp, query.Attente, query.Reglement, query.OnlyFondSoutien, query.OnlyNotifications) {
			filtered = append(filtered, dossier)
		}
	}

	return filtered, allDossiersCount, nil
}

func (ct *Controller) searchDossiers(query SearchDossierIn, isFondSoutien bool) (SearchDossierOut, error) {
	filtered, totalCount, err := loadAndFilter(ct.db, query)
	if err != nil {
		return SearchDossierOut{}, err
	}

	// sort by messages time
	slices.SortFunc(filtered, func(a, b logic.DossierFinance) int { return a.LastEventTime().Compare(b.LastEventTime()) })

	if query.SortByNewMessages {
		slices.SortStableFunc(filtered, func(a, b logic.DossierFinance) int {
			return len(b.Events.UnreadMessagesFor(isFondSoutien)) - len(a.Events.UnreadMessagesFor(isFondSoutien))
		})
	}

	// paginate and return the headers only
	const maxCount = 40
	if len(filtered) > maxCount {
		filtered = filtered[:maxCount]
	}
	out := make([]DossierHeader, len(filtered))
	for i, v := range filtered {
		out[i] = newDossierHeader(v.Dossier, isFondSoutien, v.FilesToValidate())
	}
	return SearchDossierOut{out, totalCount}, nil
}

func match(dossier logic.DossierFinance,
	text search.Query, idCamp evs.OptIdCamp, attente QueryAttente, reglement QueryReglement,
	onlyFondSoutien bool, onlyNotifications bool,
) bool {
	// critère fonds de soutien
	if onlyFondSoutien {
		if !dossier.Dossier.Dossier.DemandeFondSoutien {
			return false
		}
	}

	// critère notifications
	if onlyNotifications && dossier.FilesToValidate() == 0 {
		return false
	}

	// critère camp
	if idCamp.Valid {
		_, hasCamp := dossier.Camps()[idCamp.Id]
		if !hasCamp {
			return false
		}
	}

	// critère texte
	matchText := slices.ContainsFunc(dossier.Personnes(), text.Match)
	if !matchText {
		return false
	}

	// critère liste d'attente
	if attente != EmptyQA {
		var (
			hasAtLeastOneAttente, hasAtLeastOneInscrit = false, false
			hasAllAttente                              = true
		)
		for _, part := range dossier.Participants {
			// ignore les participants en dehors du séjour sélectionné
			if idCamp.Valid && idCamp.Id != part.IdCamp {
				continue
			}
			if part.Statut == cps.Inscrit {
				hasAtLeastOneInscrit = true
				hasAllAttente = false
			} else {
				hasAtLeastOneAttente = true
			}
		}
		switch attente {
		case AvecAttente:
			if !hasAtLeastOneAttente {
				return false
			}
		case AvecInscrits:
			if !hasAtLeastOneInscrit {
				return false
			}
		case AvecAttenteOnly:
			if !hasAllAttente {
				return false
			}
		}
	}

	// critère financier
	if reglement != EmptyQR {
		statut := dossier.Bilan().StatutPaiement()
		if !reglement.match(statut) {
			return false
		}
	}

	// we have a match !
	return true
}

func (ct *Controller) DossiersLoad(c *echo.Context) error {
	id, err := utils.QueryParamInt[ds.IdDossier](c, "id")
	if err != nil {
		return err
	}
	out, err := ct.loadDossier(c.Request().Host, id)
	if err != nil {
		return err
	}
	return c.JSON(200, out)
}

type DossierDetails struct {
	Dossier        logic.DossierExt
	EspacepersoURL string
	VirementCode   string
	// also displayed in espace perso
	// name, IBAN
	BankAccounts []config.BankAccount

	// Résultat de la détection automatique de l'attestation de quotient familial.
	QuotientFamilialDetection QuotientFamilialDetection
}

func (ct *Controller) loadDossier(host string, id ds.IdDossier) (DossierDetails, error) {
	dossier, err := logic.LoadDossiersFinance(ct.db, id)
	if err != nil {
		return DossierDetails{}, err
	}
	url := logic.EspacePersoURL(ct.key, host, id)
	virement := OffuscateurVirements.Mask(id)
	accounts := ct.asso.BankAccounts
	published := dossier.Publish(ct.key, ct.asso.AcomptePercent)
	return DossierDetails{
		Dossier:                   published,
		EspacepersoURL:            url,
		VirementCode:              virement,
		BankAccounts:              accounts,
		QuotientFamilialDetection: detectQuotientFamilial(published, ct.files),
	}, nil
}

func (ct *Controller) DossiersCreate(c *echo.Context) error {
	idR, err := utils.QueryParamInt[pr.IdPersonne](c, "idResponsable")
	if err != nil {
		return err
	}
	out, err := ct.createDossier(idR)
	if err != nil {
		return err
	}
	return c.JSON(200, out)
}

func (ct *Controller) createDossier(idResponsable pr.IdPersonne) (DossierHeader, error) {
	responsable, err := pr.SelectPersonne(ct.db, idResponsable)
	if err != nil {
		return DossierHeader{}, err
	}
	dossier, err := ds.Dossier{
		IdTaux: 1, IdResponsable: responsable.Id, MomentInscription: time.Now().Truncate(time.Second),
		PartageAdressesOK: true,
	}.Insert(ct.db)
	if err != nil {
		return DossierHeader{}, err
	}
	return DossierHeader{Id: dossier.Id, Responsable: responsable.PrenomNOM()}, nil
}

func (ct *Controller) DossiersUpdate(c *echo.Context) error {
	var args ds.Dossier
	if err := c.Bind(&args); err != nil {
		return err
	}
	type DossiersUpdateOut struct {
		Responsable string
	}
	out, err := ct.updateDossier(args)
	if err != nil {
		return err
	}
	return c.JSON(200, DossiersUpdateOut{out})
}

// returns the Responsable
func (ct *Controller) updateDossier(args ds.Dossier) (string, error) {
	current, err := ds.SelectDossier(ct.db, args.Id)
	if err != nil {
		return "", utils.SQLError(err)
	}
	responsable, err := pr.SelectPersonne(ct.db, args.IdResponsable)
	if err != nil {
		return "", utils.SQLError(err)
	}

	current.IdResponsable = args.IdResponsable
	current.CopiesMails = args.CopiesMails
	current.PartageAdressesOK = args.PartageAdressesOK
	current.DemandeFondSoutien = args.DemandeFondSoutien
	_, err = current.Update(ct.db)
	if err != nil {
		return "", utils.SQLError(err)
	}

	return responsable.PrenomNOM(), nil
}

func (ct *Controller) DossiersDelete(c *echo.Context) error {
	id, err := utils.QueryParamInt[ds.IdDossier](c, "id")
	if err != nil {
		return err
	}
	err = ct.deleteDossier(id)
	if err != nil {
		return err
	}
	return c.NoContent(200)
}

func (ct *Controller) deleteDossier(id ds.IdDossier) error {
	data, err := logic.LoadDossier(ct.db, id)
	if err != nil {
		return err
	}
	// garbage collect temporary personnes
	toDelete := make(utils.Set[pr.IdPersonne])
	for _, pers := range data.Personnes() {
		if pers.IsTemp {
			toDelete.Add(pers.Id)
		}
	}
	// also cleanup aides files, including those still waiting for an aide;
	// the other items will cascade
	links, err := files.SelectFileAidesByIdParticipants(ct.db, data.Participants.IDs()...)
	if err != nil {
		return utils.SQLError(err)
	}

	return utils.InTx(ct.db, func(tx *sql.Tx) error {
		deleted, err := files.DeleteFilesByIDs(tx, links.IdFiles()...)
		if err != nil {
			return err
		}
		err = ct.files.Delete(deleted...)
		if err != nil {
			return err
		}

		_, err = ds.DeleteDossierById(tx, id)
		if err != nil {
			return err
		}
		for id := range toDelete {
			_, err = pr.DeletePersonneById(tx, id)
			if err != nil {
				return err
			}
		}
		return nil
	})
}

// gestion des aides

func (ct *Controller) StructureaidesGet(c *echo.Context) error {
	out, err := cps.SelectAllStructureaides(ct.db)
	if err != nil {
		return err
	}
	return c.JSON(200, out)
}

func (ct *Controller) StructureaideCreate(c *echo.Context) error {
	out, err := cps.Structureaide{}.Insert(ct.db)
	if err != nil {
		return utils.SQLError(err)
	}
	return c.JSON(200, out)
}

func (ct *Controller) StructureaideUpdate(c *echo.Context) error {
	var args cps.Structureaide
	if err := c.Bind(&args); err != nil {
		return err
	}
	_, err := args.Update(ct.db)
	if err != nil {
		return utils.SQLError(err)
	}
	return c.NoContent(200)
}

// return an error if aide are already declared
func (ct *Controller) StructureaideDelete(c *echo.Context) error {
	id, err := utils.QueryParamInt[cps.IdStructureaide](c, "id")
	if err != nil {
		return err
	}
	err = ct.deleteStructureaide(id)
	if err != nil {
		return err
	}
	return c.NoContent(200)
}

func (ct *Controller) deleteStructureaide(id cps.IdStructureaide) error {
	aides, err := cps.SelectAidesByIdStructureaides(ct.db, id)
	if err != nil {
		return utils.SQLError(err)
	}
	if len(aides) != 0 {
		return errors.New("Des aides sont encore rattachées à cette structure.")
	}
	_, err = cps.DeleteStructureaideById(ct.db, id)
	if err != nil {
		return utils.SQLError(err)
	}
	return nil
}

type AidesCreateIn struct {
	IdParticipant cps.IdParticipant
	IdStructure   cps.IdStructureaide
}

func (ct *Controller) AidesCreate(c *echo.Context) error {
	var args AidesCreateIn
	if err := c.Bind(&args); err != nil {
		return err
	}
	out, err := ct.createAide(args)
	if err != nil {
		return err
	}
	return c.JSON(200, out)
}

func (ct *Controller) createAide(args AidesCreateIn) (cps.Aide, error) {
	var out cps.Aide
	err := utils.InTx(ct.db, func(tx *sql.Tx) error {
		if _, found, err := cps.SelectAideByIdParticipant(tx, args.IdParticipant); err != nil {
			return err
		} else if found {
			return errors.New("Ce participant a déjà une aide.")
		}
		aide, err := cps.Aide{IdParticipant: args.IdParticipant, IdStructureaide: args.IdStructure}.Insert(tx)
		if err != nil {
			return err
		}
		out = aide

		// le justificatif téléversé par les parents est rattaché à l'aide
		return attachAideJustificatif(tx, aide.Id, args.IdParticipant)
	})
	if err != nil {
		return out, utils.SQLError(err)
	}
	return out, nil
}

// attachAideJustificatif rattache le justificatif en attente d'un participant
// à l'aide venant d'être créée. Le lien existant est supprimé puis réinserré
// avec l'IdAide, en deux étapes dans la même transaction.
// Le fichier associé est aussi validé : on considère qu'on ne peut pas
// créer une aide sans avoir validé la pièce justificative
func attachAideJustificatif(tx *sql.Tx, idAide cps.IdAide, idParticipant cps.IdParticipant) error {
	link, found, err := files.SelectFileAideByIdParticipant(tx, idParticipant)
	if err != nil {
		return err
	}
	if !found {
		return nil
	}

	file, err := files.SelectFile(tx, link.IdFile)
	if err != nil {
		return err
	}
	file.ReviewStatus = pr.FileReviewValidated
	_, err = file.Update(tx)
	if err != nil {
		return err
	}

	if _, err := files.DeleteFileAidesByIdFiles(tx, link.IdFile); err != nil {
		return err
	}
	return files.FileAide{
		IdFile:        link.IdFile,
		IdParticipant: link.IdParticipant,
		IdAide:        idAide.Opt(),
	}.Insert(tx)
}

func (ct *Controller) AidesUpdate(c *echo.Context) error {
	var args cps.Aide
	if err := c.Bind(&args); err != nil {
		return err
	}
	err := ct.updateAide(args)
	if err != nil {
		return err
	}
	return c.NoContent(200)
}

func (ct *Controller) updateAide(args cps.Aide) error {
	current, err := cps.SelectAide(ct.db, args.Id)
	if err != nil {
		return utils.SQLError(err)
	}

	participant, err := cps.SelectParticipant(ct.db, current.IdParticipant)
	if err != nil {
		return utils.SQLError(err)
	}
	if err := checkCurrency(ct.db, participant.IdTaux, args.Valeur.Currency); err != nil {
		return err
	}

	current.IdStructureaide = args.IdStructureaide
	current.Valeur = args.Valeur
	current.ParJour = args.ParJour
	current.NbJoursMax = args.NbJoursMax
	_, err = current.Update(ct.db)
	if err != nil {
		return utils.SQLError(err)
	}
	return nil
}

func (ct *Controller) AidesJustificatifUpload(c *echo.Context) error {
	id, err := utils.QueryParamInt[cps.IdAide](c, "idAide")
	if err != nil {
		return err
	}
	fileHeader, err := c.FormFile("file")
	if err != nil {
		return err
	}
	content, name, err := filesAPI.ReadUpload(fileHeader)
	if err != nil {
		return err
	}
	out, err := ct.uploadAideJustificatif(id, content, name)
	if err != nil {
		return err
	}
	return c.JSON(200, out)
}

// uploadJustificatif create or update the link table
func (ct *Controller) uploadAideJustificatif(idAide cps.IdAide, content []byte, filename string) (logic.PublicFile, error) {
	aide, err := cps.SelectAide(ct.db, idAide)
	if err != nil {
		return logic.PublicFile{}, utils.SQLError(err)
	}
	item, found, err := files.SelectFileAideByIdAide(ct.db, idAide)
	if err != nil {
		return logic.PublicFile{}, utils.SQLError(err)
	}
	var (
		out  logic.PublicFile
		file files.File
	)
	err = utils.InTx(ct.db, func(tx *sql.Tx) error {
		if !found { // create one file and a link
			file, err = files.File{}.Insert(tx)
			if err != nil {
				return err
			}
			err = files.FileAide{IdFile: file.Id, IdParticipant: aide.IdParticipant, IdAide: idAide.Opt()}.Insert(tx)
			if err != nil {
				return err
			}
		} else { // reload the metadata, in particular the review status
			file, err = files.SelectFile(tx, item.IdFile)
			if err != nil {
				return err
			}
		}
		file, err = files.UploadFile(ct.files, tx, file, content, filename)
		if err != nil {
			return err
		}
		out = logic.NewPublicFile(ct.key, file)
		return nil
	})

	return out, err
}

func (ct *Controller) AidesJustificatifDelete(c *echo.Context) error {
	id, err := utils.QueryParamInt[cps.IdAide](c, "idAide")
	if err != nil {
		return err
	}
	err = ct.deleteAideJustificatif(id)
	if err != nil {
		return err
	}
	return c.NoContent(200)
}

func (ct *Controller) deleteAideJustificatif(id cps.IdAide) error {
	return utils.InTx(ct.db, func(tx *sql.Tx) error {
		links, err := files.DeleteFileAidesByIdAides(tx, id)
		if err != nil {
			return err
		}
		deleted, err := files.DeleteFilesByIDs(tx, links.IdFiles()...)
		if err != nil {
			return err
		}
		err = ct.files.Delete(deleted...)
		if err != nil {
			return err
		}

		return nil
	})
}

func (ct *Controller) AidesDelete(c *echo.Context) error {
	id, err := utils.QueryParamInt[cps.IdAide](c, "id")
	if err != nil {
		return err
	}
	err = ct.deleteAide(id)
	if err != nil {
		return err
	}
	return c.NoContent(200)
}

// returns the dossier the [Aide] was linked
func (ct *Controller) deleteAide(id cps.IdAide) error {
	var toDelete []files.IdFile
	err := utils.InTx(ct.db, func(tx *sql.Tx) error {
		// remove associated documents
		links, err := files.DeleteFileAidesByIdAides(tx, id)
		if err != nil {
			return err
		}
		toDelete, err = files.DeleteFilesByIDs(tx, links.IdFiles()...)
		if err != nil {
			return err
		}
		_, err = cps.DeleteAideById(tx, id)
		if err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return err
	}
	err = ct.files.Delete(toDelete...)
	if err != nil {
		return err
	}
	return nil
}

func (ct *Controller) PaiementsCreate(c *echo.Context) error {
	_, isFondSoutien := JWTUser(c)

	idDossier, err := utils.QueryParamInt[ds.IdDossier](c, "idDossier")
	if err != nil {
		return err
	}
	out, err := ct.createPaiement(isFondSoutien, idDossier)
	if err != nil {
		return err
	}
	return c.JSON(200, out)
}

func (ct *Controller) createPaiement(isFondSoutien bool, idDossier ds.IdDossier) (ds.Paiement, error) {
	// by default, fill with the responsable ...
	_, personne, err := dossierAndResp(ct.db, idDossier)
	if err != nil {
		return ds.Paiement{}, err
	}
	payeur := personne.NOMPrenom()
	mode := ds.Cheque
	if isFondSoutien {
		payeur = ds.PayeurFondSoutien
		mode = ds.Virement
	}

	out, err := ds.Paiement{
		IdDossier: idDossier,
		Time:      time.Now().Truncate(time.Second),
		Mode:      mode,
		Payeur:    payeur,
	}.Insert(ct.db)
	if err != nil {
		return out, utils.SQLError(err)
	}
	return out, nil
}

func (ct *Controller) PaiementsUpdate(c *echo.Context) error {
	var args ds.Paiement
	if err := c.Bind(&args); err != nil {
		return err
	}
	err := ct.updatePaiement(args)
	if err != nil {
		return err
	}
	return c.NoContent(200)
}

// ensure the currency is supported by the taux
func checkCurrency(db ds.DB, idTaux ds.IdTaux, currency ds.Currency) error {
	taux, err := ds.SelectTaux(db, idTaux)
	if err != nil {
		return utils.SQLError(err)
	}
	if !taux.Has(currency) {
		return errors.New("Montant.Currency unsupported by Taux")
	}
	return nil
}

func (ct *Controller) updatePaiement(args ds.Paiement) error {
	current, err := ds.SelectPaiement(ct.db, args.Id)
	if err != nil {
		return utils.SQLError(err)
	}

	// check that currency is acceptable
	dossier, err := ds.SelectDossier(ct.db, current.IdDossier)
	if err != nil {
		return utils.SQLError(err)
	}
	if err := checkCurrency(ct.db, dossier.IdTaux, args.Montant.Currency); err != nil {
		return err
	}

	// enforce private fields
	args.IdDossier = current.IdDossier
	_, err = args.Update(ct.db)
	if err != nil {
		return utils.SQLError(err)
	}
	return nil
}

func (ct *Controller) PaiementsDelete(c *echo.Context) error {
	id, err := utils.QueryParamInt[ds.IdPaiement](c, "id")
	if err != nil {
		return err
	}
	_, err = ds.DeletePaiementById(ct.db, id)
	if err != nil {
		return utils.SQLError(err)
	}
	return c.NoContent(200)
}

type DossiersMergeIn struct {
	From    ds.IdDossier // dossier à fusionner
	To      ds.IdDossier // destination
	Notifie bool         // si oui, notifie par mail du changement d'espace perso
}

// DossiersMerge redirige les participants, paiements et messages
// d'un dossier vers un autre, avant de supprimer le dossier
// maintenant vide.
// Un mail de notification au responsable du dossier supprimé peut être envoyé.
func (ct *Controller) DossiersMerge(c *echo.Context) error {
	var args DossiersMergeIn
	if err := c.Bind(&args); err != nil {
		return err
	}
	err := ct.mergeDossier(c.Request().Host, args)
	if err != nil {
		return err
	}
	return c.NoContent(200)
}

func (ct *Controller) mergeDossier(host string, args DossiersMergeIn) error {
	from, err := ds.SelectDossier(ct.db, args.From)
	if err != nil {
		return utils.SQLError(err)
	}
	fromResp, err := pr.SelectPersonne(ct.db, from.IdResponsable)
	if err != nil {
		return utils.SQLError(err)
	}

	return utils.InTx(ct.db, func(tx *sql.Tx) error {
		err = ds.SwitchPaiementDossier(tx, args.To, from.Id)
		if err != nil {
			return err
		}
		err = evs.SwitchValidationAndMessageDossier(tx, args.To, from.Id)
		if err != nil {
			return err
		}
		err = cps.SwitchParticipantDossier(tx, args.To, from.Id)
		if err != nil {
			return err
		}
		// also redirect inscription confirmation column
		err = in.SwitchInscriptionDossier(tx, args.To.Opt(), args.From.Opt())
		if err != nil {
			return err
		}

		// now delete the empty dossier
		_, err = ds.DeleteDossierById(tx, from.Id)
		if err != nil {
			return err
		}

		if args.Notifie {
			url := logic.EspacePersoURL(ct.key, host, args.To)
			html, err := mails.NotifieFusionDossier(ct.asso, mails.NewContact(&fromResp), url)
			if err != nil {
				return err
			}
			err = mails.NewMailer(ct.smtp, ct.asso.MailsSettings).SendMail(fromResp.Mail,
				"Fusion de dossier", html, from.CopiesMails, nil)
			if err != nil {
				return err
			}
		}

		return nil
	})
}

func (ct *Controller) DossierSolde(c *echo.Context) error {
	id, err := utils.QueryParamInt[ds.IdDossier](c, "id")
	if err != nil {
		return err
	}
	err = ct.soldeDossier(id)
	if err != nil {
		return err
	}
	return c.NoContent(200)
}

func oneInscrit(d logic.Dossier) (cps.Participant, bool) {
	for _, part := range d.Participants {
		if part.Statut == cps.Inscrit {
			return part, true
		}
	}
	return cps.Participant{}, false
}

// adjust special remise to sold the invoice out
func (ct *Controller) soldeDossier(id ds.IdDossier) error {
	dossier, err := logic.LoadDossiersFinance(ct.db, id)
	if err != nil {
		return err
	}
	// attribute all the remise to one inscrit
	// be careful with Currency : it may not match
	part, ok := oneInscrit(dossier.Dossier)
	if !ok {
		return errors.New("le dossier ne contient aucun inscrit")
	}
	// reset the remise speciale, if any
	part.Remises.Speciale = ds.Montant{}
	dossier.Participants[part.Id] = part

	toPay := dossier.Bilan().ApresPaiement()
	part.Remises.Speciale = toPay
	_, err = part.Update(ct.db)
	if err != nil {
		return utils.SQLError(err)
	}
	return nil
}

type RemisesHintIn struct {
	IdCamps []cps.IdCamp
}

func (ct *Controller) DossiersRemisesHint(c *echo.Context) error {
	var args RemisesHintIn
	if err := c.Bind(&args); err != nil {
		return err
	}
	out, err := ct.estimeRemises(ct.db, args.IdCamps)
	if err != nil {
		return err
	}
	return c.JSON(200, out)
}

type InscritHeader struct {
	Id       cps.IdParticipant
	Personne string
	Camp     string
}

type EquipierHeader struct {
	Id       cps.IdEquipier
	Personne string
	Camp     string
}

type RemisesHint struct {
	IdParticipant  cps.IdParticipant
	Personne       string
	Camp           string
	Actual         cps.Remises
	Hint           cps.Remises // Hint.Speciale is ignored
	AutresInscrits []InscritHeader
	Equipiers      []EquipierHeader
}

// skipExisting wheter or not we return the participant with non zero Remises
func estimeRemises(loader cps.CampsData, dossiers logic.Dossiers, equipiers cps.Equipiers, equipiersPersonnes pr.Personnes, hints config.RemisesHints,
	skipExisting bool,
) []RemisesHint {
	camps := loader.Camps

	// on identifie un inscrit membre de la même famille s'il a
	// le même nom de famille et la même ville (au sens du responsable)
	type famille struct {
		nom, ville string // normalized
	}
	type inscritFamille struct {
		inscrit  cps.Participant
		personne string
		camp     string
		famille  famille
	}

	// to avoid quadratic complexity, build a crible
	cribleEquipiers := make(map[famille][]EquipierHeader)
	for _, equipier := range equipiers {
		personne := equipiersPersonnes[equipier.IdPersonne]
		// restrict to >= 18 ans to avoid brother
		if personne.Age() < 18 {
			continue
		}
		nom := search.Normalize(personne.Nom)
		ville := search.Normalize(personne.Ville)
		fam := famille{nom, ville}
		eq := EquipierHeader{equipier.Id, personne.PrenomNOM(), camps[equipier.IdCamp].Label()}
		cribleEquipiers[fam] = append(cribleEquipiers[fam], eq)
	}
	cribleInscrits := make(map[famille][]InscritHeader) // nombre d'inscrits
	var inscritsFamille []inscritFamille                // avoid computing it twice
	for _, camp := range camps {
		campL := camp.Label()
		inscrits := loader.For(camp.Id).Participants(true)
		for _, inscrit := range inscrits {
			personne := inscrit.Personne.PrenomNOM()
			dossier := dossiers.For(inscrit.Participant.IdDossier)
			nom := search.Normalize(inscrit.Personne.Nom)
			ville := search.Normalize(dossier.Responsable().Ville)
			fam := famille{nom, ville}
			insc := InscritHeader{inscrit.Participant.Id, personne, campL}
			cribleInscrits[fam] = append(cribleInscrits[fam], insc)
			inscritsFamille = append(inscritsFamille, inscritFamille{inscrit.Participant, personne, campL, fam})
		}
	}

	// eventually compute the remises
	var out []RemisesHint
	for _, inscrit := range inscritsFamille {
		currentRemise := inscrit.inscrit.Remises
		// skip already applicated remises
		if hasRemise := currentRemise != (cps.Remises{}); skipExisting && hasRemise {
			continue
		}
		hint := RemisesHint{
			IdParticipant: inscrit.inscrit.Id, Personne: inscrit.personne,
			Camp: inscrit.camp, Actual: currentRemise,
		}
		if autres := cribleInscrits[inscrit.famille]; len(autres) >= 2 {
			hint.Hint.Famille = hints.Famille
			hint.AutresInscrits = autres
		}
		if equipiers := cribleEquipiers[inscrit.famille]; len(equipiers) != 0 {
			hint.Hint.Equipiers = hints.Equipier
			hint.Equipiers = equipiers
		}
		if hint.Hint.Famille+hint.Hint.Equipiers != 0 {
			out = append(out, hint)
		}
	}

	// out is already grouped by camp
	slices.SortStableFunc(out, func(a, b RemisesHint) int { return int(a.IdParticipant - b.IdParticipant) })

	return out
}

func (ct *Controller) estimeRemises(db *sql.DB, ids []cps.IdCamp) ([]RemisesHint, error) {
	// load participants and dossiers
	loader, err := cps.LoadCamps(db, ids)
	if err != nil {
		return nil, err
	}

	dossiers, err := logic.LoadDossiers(db, loader.IdDossiers())
	if err != nil {
		return nil, err
	}

	// load equipiers
	equipiers, equipiersP, _, err := cps.LoadEquipiersByCamps(db, ids...)
	if err != nil {
		return nil, utils.SQLError(err)
	}

	hints := ct.asso.RemisesHints
	return estimeRemises(loader, dossiers, equipiers, equipiersP, hints, true), nil
}

func (ct *Controller) DossiersApplyRemisesHints(c *echo.Context) error {
	var args []RemisesHint
	if err := c.Bind(&args); err != nil {
		return err
	}
	err := ct.applyRemises(args)
	if err != nil {
		return err
	}
	return c.NoContent(200)
}

func (ct *Controller) applyRemises(args []RemisesHint) error {
	ids := make([]cps.IdParticipant, len(args))
	for i, arg := range args {
		ids[i] = arg.IdParticipant
	}
	participants, err := cps.SelectParticipants(ct.db, ids...)
	if err != nil {
		return utils.SQLError(err)
	}

	return utils.InTx(ct.db, func(tx *sql.Tx) error {
		for _, arg := range args {
			participant := participants[arg.IdParticipant]
			// only update the two fields we set in [estimeRemises]
			participant.Remises.Famille = arg.Hint.Famille
			participant.Remises.Equipiers = arg.Hint.Equipiers
			_, err = participant.Update(tx)
			if err != nil {
				return err
			}
		}
		return nil
	})
}
