package virements

import (
	"regexp"
	"strings"

	ds "registro/sql/dossiers"
	"registro/sql/shared"
)

type MatchedTransaction struct {
	Transaction
	Match
}

type Transaction struct {
	Date     shared.Date
	Libelle  string
	Montant  int
	Currency ds.Currency
}

type Match struct {
	Reference  string
	PersonName string
	Donation   bool
}

type VirementMatchType uint8

const (
	VirementNotMatched          VirementMatchType = iota // Non identifié
	VirementMatchedByPersonName                          // Nom du responsable
	VirementMatchedByIN                                  // Code de virement
)

// AlreadyImported describes how confidently a bank transaction has already
// been imported as a paiement.
type AlreadyImported uint8

const (
	NotImported AlreadyImported = iota // Nouveau
	// date, amount and currency match an existing paiement
	ProbablyImported // Doublon probable
	// exact transaction was confirmed and imported by the user
	UserImported // Importé
)

func (match Match) MatchType() VirementMatchType {
	if match.Reference != "" {
		return VirementMatchedByIN
	}
	if match.PersonName != "" {
		return VirementMatchedByPersonName
	}
	return VirementNotMatched
}

var (
	inReferencePattern = regexp.MustCompile(`(?i)\bIN\s*:?\s*([0-9]+)`)
	virMarkerPattern   = regexp.MustCompile(`(?i)\bVIR\b`)
	personTitlePattern = regexp.MustCompile(`(?i)\b(?:MME|MR|M)\.?(?:\s+|$)`)
	memoCuePattern     = regexp.MustCompile(`(?i)\b(?:VIREMENT|REFERENCE|DON|POUR|ACVE)\b`)
	donationPattern    = regexp.MustCompile(`(?i)\bDON\b`)
)

func parseVirementLibelle(libelle string) Match {
	match := Match{
		Donation: donationPattern.MatchString(libelle),
	}

	if reference := inReferencePattern.FindStringSubmatch(libelle); reference != nil {
		match.Reference = "IN" + reference[1]
	}

	vir := virMarkerPattern.FindStringIndex(libelle)
	if vir == nil {
		return match
	}

	personLabel := libelle[vir[1]:]
	if reference := inReferencePattern.FindStringIndex(personLabel); reference != nil {
		personLabel = personLabel[:reference[0]] + " " + personLabel[reference[1]:]
	}
	if cue := memoCuePattern.FindStringIndex(personLabel); cue != nil {
		personLabel = personLabel[:cue[0]]
	}

	titles := personTitlePattern.FindAllStringIndex(personLabel, -1)
	if len(titles) == 0 {
		return match
	}

	title := titles[0]
	for _, nextTitle := range titles[1:] {
		between := strings.TrimSpace(personLabel[title[1]:nextTitle[0]])
		if !strings.EqualFold(between, "OU") {
			break
		}
		title = nextTitle
	}

	match.PersonName = strings.TrimSpace(personLabel[title[1]:])
	match.PersonName = personTitlePattern.ReplaceAllString(match.PersonName, "")
	match.PersonName = strings.Join(strings.Fields(match.PersonName), " ")
	return match
}
