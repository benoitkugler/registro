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

// Asso holds the association-specific configuration selected at startup by
// [NewAsso] from the ASSO environment variable.
//
// Some fields describe the association identity and visual theme, others
// control business rules, payment capabilities, mail routing, and the
// inscription UI. Fields inherited from [ConfigInscription] are exposed to the
// public inscription frontend: several of them only control display or are
// client-side checks that are not enforced by the server inscription validation.
type Asso struct {
	// ID identifies the association configuration ("acve" or "repere").
	// It also selects association-specific assets and a few business branches.
	ID string

	// Name is the association display name, used in PDF bodies, mail
	// headers/footers, and the espaceperso presentation.
	Name string
	// FooterInfos is the legal/footer text shown in PDF and mail footers.
	FooterInfos string

	// Logo is the logo filename resolved under the PDF assets directory and
	// used as an image source in generated PDFs.
	Logo string
	// BackgroundColor is used as a CSS background-color in PDF and mail headers.
	BackgroundColor template.CSS
	// TextColor is used as a CSS color in PDF and mail headers; it should
	// contrast with [Asso.BackgroundColor].
	TextColor template.CSS
	// AccentColor is used as the mail button background and as a border accent
	// in PDFs.
	AccentColor template.CSS

	// ContactNom, ContactTel and ContactMail are the association contact
	// coordinates used in PDF headers. When a LettreDirecteur uses the centre
	// coordinates (UseCoordCentre), they are used as the sender block.
	// ContactMail is also the espaceperso contact address and an operational
	// recipient for some notifications. ContactNom and ContactTel are not used
	// in espaceperso.
	ContactNom, ContactTel, ContactMail string

	// ComptaContactLabel is the human label shown in the director space for the
	// contact notified about compta/dossier review (e.g. "le comptable",
	// "le centre"). The matching address is [MailsSettings.ComptaNotificationMail].
	ComptaContactLabel string

	// ComptaCurrency is the fixed, association-wide currency used by the
	// compta configuration and budget amounts. It does not control camp or
	// dossier prices.
	ComptaCurrency ds.Currency

	MailsSettings MailsSettings

	// BankAccounts are the bank accounts displayed in espaceperso and
	// backoffice payment instructions. IBANs are filled at startup from
	// ASSO_BANK_IBAN, in the same order as this slice.
	BankAccounts []BankAccount
	// Cheques configures cheque payment instructions. The zero value disables
	// cheque payments.
	Cheques ChequeSettings

	// AcomptePercent is the percentage of the camp base price asked as a
	// deposit for camps with Camp.DemandeAcompte.
	AcomptePercent int

	// RequireDemandePaiement blocks the total payment in espaceperso until a
	// DemandePaiement event has been sent for the dossier. Deposits remain
	// allowed when applicable.
	RequireDemandePaiement bool

	// DirecteursSendDocuments enables directeurs to notify families when they
	// unlock the documents of a camp. When false, unlocking only sends a
	// notification to the centre, which then sends the documents from the
	// backoffice.
	DirecteursSendDocuments bool

	// OnlinePayProvider selects the online payment gateway. It is used at
	// startup only when [ConfigInscription.SupportOnlinePay] is true.
	OnlinePayProvider OnlinePayProvider

	// SupportANCVConnect enables payment through ANCV (Chèque-Vacances Connect). It is
	// integrated directly and independently of online card payment and of
	// [ConfigInscription.ShowANCV], which only controls the inscription form.
	SupportANCVConnect bool

	// RemisesHints provides suggested discount percentages used by the
	// backoffice remise estimator. They are hints, not automatically applied
	// discounts.
	RemisesHints RemisesHints

	// AskedDocs configures which participant documents are requested.
	AskedDocs AskedDocs

	// ConfigInscription contains inscription form settings exposed to the
	// public inscription frontend. Some of them only control display or are
	// client-side checks.
	ConfigInscription
}

// OnlinePayProvider is the name of an online payment provider.
type OnlinePayProvider string

const (
	OnlinePayStripe  OnlinePayProvider = "stripe"
	OnlinePayPayrexx OnlinePayProvider = "payrexx"
)

// AskedDocs configures document requests added to enrolled participants.
type AskedDocs struct {
	// FicheSanitaireMajeurs also requests a fiche sanitaire (and vaccins) for
	// participants aged 18 or older. Participants under 18 always require one.
	FicheSanitaireMajeurs bool

	// CarteId requests a Carte d'identité/Passeport for enrolled participants.
	CarteId bool
}

// BankAccount describes a bank account displayed in payment instructions.
// IBAN is loaded from ASSO_BANK_IBAN by [NewAsso].
type BankAccount struct {
	// Owner is the account holder name.
	Owner string
	// Label is a short account description shown in the UI, for example
	// "Compte en euros (EUR)".
	Label string
	// IBAN is the account IBAN, injected at startup from ASSO_BANK_IBAN.
	IBAN string
}

