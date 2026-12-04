package equipier

import (
	"database/sql"
	"errors"

	"registro/config"
	filesAPI "registro/controllers/files"
	"registro/crypto"
	"registro/immich"
	"registro/logic"
	cps "registro/sql/camps"
	fs "registro/sql/files"
	pr "registro/sql/personnes"
	"registro/sql/shared"
	"registro/utils"

	"github.com/labstack/echo/v5"
)

type Controller struct {
	db *sql.DB

	assoID string
	key    crypto.Encrypter
	files  fs.FileSystem
	immich config.Immich
}

func NewController(db *sql.DB, assoID string, key crypto.Encrypter, files fs.FileSystem, immich config.Immich) *Controller {
	return &Controller{db, assoID, key, files, immich}
}

func (ct *Controller) Load(c *echo.Context) error {
	token := c.QueryParam("token")
	id, err := crypto.DecryptID[cps.IdEquipier](ct.key, token)
	if err != nil {
		return errors.New("Lien invalide.")
	}
	out, err := ct.load(id)
	if err != nil {
		return err
	}
	return c.JSON(200, out)
}

type Camp struct {
	Nom       string
	DateDebut shared.Date
	Duree     int
}

type DemandeEquipier struct {
	Demande     fs.Demande
	Optionnelle bool
	Files       []logic.PublicFile // uploaded by the user
}

type EquipierExt struct {
	Equipier cps.Equipier
	IsAuPair bool

	PersonneBase    pr.PersonneBase
	PersonneDetails pr.Ficheequipier

	Camp Camp

	Demandes []DemandeEquipier
}

func (ct *Controller) load(id cps.IdEquipier) (EquipierExt, error) {
	equipier, err := cps.SelectEquipier(ct.db, id)
	if err != nil {
		return EquipierExt{}, utils.SQLError(err)
	}
	personneBase, err := pr.SelectPersonne(ct.db, equipier.IdPersonne)
	if err != nil {
		return EquipierExt{}, utils.SQLError(err)
	}
	if personneBase.Pays == "" {
		// pre fill for france
		personneBase.Pays = "FR"
	}
	personneDetails, _, err := pr.SelectFicheequipierByIdPersonne(ct.db, equipier.IdPersonne)
	if err != nil {
		return EquipierExt{}, utils.SQLError(err)
	}
	camp, err := cps.SelectCamp(ct.db, equipier.IdCamp)
	if err != nil {
		return EquipierExt{}, utils.SQLError(err)
	}

	links, err := fs.SelectDemandeEquipiersByIdEquipiers(ct.db, id)
	if err != nil {
		return EquipierExt{}, utils.SQLError(err)
	}
	files, demandesM, err := filesAPI.LoadFilesPersonnes(ct.db, ct.key, links.IdDemandes(), equipier.IdPersonne)
	if err != nil {
		return EquipierExt{}, err
	}

	demandes := make([]DemandeEquipier, len(links))
	for i, link := range links {
		demandes[i] = DemandeEquipier{
			Demande:     demandesM[link.IdDemande],
			Optionnelle: link.Optionnelle,
			Files:       files[equipier.IdPersonne][link.IdDemande],
		}
	}

	out := EquipierExt{
		equipier,
		equipier.Roles.IsAuPair(),
		pr.PersonneBase{Identite: personneBase.Identite, SecuriteSociale: personneBase.SecuriteSociale},
		personneDetails,
		Camp{camp.Nom, camp.DateDebut, camp.Duree},
		demandes,
	}
	return out, nil
}

// LoadPhotos loads the album photos data,
// which may be quite slow
func (ct *Controller) LoadPhotos(c *echo.Context) error {
	token := c.QueryParam("token")
	id, err := crypto.DecryptID[cps.IdEquipier](ct.key, token)
	if err != nil {
		return errors.New("Lien invalide.")
	}
	out, err := ct.loadPhotos(id)
	if err != nil {
		return err
	}
	return c.JSON(200, out)
}

type Photos struct {
	HasAlbum bool
	URL      string
}

func (ct *Controller) loadPhotos(id cps.IdEquipier) (Photos, error) {
	equipier, err := cps.SelectEquipier(ct.db, id)
	if err != nil {
		return Photos{}, utils.SQLError(err)
	}
	camp, err := cps.SelectCamp(ct.db, equipier.IdCamp)
	if err != nil {
		return Photos{}, utils.SQLError(err)
	}
	if camp.AlbumID == "" {
		return Photos{}, nil
	}

	api := immich.NewApi(ct.immich)

	album, err := api.LoadAlbum(immich.AlbumID(camp.AlbumID))
	if err != nil {
		return Photos{}, err
	}

	return Photos{HasAlbum: true, URL: album.EquipiersURL}, nil
}

type UpdateIn struct {
	Token string

	PersonneBase    pr.PersonneBase
	PersonneDetails pr.Ficheequipier
	Presence        cps.PresenceOffsets
}

