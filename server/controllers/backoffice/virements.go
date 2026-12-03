package backoffice

import (
	"net/http"
	"slices"

	filesAPI "registro/controllers/files"
	"registro/logic/search"
	"registro/sql/dossiers"
	"registro/sql/personnes"
	"registro/sql/shared"
	"registro/utils"
	"registro/virements"

	"github.com/labstack/echo/v4"
)

type VirementImportRow struct {
	Transaction    virements.Transaction
	Match          virements.Match
	MatchType      virements.VirementMatchType
	IdDossiers     []dossiers.IdDossier // empty when no match
	AlreadyMatched bool
}

func (ct *Controller) VirementsImport(c echo.Context) error {
	header, err := c.FormFile("file")
	if err != nil {
		return err
	}
	content, _, err := filesAPI.ReadUpload(header)
	if err != nil {
		return err
	}
	transactions, err := virements.ParseCreditMutuelBankWorkbook(content)
	if err != nil {
		return err
	}
	rows, err := matchVirements(ct.db, transactions)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, rows)
}

func matchVirements(db dossiers.DB, transactions []virements.MatchedTransaction) ([]VirementImportRow, error) {
	allDossiers, err := dossiers.SelectAllDossiers(db)
	if err != nil {
		return nil, utils.SQLError(err)
	}
	responsables, err := personnes.SelectPersonnes(db, allDossiers.IdResponsables()...)
	if err != nil {
		return nil, utils.SQLError(err)
	}
	paiements, err := dossiers.SelectAllPaiements(db)
	if err != nil {
		return nil, utils.SQLError(err)
	}
	alreadyMatched := alreadyMatchedVirements(paiements)

	dossierIDsByName := make(map[string]utils.Set[dossiers.IdDossier])
	addName := func(name string, id dossiers.IdDossier) {
		name = search.Normalize(name)
		if name == "" {
			return
		}
		if dossierIDsByName[name] == nil {
			dossierIDsByName[name] = make(utils.Set[dossiers.IdDossier])
		}
		dossierIDsByName[name].Add(id)
	}
	for id, dossier := range allDossiers {
		responsable := responsables[dossier.IdResponsable]
		addName(responsable.Prenom+" "+responsable.Nom, id)
		addName(responsable.Nom+" "+responsable.Prenom, id)
	}

	rows := make([]VirementImportRow, len(transactions))
	for i, transaction := range transactions {
		row := VirementImportRow{
			Transaction:    transaction.Transaction,
			Match:          transaction.Match,
			MatchType:      virements.VirementNotMatched,
			AlreadyMatched: alreadyMatched.Has(newVirementFingerprint(transaction.Transaction)),
		}

		if id, ok := OffuscateurVirements.Unmask(transaction.Match.Reference); ok {
			if _, found := allDossiers[id]; found {
				row.IdDossiers = []dossiers.IdDossier{id}
				row.MatchType = virements.VirementMatchedByIN
			}
		}
		if len(row.IdDossiers) == 0 {
			candidates := dossierIDsByName[search.Normalize(transaction.Match.PersonName)]
			if len(candidates) != 0 {
				row.IdDossiers = utils.MapKeysSorted(candidates)
				row.MatchType = virements.VirementMatchedByPersonName
			}
		}
		rows[i] = row
	}

	slices.SortStableFunc(rows, func(a, b VirementImportRow) int { return int(b.MatchType) - int(a.MatchType) })

	return rows, nil
}

type virementFingerprint struct {
	date     shared.Date
	amount   int
	currency dossiers.Currency
}

func newVirementFingerprint(transaction virements.Transaction) virementFingerprint {
	return virementFingerprint{
		date:     transaction.Date,
		amount:   transaction.Montant,
		currency: transaction.Monnaie,
	}
}

func alreadyMatchedVirements(paiements dossiers.Paiements) utils.Set[virementFingerprint] {
	existing := make(utils.Set[virementFingerprint], len(paiements))
	for _, paiement := range paiements {
		if paiement.Mode != dossiers.Virement {
			continue
		}
		amount := paiement.Montant.Cent
		if paiement.IsRemboursement {
			amount = -amount
		}
		existing.Add(virementFingerprint{
			date:     shared.NewDateFrom(paiement.Time),
			amount:   amount,
			currency: paiement.Montant.Currency,
		})
	}

	return existing
}