// ConfigInscription contains inscription form settings exposed to the public
// inscription frontend. Boolean flags whose name starts with Show/Ask control
// display; some of them are only client-side checks and are not enforced by
// the server inscription validation. The Support* flags also have a server or
// espaceperso effect, as documented on each field.
type ConfigInscription struct {
	// SupportBonsCAF displays CAF information in the inscription form and
	// enables external aids ("justificatifs en attente") in espaceperso.
	SupportBonsCAF bool
	// ShowANCV displays ANCV payment information in the inscription form.
	// Actual online ANCV payments are gated by [Asso.SupportANCV].
	ShowANCV bool
	// SupportOnlinePay displays online payment in the inscription form and
	// activates online payment in espaceperso.
	SupportOnlinePay bool
	// EmailRetraitPhotos is the contact email shown in the inscription form
	// for requesting removal of published photos/videos.
	EmailRetraitPhotos string
	// ShowFondSoutien displays the fonds de soutien option in the inscription
	// form. The submitted DemandeFondSoutien value is independent of this flag.
	ShowFondSoutien bool
	// ShowCharteConduite displays the charte acceptance checkbox in the
	// inscription form. Acceptance is checked client-side only and is not
	// stored or validated by the server.
	ShowCharteConduite bool
	// AskNationalite displays participant nationality in the inscription form
	// and enables the nationality columns in participant exports.
	AskNationalite bool
	// ShowInscriptionRapide displays the quick inscription bar in the
	// inscription form.
	ShowInscriptionRapide bool
	// ShowAutorisationVehicules displays the vehicle authorisation checkbox in
	// the inscription form. Acceptance is checked client-side only and is not
	// stored or validated by the server.
	ShowAutorisationVehicules bool
	// ShowAnnulationConditions displays cancellation information in the
	// inscription form (step 3). The displayed percentages are hard-coded in
	// the frontend and are not configurable here.
	ShowAnnulationConditions bool
	// RequireResponsabiliteCivile requires the responsabilité civile checkbox
	// in the inscription form. Acceptance is checked client-side only and is
	// not stored or validated by the server.
	RequireResponsabiliteCivile bool
}

var acve = Asso{
	ID: "acve",

	Name:        "ACVE",
	FooterInfos: "Association loi 1901 - N° Siret: 781 875 851 00037 - Jeunesse et Sport : 026ORG0163",

	ContactNom:  "ACVE - Centre d'inscriptions",
	ContactTel:  "04 75 22 03 95",
	ContactMail: "inscriptions@acve.asso.fr",

	ComptaContactLabel: "le centre",

	ComptaCurrency: ds.Euros,

	Logo:            "logo_acve.png",
	BackgroundColor: "#b8dbf1", // rgb(184, 219, 241)
	TextColor:       "#000000",
	AccentColor:     "#feee00",

	MailsSettings: MailsSettings{
		SenderName:          "ACVE",
		Unsubscribe:         "contact@acve.asso.fr",
		ReplyTo:             "inscriptions@acve.asso.fr",
		SignatureMailCentre: "Pour le centre d'inscriptions, <br /> Marie-Pierre BUFFET",
	},

	BankAccounts: []BankAccount{{Label: "Crédit Mutuel (FR)"}},

	Cheques: ChequeSettings{
		Enabled: true,
		Ordre:   "ACVE",
		Adresse: [2]string{"Centre d'inscriptions - Natacha GROSDIDIER", "40 Rue du pin de Barjac - 07440 ALBOUSSIERE"},
	},

	AcomptePercent:          10,
	RequireDemandePaiement:  true,
	DirecteursSendDocuments: false,
	OnlinePayProvider:       OnlinePayStripe,
	SupportANCVConnect:      true,

	RemisesHints: RemisesHints{
		Equipier: 30,
		Famille:  15,
	},

	AskedDocs: AskedDocs{
		FicheSanitaireMajeurs: false,
		CarteId:               false,
	},

	ConfigInscription: ConfigInscription{
		SupportBonsCAF:   true,
		ShowANCV:         true,
		SupportOnlinePay: true,

		EmailRetraitPhotos:          "contact@acve.asso.fr",
		ShowFondSoutien:             false,
		ShowCharteConduite:          false,
		AskNationalite:              false,
		ShowInscriptionRapide:       true,
		ShowAutorisationVehicules:   true,
		ShowAnnulationConditions:    false,
		RequireResponsabiliteCivile: false,
	},
}

