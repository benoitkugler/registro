package backoffice

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	ds "registro/sql/dossiers"
	pr "registro/sql/personnes"
	"registro/sql/shared"
	tu "registro/utils/testutils"
	"registro/virements"

	"github.com/labstack/echo/v4"
)

func TestVirementsImport(t *testing.T) {
	db := tu.NewTestDB(t, "../../migrations/create_1_tables.sql",
		"../../migrations/create_2_json_funcs.sql", "../../migrations/create_3_constraints.sql",
		"../../migrations/init.sql")
	defer db.Remove()

	namePerson, err := pr.Personne{Identite: pr.Identite{Prenom: "Alice", Nom: "Éxample"}}.Insert(db)
	tu.AssertNoErr(t, err)
	nameDossier, err := ds.Dossier{IdTaux: 1, IdResponsable: namePerson.Id}.Insert(db)
	tu.AssertNoErr(t, err)

	referencePerson, err := pr.Personne{Identite: pr.Identite{Prenom: "Bob", Nom: "Example"}}.Insert(db)
	tu.AssertNoErr(t, err)
	referenceDossier, err := ds.Dossier{IdTaux: 1, IdResponsable: referencePerson.Id}.Insert(db)
	tu.AssertNoErr(t, err)
	// The workbook fixture embeds the masked reference for dossier id 2.
	tu.Assert(t, OffuscateurVirements.Mask(referenceDossier.Id) == "IN0017")
	_, err = ds.Paiement{
		IdDossier: referenceDossier.Id,
		Montant:   ds.NewEuros(30),
		Mode:      ds.Virement,
		Time:      time.Date(2026, 10, 1, 15, 30, 0, 0, time.UTC),
	}.Insert(db)
	tu.AssertNoErr(t, err)

	workbook, err := os.ReadFile("../../virements/bank_statement_import.xlsx")
	tu.AssertNoErr(t, err)

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	file, err := writer.CreateFormFile("file", "account.xlsx")
	tu.AssertNoErr(t, err)
	_, err = file.Write(workbook)
	tu.AssertNoErr(t, err)
	tu.AssertNoErr(t, writer.Close())

	request := httptest.NewRequest(http.MethodPost, "/api/v1/backoffice/virements/import", &body)
	request.Header.Set(echo.HeaderContentType, writer.FormDataContentType())
	response := httptest.NewRecorder()
	context := echo.New().NewContext(request, response)
	controller := Controller{db: db.DB}
	tu.AssertNoErr(t, controller.VirementsImport(context))
	tu.Assert(t, response.Code == http.StatusOK)

	var rows []VirementImportRow
	tu.AssertNoErr(t, json.Unmarshal(response.Body.Bytes(), &rows))
	tu.Assert(t, len(rows) == 3)
	tu.Assert(t, rows[0].MatchType == virements.VirementMatchedByIN)
	tu.Assert(t, len(rows[0].IdDossiers) == 1 && rows[0].IdDossiers[0] == referenceDossier.Id)
	tu.Assert(t, rows[0].AlreadyMatched)
	tu.Assert(t, rows[1].MatchType == virements.VirementMatchedByPersonName)
	tu.Assert(t, len(rows[1].IdDossiers) == 1 && rows[1].IdDossiers[0] == nameDossier.Id)
	tu.Assert(t, !rows[1].AlreadyMatched)
	tu.Assert(t, rows[2].MatchType == virements.VirementNotMatched)
	tu.Assert(t, len(rows[2].IdDossiers) == 0)
	tu.Assert(t, !rows[2].AlreadyMatched)
}

func TestVirementsDuplicateDetection(t *testing.T) {
	date := time.Date(2026, 10, 1, 15, 30, 0, 0, time.UTC)
	tests := []struct {
		name        string
		transaction virements.Transaction
		paiement    ds.Paiement
		want        bool
	}{
		{
			name:        "matching incoming payment",
			transaction: virements.Transaction{Date: shared.NewDate(2026, 10, 1), Montant: 3000, Monnaie: ds.Euros},
			paiement:    ds.Paiement{Mode: ds.Virement, Montant: ds.NewEuros(30), Time: date},
			want:        true,
		},
		{
			name:        "matching refund uses negative signed amount",
			transaction: virements.Transaction{Date: shared.NewDate(2026, 10, 1), Montant: -4000, Monnaie: ds.Euros},
			paiement:    ds.Paiement{Mode: ds.Virement, IsRemboursement: true, Montant: ds.NewEuros(40), Time: date},
			want:        true,
		},
		{
			name:        "different date",
			transaction: virements.Transaction{Date: shared.NewDate(2026, 10, 2), Montant: 3000, Monnaie: ds.Euros},
			paiement:    ds.Paiement{Mode: ds.Virement, Montant: ds.NewEuros(30), Time: date},
		},
		{
			name:        "different currency",
			transaction: virements.Transaction{Date: shared.NewDate(2026, 10, 1), Montant: 3000, Monnaie: ds.FrancsSuisse},
			paiement:    ds.Paiement{Mode: ds.Virement, Montant: ds.NewEuros(30), Time: date},
		},
		{
			name:        "different amount",
			transaction: virements.Transaction{Date: shared.NewDate(2026, 10, 1), Montant: 3001, Monnaie: ds.Euros},
			paiement:    ds.Paiement{Mode: ds.Virement, Montant: ds.NewEuros(30), Time: date},
		},
		{
			name:        "different payment mode",
			transaction: virements.Transaction{Date: shared.NewDate(2026, 10, 1), Montant: 3000, Monnaie: ds.Euros},
			paiement:    ds.Paiement{Mode: ds.Cheque, Montant: ds.NewEuros(30), Time: date},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := alreadyMatchedVirements(ds.Paiements{1: test.paiement})
			matched := got.Has(newVirementFingerprint(test.transaction))
			if matched != test.want {
				t.Errorf("alreadyMatchedVirements() = %v, want %v", matched, test.want)
			}
		})
	}
}
