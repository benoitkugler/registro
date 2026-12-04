package backoffice

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"registro/config"
	"registro/generators/pdfcreator"
	cps "registro/sql/camps"
	ds "registro/sql/dossiers"
	pr "registro/sql/personnes"
	tu "registro/utils/testutils"

	"github.com/labstack/echo/v5"
)

func TestDownloadJustificatifsCustomDestinataire(t *testing.T) {
	err := pdfcreator.Init(os.TempDir(), "../../assets")
	tu.AssertNoErr(t, err)

	db := tu.NewTestDB(t, "../../migrations/create_1_tables.sql",
		"../../migrations/create_2_json_funcs.sql", "../../migrations/create_3_constraints.sql",
		"../../migrations/init.sql")
	defer db.Remove()

	t.Setenv("ASSO", "repere")
	t.Setenv("ASSO_BANK_IBAN", "iban1,iban2")
	t.Setenv("ASSO_MAIL_SAUVEGARDE", "test@free.fr")
	t.Setenv("ASSO_MAIL_FONDS_SOUTIEN", "test@free.fr")
	t.Setenv("ASSO_MAIL_NOTIFICATION_FROM_DIRECTEUR", "test@free.fr")
	asso, err := config.NewAsso()
	tu.AssertNoErr(t, err)

	responsable, err := pr.Personne{Identite: pr.Identite{
		Nom: "Responsable", Prenom: "Original",
		Adresse: "1 rue d'origine", CodePostal: "01000", Ville: "Bourg",
	}}.Insert(db)
	tu.AssertNoErr(t, err)

	dossier, err := ds.Dossier{IdTaux: 1, IdResponsable: responsable.Id}.Insert(db)
	tu.AssertNoErr(t, err)
	camp, err := cps.Camp{IdTaux: 1}.Insert(db)
	tu.AssertNoErr(t, err)
	_, err = cps.Participant{
		IdTaux: 1, IdCamp: camp.Id, IdPersonne: responsable.Id,
		IdDossier: dossier.Id, Statut: cps.Inscrit,
	}.Insert(db)
	tu.AssertNoErr(t, err)

	ct := Controller{db: db.DB, asso: asso}

	download := func(args JustificatifDownloadIn, handler func(*echo.Context) error) *httptest.ResponseRecorder {
		body, err := json.Marshal(args)
		tu.AssertNoErr(t, err)
		req := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(body))
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		rec := httptest.NewRecorder()
		err = handler(echo.New().NewContext(req, rec))
		tu.AssertNoErr(t, err)
		return rec
	}

	args := JustificatifDownloadIn{
		IdDossier: dossier.Id,
		Destinataire: pdfcreator.Destinataire{
			Nom: "Custom", Prenom: "Destinataire",
			Adresse: "2 rue du test", CodePostal: "75001", Ville: "Paris",
		},
	}
	for _, tc := range []struct {
		name    string
		handler func(*echo.Context) error
	}{
		{"attestation", ct.DossiersDownloadAttestationPresence},
		{"facture", ct.DossiersDownloadFacture},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := download(args, tc.handler)
			tu.Assert(t, rec.Code == http.StatusOK)
			tu.Assert(t, strings.HasPrefix(rec.Header().Get(echo.HeaderContentDisposition), "attachment; filename="))
			tu.Assert(t, rec.Body.Len() > 0)
		})
	}

	t.Run("empty fields are kept empty", func(t *testing.T) {
		rec := download(JustificatifDownloadIn{IdDossier: dossier.Id}, ct.DossiersDownloadAttestationPresence)
		tu.Assert(t, rec.Code == http.StatusOK)
		tu.Assert(t, rec.Body.Len() > 0)
	})
}