var repere = Asso{
	ID: "repere",

	Name:        "Repère",
	FooterInfos: "2026",

	ContactNom:  "Repère - Centre d'inscriptions",
	ContactTel:  "+41 79 334 15 04",
	ContactMail: "webmaster@lerepere.ch",

	ComptaContactLabel: "le comptable",

	ComptaCurrency: ds.FrancsSuisse,

	Logo: "logo_repere.png",
	// couleurs extraites de https://asso-repere.ch
	BackgroundColor: "#216442", // vert foncé
	TextColor:       "#bdd4e8", // bleu clair
	AccentColor:     "#ebba02", // jaune

	MailsSettings: MailsSettings{
		SenderName:          "Repère",
		Unsubscribe:         "info@lerepere.ch",
		ReplyTo:             "info@lerepere.ch",
		SignatureMailCentre: "L'équipe Repère",
	},

	BankAccounts: []BankAccount{
		{Owner: "ASSOCIATION REPERE", Label: "Compte en euros (EUR)"},
		{Owner: "ASSOCIATION REPERE", Label: "Compte en francs suisses (CHF)"},
	},

	Cheques: ChequeSettings{}, // disabled

	AcomptePercent:          10,
	RequireDemandePaiement:  false,
	DirecteursSendDocuments: true,
	OnlinePayProvider:       OnlinePayPayrexx,
	SupportANCVConnect:      false,

	RemisesHints: RemisesHints{
		Equipier: 50,
		Famille:  10,
	},

	AskedDocs: AskedDocs{
		FicheSanitaireMajeurs: true,
		CarteId:               true,
	},

	ConfigInscription: ConfigInscription{
		SupportBonsCAF:   false,
		ShowANCV:         false,
		SupportOnlinePay: false,

		EmailRetraitPhotos:          "webmaster@lerepere.ch",
		ShowFondSoutien:             true,
		ShowCharteConduite:          true,
		AskNationalite:              true,
		ShowInscriptionRapide:       true, // false pour la première année, actif maintenant
		ShowAutorisationVehicules:   false,
		ShowAnnulationConditions:    true,
		RequireResponsabiliteCivile: true,
	},
}

// ChequeSettings configures cheque payment instructions. The zero value
// disables cheque payments.
type ChequeSettings struct {
	// Enabled reports whether cheque payment is available.
	Enabled bool
	// Ordre is the payee name written on the cheque ("à l'ordre de ...").
	Ordre string
	// Adresse contains two free-form display lines for the cheque destination.
	Adresse [2]string
}

// RemisesHints provides suggested discount percentages used by the backoffice
// remise estimator. They are hints, not automatically applied discounts.
type RemisesHints struct {
	// Equipier is the suggested discount percentage for a participant whose
	// close family member is an adult équipier on the camp.
	Equipier int
	// Famille is the suggested discount percentage per participant when several
	// participants from the same family are registered.
	Famille int
}

// MailsSettings configures mail sender metadata and operational recipients.
// Addresses marked as env-filled are injected by [NewAsso].
type MailsSettings struct {
	// SenderName is used as the sender display name and as the subject prefix.
	SenderName string
	// Unsubscribe is the mailto address published in the List-Unsubscribe header.
	Unsubscribe string
	// ReplyTo is the default reply-to address.
	ReplyTo string
	// SignatureMailCentre is the HTML signature used by selected centre mails.
	SignatureMailCentre template.HTML

	// Bcc receives a blind carbon copy of outgoing mails. It is filled from the
	// ASSO_MAIL_SAUVEGARDE environment variable.
	Bcc string

	// FondsSoutienMail receives fonds de soutien notifications and is used as
	// reply-to for fonds de soutien replies. It is filled from the
	// ASSO_MAIL_FONDS_SOUTIEN environment variable.
	FondsSoutienMail string

	// ComptaNotificationMail receives notifications sent from the director
	// space to the centre/compta contact. It is filled from the
	// ASSO_MAIL_NOTIFICATION_FROM_DIRECTEUR environment variable.
	ComptaNotificationMail string
}

// NewAsso reads the ASSO environment variable and returns the associated
// configuration. Supported values are "acve" and "repere".
//
// NewAsso also reads ASSO_BANK_IBAN, ASSO_MAIL_SAUVEGARDE,
// ASSO_MAIL_FONDS_SOUTIEN and ASSO_MAIL_NOTIFICATION_FROM_DIRECTEUR, all of
// which are required. ASSO_BANK_IBAN must contain one comma-separated IBAN per
// configured bank account, in the same order as [Asso.BankAccounts].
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

	out.MailsSettings.Bcc = os.Getenv("ASSO_MAIL_SAUVEGARDE")
	if out.MailsSettings.Bcc == "" {
		return Asso{}, errors.New("missing ASSO_MAIL_SAUVEGARDE env. variable")
	}

	out.MailsSettings.FondsSoutienMail = os.Getenv("ASSO_MAIL_FONDS_SOUTIEN")
	if out.MailsSettings.FondsSoutienMail == "" {
		return Asso{}, errors.New("missing ASSO_MAIL_FONDS_SOUTIEN env. variable")
	}

	out.MailsSettings.ComptaNotificationMail = os.Getenv("ASSO_MAIL_NOTIFICATION_FROM_DIRECTEUR")
	if out.MailsSettings.ComptaNotificationMail == "" {
		return Asso{}, errors.New("missing ASSO_MAIL_NOTIFICATION_FROM_DIRECTEUR env. variable")
	}

	return out, nil
}