// Update updates the Equipier and the underlying Personne
func (ct *Controller) Update(c *echo.Context) error {
	var args UpdateIn
	if err := c.Bind(&args); err != nil {
		return err
	}

	id, err := crypto.DecryptID[cps.IdEquipier](ct.key, args.Token)
	if err != nil {
		return err
	}

	err = ct.update(id, args)
	if err != nil {
		return err
	}

	return c.NoContent(200)
}

func (ct *Controller) update(id cps.IdEquipier, args UpdateIn) error {
	equipier, err := cps.SelectEquipier(ct.db, id)
	if err != nil {
		return utils.SQLError(err)
	}
	personneBase, err := pr.SelectPersonne(ct.db, equipier.IdPersonne)
	if err != nil {
		return utils.SQLError(err)
	}
	personneDetails, _, err := pr.SelectFicheequipierByIdPersonne(ct.db, equipier.IdPersonne)
	if err != nil {
		return utils.SQLError(err)
	}
	camp, err := cps.SelectCamp(ct.db, equipier.IdCamp)
	if err != nil {
		return utils.SQLError(err)
	}

	// sanitize presence
	if args.Presence.Debut-args.Presence.Fin >= camp.Duree {
		return errors.New("invalid Presence")
	}

	equipier.FormStatus = cps.Answered
	equipier.Presence = args.Presence

	personneBase.Identite = args.PersonneBase.Identite
	personneBase.SecuriteSociale = args.PersonneBase.SecuriteSociale
	personneDetails = args.PersonneDetails
	personneDetails.IdPersonne = equipier.IdPersonne // for new profils

	return utils.InTx(ct.db, func(tx *sql.Tx) error {
		_, err = personneBase.Update(tx)
		if err != nil {
			return err
		}

		err = personneDetails.Delete(tx)
		if err != nil {
			return err
		}
		err = personneDetails.Insert(tx)
		if err != nil {
			return err
		}

		_, err = equipier.Update(tx)
		if err != nil {
			return err
		}
		return nil
	})
}

func (ct *Controller) UpdateCharte(c *echo.Context) error {
	token := c.QueryParam("token")
	id, err := crypto.DecryptID[cps.IdEquipier](ct.key, token)
	if err != nil {
		return err
	}
	accept := utils.QueryParamBool(c, "accept")
	err = ct.updateCharte(id, accept)
	if err != nil {
		return err
	}
	return c.NoContent(200)
}

func (ct *Controller) updateCharte(id cps.IdEquipier, accept bool) error {
	equipier, err := cps.SelectEquipier(ct.db, id)
	if err != nil {
		return utils.SQLError(err)
	}
	equipier.AccepteCharte = sql.NullBool{Valid: true, Bool: accept}
	_, err = equipier.Update(ct.db)
	if err != nil {
		return utils.SQLError(err)
	}
	return nil
}

func (ct *Controller) UploadDocument(c *echo.Context) error {
	token := c.QueryParam("token")
	idEquipier, err := crypto.DecryptID[cps.IdEquipier](ct.key, token)
	if err != nil {
		return err
	}
	idDemande, err := utils.QueryParamInt[fs.IdDemande](c, "idDemande")
	if err != nil {
		return err
	}
	header, err := c.FormFile("document")
	if err != nil {
		return err
	}
	content, filename, err := filesAPI.ReadUpload(header)
	if err != nil {
		return err
	}

	filePub, err := ct.uploadDocument(idEquipier, idDemande, content, filename)
	if err != nil {
		return err
	}

	return c.JSON(200, filePub)
}

func (ct *Controller) uploadDocument(idEquipier cps.IdEquipier, idDemande fs.IdDemande, content []byte, filename string) (logic.PublicFile, error) {
	equipier, err := cps.SelectEquipier(ct.db, idEquipier)
	if err != nil {
		return logic.PublicFile{}, utils.SQLError(err)
	}

	file, err := filesAPI.SaveFileFor(ct.files, ct.db, equipier.IdPersonne, idDemande, content, filename)
	if err != nil {
		return logic.PublicFile{}, err
	}

	return logic.NewPublicFile(ct.key, file), nil
}

func (ct *Controller) DeleteDocument(c *echo.Context) error {
	key := c.QueryParam("key")
	_, err := filesAPI.Delete(ct.db, ct.key, ct.files, key)
	if err != nil {
		return err
	}
	return c.NoContent(200)
}

type SecuriteSocialeIn struct {
	Token string

	// this fields may be edited on the client,
	// and not saved yet in DB
	Sexe            pr.Sexe
	DateNaissance   shared.Date
	SecuriteSociale string
}

// ParseSecuriteSociale loads the album photos data,
// which may be quite slow
func (ct *Controller) ParseSecuriteSociale(c *echo.Context) error {
	if ct.assoID != "acve" { // should not happen
		return c.NoContent(200)
	}

	var args SecuriteSocialeIn
	if err := c.Bind(&args); err != nil {
		return err
	}

	out := ParseSecuriteSociale(args.Sexe, args.DateNaissance.Time(), args.SecuriteSociale)

	return c.JSON(200, out)
}
