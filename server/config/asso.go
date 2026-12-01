package config

import (
	"errors"
	"fmt"
	"html/template"
	"os"
	"slices"
	"strings"

	ds "registro/sql/dossiers"
)

type Asso struct {
	ID string // "acve" or "repere"

	Title, Infos string // used in documents footer

	Icon            string       // included as image src attribute
	BackgroundColor template.CSS // included as background-color
	TextColor       template.CSS // included as color, should have contrast with [BackgroundColor]
	AccentColor     template.CSS // included as background-color for buttons

	// Used as default right header.
	// Also used in "Lettre aux parents" if UseCoordCentre is true, and as contact in espaceperso
	ContactNom, ContactTel, ContactMail string

	// Dénomination du contact notifié depuis l'espace directeur,
	// utilisée pour le libellé du bouton (ex: "le comptable", "le centre").
	ComptaContactLabel string

	// ComptaCurrency is the fixed, association-wide currency
	// used by the compta configuration costs.
	ComptaCurrency ds.Currency

	MailsSettings MailsSettings

	BankAccounts   []BankAccount  // displayed in espace perso
	ChequeSettings ChequeSettings // nil for disabled

	// AcomptePercent is the percentage of the camp price
	// asked as a deposit for camps with Camp.DemandeAcompte.
	AcomptePercent int

	// RequireDemandePaiement blocks the total paiement in espaceperso
	// until a DemandePaiement event has been sent for the dossier.
	// The acompte is always permitted.
	RequireDemandePaiement bool

	// DirecteursSendDocuments enables directeurs to notify families when they
	// unlock the documents of a camp. When false, unlocking only sends a
	// notification to the Centre, which then sends the documents from the
	// backoffice.
	DirecteursSendDocuments bool

	// OnlinePayProvider selects the online payment gateway.
	// It determines which credentials are loaded at startup when
	// SupportOnlinePay is true.
	OnlinePayProvider OnlinePayProvider

	// SupportANCV enables payment through ANCV (Chèque-Vacances Connect),
	// integrated directly and independently of [SupportOnlinePay].
	SupportANCV bool

	RemisesHints RemisesHints

	AskedDocs AskedDocs

	ConfigInscription
}

// OnlinePayProvider is the name of an online payment provider.
type OnlinePayProvider string

const (
	OnlinePayStripe  OnlinePayProvider = "stripe"
	OnlinePayPayrexx OnlinePayProvider = "payrexx"
)

type AskedDocs struct {
	// FicheSanitaireMajeurs requests a fiche sanitaire (and vaccins)
	// for every participant, regardless of age.
	FicheSanitaireMajeurs bool

	// CarteId requests a Carte d'identité/Passeport for enrolled participants.
	CarteId bool
}

type BankAccount struct {
	Owner, Name, IBAN string
}

type ConfigInscription struct {
	SupportBonsCAF              bool // if true, displayed in inscription form and activates Aides on espaceperso
	SupportANCV                 bool // if true, displayed in inscription form
	SupportOnlinePay            bool // if true, displayed in inscription and activated on espaceperso
	EmailRetraitMedia           string
	ShowFondSoutien             bool // if true, displayed in inscription form
	ShowCharteConduite          bool // if true, displayed in inscription form
	AskNationnalite             bool // if true, displayed for participants in inscription form
	ShowInscriptionRapide       bool // if true, displays a bar in inscription form
	ShowAutorisationVehicules   bool // if true, displays an autorisation checkbox in inscription form
	ShowAnnulationConditions    bool // if true, displays a warning in inscription form (step 3)
	RequireResponsabiliteCivile bool // if true, a checkbox must be checked
}

var acve = Asso{
	ID: "acve",

	Title: "ACVE",
	Infos: "Association loi 1901 - N° Siret: 781 875 851 00037 - Jeunesse et Sport : 026ORG0163",

	ContactNom:  "ACVE - Centre d'inscriptions",
	ContactTel:  "04 75 22 03 95",
	ContactMail: "inscriptions@acve.asso.fr",

	ComptaContactLabel: "le centre",

	ComptaCurrency: ds.Euros,

	Icon:            "logo_acve.png",
	BackgroundColor: "#b8dbf1", // rgb(184, 219, 241)
	TextColor:       "#000000",
	AccentColor:     "#feee00",

	MailsSettings: MailsSettings{
		AssoName:            "ACVE",
		Unsubscribe:         "contact@acve.asso.fr",
		ReplyTo:             "inscriptions@acve.asso.fr",
		SignatureMailCentre: "Pour le centre d'inscriptions, <br /> Marie-Pierre BUFFET",
	},

	BankAccounts: []BankAccount{{Name: "Crédit Mutuel (FR)"}},

	ChequeSettings: ChequeSettings{
		IsValid: true,
		Ordre:   "ACVE",
		Adresse: [2]string{"Centre d'inscriptions - Natacha GROSDIDIER", "40 Rue du pin de Barjac - 07440 ALBOUSSIERE"},
	},

	AcomptePercent:          10,
	RequireDemandePaiement:  true,
	DirecteursSendDocuments: false,
	OnlinePayProvider:       OnlinePayStripe,
	SupportANCV:             true,

	RemisesHints: RemisesHints{
		ParentEquipier: 30,
		AutresInscrits: 15,
	},

	AskedDocs: AskedDocs{
		FicheSanitaireMajeurs: false,
		CarteId:               false,
	},

	ConfigInscription: ConfigInscription{
		SupportBonsCAF: true, SupportANCV: true,
		SupportOnlinePay:            true,
		EmailRetraitMedia:           "contact@acve.asso.fr",
		ShowFondSoutien:             false,
		ShowCharteConduite:          false,
		AskNationnalite:             false,
		ShowInscriptionRapide:       true,
		ShowAutorisationVehicules:   true,
		ShowAnnulationConditions:    false,
		RequireResponsabiliteCivile: false,
	},
}

var repere = Asso{
	ID: "repere",

	Title: "Repère",
	Infos: "2026",

	ContactNom:  "Repère - Centre d'inscriptions",
	ContactTel:  "+41 79 334 15 04",
	ContactMail: "webmaster@lerepere.ch",

	ComptaContactLabel: "le comptable",

	ComptaCurrency: ds.FrancsSuisse,

	Icon: "logo_repere.png",
	// couleurs extraites de https://asso-repere.ch
	BackgroundColor: "#216442", // vert foncé
	TextColor:       "#bdd4e8", // bleu clair
	AccentColor:     "#ebba02", // jaune

	MailsSettings: MailsSettings{
		AssoName:            "Repère",
		Unsubscribe:         "info@lerepere.ch",
		ReplyTo:             "info@lerepere.ch",
		SignatureMailCentre: "L'équipe Repère",
	},

	BankAccounts: []BankAccount{{Owner: "ASSOCIATION REPERE", Name: "Compte en euros (EUR)"}, {Owner: "ASSOCIATION REPERE", Name: "Compte en francs suisses (CHF)"}},

	ChequeSettings: ChequeSettings{}, // disabled

	AcomptePercent:          10,
	RequireDemandePaiement:  false,
	DirecteursSendDocuments: true,
	OnlinePayProvider:       OnlinePayPayrexx,
	SupportANCV:             false,

	RemisesHints: RemisesHints{
		ParentEquipier: 50,
		AutresInscrits: 10,
	},

	AskedDocs: AskedDocs{
		FicheSanitaireMajeurs: true,
		CarteId:               true,
	},

	ConfigInscription: ConfigInscription{
		SupportBonsCAF: false, SupportANCV: false,
		SupportOnlinePay:            false,
		EmailRetraitMedia:           "webmaster@lerepere.ch",
		ShowFondSoutien:             true,
		ShowCharteConduite:          true,
		AskNationnalite:             true,
		ShowInscriptionRapide:       true, // false pour la première année, actif maintenant
		ShowAutorisationVehicules:   false,
		ShowAnnulationConditions:    true,
		RequireResponsabiliteCivile: true,
	},
}

type ChequeSettings struct {
	IsValid bool
	Ordre   string
	Adresse [2]string // nom - adresse
}

type RemisesHints struct {
	ParentEquipier int // in %
	AutresInscrits int // in %
}

type MailsSettings struct {
	AssoName            string // used in adress and as object prefix
	Unsubscribe         string // used in 'List-Unsubscribe' header
	ReplyTo             string // Adresse à laquelle répondre
	SignatureMailCentre template.HTML

	// send copies to this adress; should be specified by env. var ASSO_MAIL_SAUVEGARDE
	Sauvegarde string

	// notification adress; should be specified by env. var ASSO_MAIL_FONDS_SOUTIEN
	FondsSoutien string

	// notification adress; should be specified by env. var ASSO_MAIL_NOTIFICATION_FROM_DIRECTEUR
	NotificationFromDirecteur string
}

// NewAsso read the ASSO env variable and returns the associated configuration.
// The following configs are supported:
//   - acve
//   - repere
//
// The ASSO_BANK_IBAN, ASSO_MAIL_SAUVEGARDE, ASSO_MAIL_FONDS_SOUTIEN
// and ASSO_MAIL_NOTIFICATION_FROM_DIRECTEUR envs are also read
func NewAsso() (Asso, error) {
	var out Asso

	switch asso := os.Getenv("ASSO"); asso {
	case "acve":
		out = acve
	case "repere":
		out = repere
	default:
		return Asso{}, fmt.Errorf("missing or unsupported ASSO env. (%s)", asso)
	}

	ibans := os.Getenv("ASSO_BANK_IBAN")
	if ibans == "" {
		return Asso{}, errors.New("missing ASSO_BANK_IBAN env. variable")
	}
	bankIBANs := strings.Split(ibans, ",")
	if len(bankIBANs) != len(out.BankAccounts) {
		return Asso{}, errors.New("inconsistent length in ASSO_BANK_IBAN")
	}
	// deep copy to avoid unexpected mutations
	out.BankAccounts = slices.Clone(out.BankAccounts)
	for i, iban := range bankIBANs {
		out.BankAccounts[i].IBAN = iban
	}

	out.MailsSettings.Sauvegarde = os.Getenv("ASSO_MAIL_SAUVEGARDE")
	if out.MailsSettings.Sauvegarde == "" {
		return Asso{}, errors.New("missing ASSO_MAIL_SAUVEGARDE env. variable")
	}

	out.MailsSettings.FondsSoutien = os.Getenv("ASSO_MAIL_FONDS_SOUTIEN")
	if out.MailsSettings.FondsSoutien == "" {
		return Asso{}, errors.New("missing ASSO_MAIL_FONDS_SOUTIEN env. variable")
	}

	out.MailsSettings.NotificationFromDirecteur = os.Getenv("ASSO_MAIL_NOTIFICATION_FROM_DIRECTEUR")
	if out.MailsSettings.NotificationFromDirecteur == "" {
		return Asso{}, errors.New("missing ASSO_MAIL_NOTIFICATION_FROM_DIRECTEUR env. variable")
	}

	return out, nil
}
