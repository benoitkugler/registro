package mails

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"registro/sql/camps"
	"registro/sql/dossiers"
	pr "registro/sql/personnes"
	"registro/sql/shared"
	tu "registro/utils/testutils"
)

func TestNotifieComptable(t *testing.T) {
	asso, _ := loadEnv(t)

	html, err := NotifieComptable(asso, "Dupont Jean", "Séjour été 2026",
		"http://test.fr")
	tu.AssertNoErr(t, err)
	tu.Write(t, "NotifieComptable.html", []byte(html))
}

func TestNotifieDocumentsPrets(t *testing.T) {
	asso, _ := loadEnv(t)

	html, err := NotifieDocumentsPrets(asso, "Séjour été 2026",
		"http://test.fr/backoffice/inscriptions?tab=doss")
	tu.AssertNoErr(t, err)
	tu.Assert(t, strings.Contains(html, "Le directeur du séjour Séjour été 2026 a terminé"))
	tu.Assert(t, strings.Contains(html, "qui peuvent être envoyés."))
	tu.Assert(t, strings.Contains(html, "http://test.fr/backoffice/inscriptions?tab=doss"))
	tu.Write(t, "NotifieDocumentsPrets.html", []byte(html))
}

func TestNotifieMessage(t *testing.T) {
	asso, _ := loadEnv(t)

	html, err := NotifieMessage(asso,
		Contact{Prenom: "Claudy", Sexe: pr.Woman},
		"sdlmdmlk\nmsldsm\n\nmsldk! smdlsmdlslùd",
		"https://acve.fr/inscription/valide?data:cryp4tedinscriptin",
		true,
	)
	tu.AssertNoErr(t, err)

	tu.Write(t, "NotifieMessage.html", []byte(html))
}

func TestNotifieDemandeReglement(t *testing.T) {
	asso, _ := loadEnv(t)
	contact := Contact{Prenom: "Claudy", Sexe: pr.Woman}
	url := "https://acve.fr/inscription/valide?data:cryp4tedinscriptin"

	html, err := NotifieDemandeReglement(asso, contact, url, false, shared.Date{})
	tu.AssertNoErr(t, err)
	tu.Assert(t, !strings.Contains(html, "déjà été adressée"))
	tu.Write(t, "NotifieDemandeReglement.html", []byte(html))

	html, err = NotifieDemandeReglement(asso, contact, url, true, shared.NewDate(2026, time.November, 23))
	tu.AssertNoErr(t, err)
	tu.Assert(t, strings.Contains(html, "adressée le 23/11/2026"))
	tu.Write(t, "NotifieDemandeReglement_Rappel.html", []byte(html))
}

func TestNotifieDocumentsCamp(t *testing.T) {
	asso, _ := loadEnv(t)

	html, err := NotifieDocumentsCamp(asso,
		Contact{Prenom: "Claudy", Sexe: pr.Woman},
		"Vive la vie 2025",
		"https://acve.fr/inscription/valide?data:cryp4tedinscriptin",
	)
	tu.AssertNoErr(t, err)

	tu.Write(t, "NotifieDocumentsCamp.html", []byte(html))
}

func TestNotifieSondage(t *testing.T) {
	asso, _ := loadEnv(t)

	html, err := NotifieSondage(asso,
		Contact{Prenom: "Claudy", Sexe: pr.Woman},
		"Vive la vie 2025",
		"https://acve.fr/inscription/valide?data:cryp4tedinscriptin",
	)
	tu.AssertNoErr(t, err)

	tu.Write(t, "NotifieSondage.html", []byte(html))
}

func TestInviteEquipier(t *testing.T) {
	cfg, _ := loadEnv(t)

	html, err := InviteEquipier(cfg,
		fmt.Sprintf("C3 - %d", time.Now().Year()), "Vincent",
		pr.Identite{Prenom: "Cl audie", Sexe: pr.Woman}, "http://test.fr")
	tu.AssertNoErr(t, err)

	tu.Write(t, "InviteEquipier.html", []byte(html))
}

func TestNotifieModificationOptions(t *testing.T) {
	cfg, _ := loadEnv(t)

	html, err := NotifieModificationOptions(cfg,
		pr.Identite{Prenom: "Cl audie", Sexe: pr.Woman}, fmt.Sprintf("C3 - %d", time.Now().Year()), []string{
			"Vincent",
		}, "http://test.fr")
	tu.AssertNoErr(t, err)

	tu.Write(t, "NotifieModificationOptions_1.html", []byte(html))

	html, err = NotifieModificationOptions(cfg,
		pr.Identite{Prenom: "Cl audie", Sexe: pr.Woman}, fmt.Sprintf("C3 - %d", time.Now().Year()), []string{
			"Vincent",
			"Beoit Kugler",
		}, "http://test.fr")
	tu.AssertNoErr(t, err)

	tu.Write(t, "NotifieModificationOptions_2.html", []byte(html))
}

func TestNotifieSuppressionParticipant(t *testing.T) {
	cfg, _ := loadEnv(t)

	html, err := NotifieSuppressionParticipant(cfg,
		pr.Identite{Prenom: "Claudie", Sexe: pr.Woman}, fmt.Sprintf("C3 - %d", time.Now().Year()),
		"Vincent Dupont", "http://test.fr/directeurs")
	tu.AssertNoErr(t, err)

	tu.Assert(t, strings.Contains(html, "Vincent Dupont"))
	tu.Assert(t, strings.Contains(html, "Chère Claudie"))
	tu.Write(t, "NotifieSuppressionParticipant.html", []byte(html))
}

func TestNotificationDon(t *testing.T) {
	cfg, _ := loadEnv(t)

	html, err := NotifieDon(cfg, Contact{Prenom: "Benoit", Sexe: pr.Woman}, dossiers.NewEuros(45.48))
	tu.AssertNoErr(t, err)
	tu.Write(t, "NotifieDon1.html", []byte(html))

	html, err = NotifieDon(cfg, Contact{Prenom: "Eglise de Montmeyran"}, dossiers.NewEuros(45.48))
	tu.AssertNoErr(t, err)
	tu.Write(t, "NotifieDon2.html", []byte(html))
}

func TestPreinscription(t *testing.T) {
	cfg, _ := loadEnv(t)

	html, err := Preinscription(cfg, "xxx.ben@free.fr", []RespoWithLink{
		{"Ben kug", "https://zmldz?454=46"},
		{"Jean claude", "https://zmldz?454=46"},
	})
	tu.AssertNoErr(t, err)
	tu.Write(t, "Preinscription1.html", []byte(html))

	html, err = Preinscription(cfg, "xxx.ben@free.fr", []RespoWithLink{
		{"Ben kug", "https://zmldz?454=46"},
	})
	tu.AssertNoErr(t, err)
	tu.Write(t, "Preinscription2.html", []byte(html))
}

func TestValidationMailInscription(t *testing.T) {
	cfg, _ := loadEnv(t)

	html, err := ValidationMailInscription(cfg, Contact{Prenom: "Benoit", Sexe: pr.Woman}, "https://acve.fr/confirme?id='ee'")
	tu.AssertNoErr(t, err)
	tu.Write(t, "ConfirmeInscription.html", []byte(html))
}

func TestConfirmationInscription(t *testing.T) {
	cfg, _ := loadEnv(t)
	contact, url := Contact{Prenom: "Benoit", Sexe: pr.Woman}, "https://acve.fr/confirme?id='ee'"

	html, err := ConfirmationInscription(cfg, contact, url,
		[]Participant{{"Benoit Kugler", "C2 2025"}},
		[]Participant{},
		[]Participant{},
		[]Participant{},
		AcompteInfo{},
	)
	tu.AssertNoErr(t, err)
	tu.Write(t, "ConfirmationInscription_1.html", []byte(html))

	html, err = ConfirmationInscription(cfg, contact, url,
		[]Participant{{"Benoit Kugler", "C2 2025"}, {"Benoit Kugler", "C3 2025"}},
		[]Participant{},
		[]Participant{{"Benoit Kugler", "C2 2025"}},
		[]Participant{},
		AcompteInfo{},
	)
	tu.AssertNoErr(t, err)
	tu.Write(t, "ConfirmationInscription_2.html", []byte(html))

	html, err = ConfirmationInscription(cfg, contact, url,
		[]Participant{},
		[]Participant{{"Benoit Kugler", "C2 2025"}},
		[]Participant{},
		[]Participant{},
		AcompteInfo{},
	)
	tu.AssertNoErr(t, err)
	tu.Write(t, "ConfirmationInscription_3.html", []byte(html))

	html, err = ConfirmationInscription(cfg, contact, url,
		[]Participant{},
		[]Participant{},
		[]Participant{{"Benoit Kugler", "C2 2025"}},
		[]Participant{},
		AcompteInfo{},
	)
	tu.AssertNoErr(t, err)
	tu.Write(t, "ConfirmationInscription_4.html", []byte(html))

	html, err = ConfirmationInscription(cfg, contact, url,
		[]Participant{},
		[]Participant{{"Benoit Kugler", "C2 2025"}, {"Benoit Kugler", "C3 2025"}},
		[]Participant{},
		[]Participant{},
		AcompteInfo{},
	)
	tu.AssertNoErr(t, err)
	tu.Write(t, "ConfirmationInscription_5.html", []byte(html))

	html, err = ConfirmationInscription(cfg, contact, url,
		[]Participant{{"Benoit Inscrit", "C2 2025"}},
		[]Participant{{"Benoit Attente", "C2 2025"}, {"Benoit Attente", "C3 2025"}},
		[]Participant{{"Benoit Refusé", "C2 2025"}},
		[]Participant{{"Benoit A statuer", "C2 2025"}, {"Benoit A statuer", "C3 2025"}},
		AcompteInfo{
			Total:   "20 €",
			Percent: 10,
			Participants: []AcompteParticipant{
				{Personne: "Benoit Inscrit", Camp: "C2 2025", Acompte: "20 €"},
			},
		},
	)
	tu.AssertNoErr(t, err)
	tu.Write(t, "ConfirmationInscription_6.html", []byte(html))
}

func TestConfirmationInscription_PaiementStatement(t *testing.T) {
	cfg, _ := loadEnv(t)
	contact, url := Contact{Prenom: "Benoit", Sexe: pr.Woman}, "https://acve.fr/confirme"
	inscrits := []Participant{{"Benoit Kugler", "C2 2025"}}

	for _, tc := range []struct {
		requireDemandePaiement bool
		acompte                AcompteInfo
		want, notWant          string
	}{
		{true, AcompteInfo{}, "", "procéder au règlement"},
		{false, AcompteInfo{}, "ou procéder au règlement", ""},
		{true, AcompteInfo{Total: "20 €", Percent: 10}, "règlement de l'acompte", ""},
		{false, AcompteInfo{Total: "20 €", Percent: 10}, "règlement de l'acompte", ""},
	} {
		asso := cfg
		asso.RequireDemandePaiement = tc.requireDemandePaiement
		html, err := ConfirmationInscription(asso, contact, url, inscrits, nil, nil, nil, tc.acompte)
		tu.AssertNoErr(t, err)
		if tc.want != "" {
			tu.Assert(t, strings.Contains(html, tc.want))
		}
		if tc.notWant != "" {
			tu.Assert(t, !strings.Contains(html, tc.notWant))
		}
	}
}

func TestConfirmationInscription_DemandePaiementWarning(t *testing.T) {
	cfg, _ := loadEnv(t)
	contact, url := Contact{Prenom: "Benoit", Sexe: pr.Woman}, "https://acve.fr/confirme"
	inscrits := []Participant{{"Benoit Kugler", "C2 2025"}}
	acompte := AcompteInfo{
		Total:   "20 €",
		Percent: 10,
		Participants: []AcompteParticipant{
			{Personne: "Benoit Kugler", Camp: "C2 2025", Acompte: "20 €"},
		},
	}
	aStatuer := []Participant{{"Benoit A statuer", "C3 2025"}}

	render := func(index int, require bool, acompte AcompteInfo, aStatuer []Participant) string {
		asso := cfg
		asso.RequireDemandePaiement = require
		html, err := ConfirmationInscription(asso, contact, url, inscrits, nil, nil, aStatuer, acompte)
		tu.AssertNoErr(t, err)
		tu.Write(t, fmt.Sprintf("ConfirmationInscription_paiement_notice_%d.html", index), []byte(html))
		return html
	}

	// RequireDemandePaiement + no acompte + no remaining AStatuer
	html := render(0, true, AcompteInfo{}, nil)
	tu.Assert(t, strings.Contains(html, "Attention :"))
	tu.Assert(t, strings.Contains(html, "Demande de règlement"))
	tu.Assert(t, strings.Contains(html, "merci d'attendre une Demande de règlement avant de régler le séjour."))
	tu.Assert(t, !strings.Contains(html, "l'acompte ci-dessus est à régler dès maintenant"))
	tu.Assert(t, !strings.Contains(html, "<b>Attention"))

	// RequireDemandePaiement + acompte + no remaining AStatuer
	html = render(1, true, acompte, nil)
	tu.Assert(t, strings.Contains(html, "Attention :"))
	tu.Assert(t, strings.Contains(html, "l'acompte ci-dessus est à régler dès maintenant"))
	tu.Assert(t, strings.Contains(html, "solde du séjour"))
	tu.Assert(t, strings.Contains(html, "Demande de règlement"))
	tu.Assert(t, strings.Contains(html, "procéder au règlement de l'acompte"))

	// RequireDemandePaiement + remaining AStatuer: payment not open at all
	html = render(2, true, acompte, aStatuer)
	tu.Assert(t, !strings.Contains(html, "Attention :"))
	tu.Assert(t, !strings.Contains(html, "Demande de règlement"))
	tu.Assert(t, !strings.Contains(html, "l'acompte ci-dessus est à régler dès maintenant"))
	tu.Assert(t, !strings.Contains(html, "procéder au règlement"))
	tu.Assert(t, !strings.Contains(html, "est à régler au plus vite"))
	tu.Assert(t, strings.Contains(html, "est à régler dès que les demandes en attente"))

	// no RequireDemandePaiement: no warning
	html = render(3, false, AcompteInfo{}, nil)
	tu.Assert(t, !strings.Contains(html, "Attention :"))
	tu.Assert(t, !strings.Contains(html, "Demande de règlement"))
	html = render(4, false, acompte, aStatuer)
	tu.Assert(t, !strings.Contains(html, "Attention :"))
	tu.Assert(t, !strings.Contains(html, "Demande de règlement"))
}

func TestNotifieFusionDossier(t *testing.T) {
	cfg, _ := loadEnv(t)

	html, err := NotifieFusionDossier(cfg, Contact{Prenom: "Benoit", Sexe: pr.Woman}, "http://localhost/test")
	tu.AssertNoErr(t, err)
	tu.Write(t, "NotifieFusionDossier.html", []byte(html))
}

func TestNotifieDocumentsValides(t *testing.T) {
	cfg, _ := loadEnv(t)

	html, err := NotifieDocumentsValides(cfg, Contact{Prenom: "Benoit", Sexe: pr.Woman},
		"C2 - 2025", "Bneoit K", "http://localhost/test")
	tu.AssertNoErr(t, err)
	tu.Write(t, "NotifieDocumentsValides.html", []byte(html))
}

func TestNotifieDocumentRefuse(t *testing.T) {
	cfg, _ := loadEnv(t)

	html, err := NotifieDocumentRefuse(cfg, Contact{Prenom: "Benoit", Sexe: pr.Woman},
		"C2 - 2025", "Bneoit K", DocumentContext{IsFicheSanitaire: true}, "Champ manquants",
		"http://localhost/test")
	tu.AssertNoErr(t, err)
	tu.Write(t, "NotifieDocumentRefuse1.html", []byte(html))

	html, err = NotifieDocumentRefuse(cfg, Contact{Prenom: "Benoit", Sexe: pr.Woman},
		"C2 - 2025", "Bneoit K", DocumentContext{DemandeTitle: "Vaccins", FileName: "test.pdf"}, "Champ manquants",
		"http://localhost/test")
	tu.AssertNoErr(t, err)
	tu.Write(t, "NotifieDocumentRefuse2.html", []byte(html))
}

func TestTransfertFicheSanitaire(t *testing.T) {
	cfg, _ := loadEnv(t)

	html, err := TransfertFicheSanitaire(cfg, "http://localhost/test", "dulmmy@free.fr", "Bneoit Kugler")
	tu.AssertNoErr(t, err)
	tu.Write(t, "TransfertFicheSanitaire.html", []byte(html))
}

func TestNotifiePlaceLiberee(t *testing.T) {
	cfg, _ := loadEnv(t)

	html, err := NotifiePlaceLiberee(cfg, Contact{Prenom: "Benoit", Sexe: pr.Woman}, "Vive la vie - 2056", "http://localhost/test?placelib=45")
	tu.AssertNoErr(t, err)
	tu.Write(t, "NotifiePlaceLiberee.html", []byte(html))
}

func TestRelanceDocuments(t *testing.T) {
	cfg, _ := loadEnv(t)

	html, err := RelanceDocuments(cfg, Contact{Prenom: "Benoit", Sexe: pr.Woman}, "Vive la vie - 2056", "Julie", "http://localhost/test?placelib=45")
	tu.AssertNoErr(t, err)
	tu.Write(t, "RelanceDocuments.html", []byte(html))
}

func TestRenvoieEspacePersoURL(t *testing.T) {
	cfg, _ := loadEnv(t)
	html, err := RenvoieEspacePersoURL(cfg, "smsld@free.fr", []ResumeDossier{
		{
			Responsable: "lkd  kmsslkd" + " ddd zz",
			URL:         "http://free.fr",
			CampsMap: camps.Camps{
				1: {Nom: "C2", DateDebut: shared.NewDateFrom(time.Now())},
				2: {Nom: "C2", DateDebut: shared.NewDateFrom(time.Now())},
			},
		},
		{
			Responsable: "lkdkmslkd" + " dAadd",
			URL:         "http://free.fr",
			CampsMap: camps.Camps{
				1: {Nom: "C2", DateDebut: shared.NewDateFrom(time.Now())},
			},
		},
		{
			Responsable: "lkd-kmslkd" + " ddd",
			URL:         "http://free.fr",
			CampsMap: camps.Camps{
				1: {Nom: "C2", DateDebut: shared.NewDateFrom(time.Now())},
				2: {Nom: "C2", DateDebut: shared.NewDateFrom(time.Now())},
				3: {Nom: "C2", DateDebut: shared.NewDateFrom(time.Now())},
			},
		},
	})
	tu.AssertNoErr(t, err)
	tu.Write(t, "RenvoieEspacePersoURL.html", []byte(html))
}

func TestSendPhotosLink(t *testing.T) {
	cfg, _ := loadEnv(t)

	html, err := SendPhotosLinkInscrits(cfg, Contact{Prenom: "Benoit", Sexe: pr.Woman}, "Vive la vie - 2056", "http://localhost/test?placelib=45")
	tu.AssertNoErr(t, err)
	tu.Write(t, "SendPhotosLinkInscrits.html", []byte(html))

	html, err = SendPhotosLinkEquipiers(cfg, Contact{Prenom: "Benoit", Sexe: pr.Woman}, "Vive la vie - 2056", "http://localhost/test?placelib=45")
	tu.AssertNoErr(t, err)
	tu.Write(t, "SendPhotosLinkEquipiers.html", []byte(html))
}

func TestNotifieMessageDirecteurs(t *testing.T) {
	cfg, _ := loadEnv(t)

	html, err := NotifieMessageDirecteurs(cfg,
		"Benoit-Vincent MARIE",
		`Bonor, 
		
		sdsmùld
		
		
		msdlsmdl. Merci !
		msldmsd
		`, "http://test.fr")
	tu.AssertNoErr(t, err)

	tu.Write(t, "NotifieMessageDirecteurs.html", []byte(html))
}

func TestNotifieMessageFondsSoutien(t *testing.T) {
	cfg, _ := loadEnv(t)

	html, err := NotifieMessageFondsSoutien(cfg,
		"Benoit-Vincent MARIE",
		`Bonor,  
		
		sdsmùld
		
		msdlsmdl. Merci !
		msldmsd
		`, "http://test.fr")
	tu.AssertNoErr(t, err)

	tu.Write(t, "NotifieMessageFondsSoutien.html", []byte(html))
}

// func TestPrein(t *testing.T) {
// 	html, err := NewPreinscription("smsld@free.fr", []TargetRespo{
// 		{NomPrenom: "lkdkmslkd", Lien: "http://free.fr"},
// 		{NomPrenom: "sdsd"},
// 		{NomPrenom: "lkdkmssdsdlkd"},
// 	})
// 	if err != nil {
// 		t.Fatal(err)
// 	}
// 	if err := ioutil.WriteFile(PATH+"local/mail1_preinscription.html", []byte(html), 0o666); err != nil {
// 		t.Fatal(err)
// 	}
// }

// func TestValide(t *testing.T) {
// 	html, err := NewValideMail(
// 		"http://acve.fr/inscription/valide?data:cryp4tedinscriptin",
// 		Contact{Prenom: "Claudy", Sexe: "F"})
// 	if err != nil {
// 		t.Fatal(err)
// 	}
// 	if err := ioutil.WriteFile(PATH+"local/mail1_valide_inscription.html", []byte(html), 0o666); err != nil {
// 		t.Fatal(err)
// 	}
// }

// func TestDebloqueFS(t *testing.T) {
// 	html, err := NewDebloqueFicheSanitaire(
// 		"http://acve.fr/inscription/valide?data:cryptedinscription",
// 		"bench26@gmail.com", "Audrey Ta utoou")
// 	if err != nil {
// 		t.Fatal(err)
// 	}
// 	if err := ioutil.WriteFile(PATH+"local/mail7_debloque_fs.html", []byte(html), 0o666); err != nil {
// 		t.Fatal(err)
// 	}
// }

// func TestNotifications(t *testing.T) {
// 	html, err := NewNotifieEnvoiDocs(rd.Camp{
// 		DateDebut: rd.Date(time.Now()),
// 		Nom:       "C2",
// 		Envois:    rd.Envois{Locked: true, ListeVetements: true},
// 	})
// 	if err != nil {
// 		t.Fatal(err)
// 	}
// 	if err := ioutil.WriteFile(PATH+"local/mail_notif_doc.html", []byte(html), 0o666); err != nil {
// 		t.Fatal(err)
// 	}
// }

// func TestRenvoieLienJoomeo(t *testing.T) {
// 	html, err := NewRenvoieLienJoomeo("http://joomeo.com", "lekfd8 e", "87s8sd")
// 	if err != nil {
// 		t.Fatal(err)
// 	}
// 	if err := ioutil.WriteFile("/home/benoit/Téléchargements/mail_lien_joomeo.html", []byte(html), 0o666); err != nil {
// 		t.Fatal(err)
// 	}
// }

// func TestRenvoieFicheSanitaire(t *testing.T) {
// 	html, err := NewRenvoieLienFicheSanitaire("http://acve.fr/espace_perso/ldmsklmds", "Azur  Evasion 2020")
// 	if err != nil {
// 		t.Fatal(err)
// 	}
// 	if err := ioutil.WriteFile("/home/benoit/Téléchargements/mail_lien_fiche_sanitaire.html", []byte(html), 0o666); err != nil {
// 		t.Fatal(err)
// 	}
// }

// func TestNotifieDirecteur(t *testing.T) {
// 	html, err := NewNotifieDirecteur(
// 		Contact{Prenom: "Benoit", Sexe: "F"},
// 		nil,
// 		Responsable{},
// 		nil,
// 		"C2 2019",
// 	)
// 	if err != nil {
// 		t.Fatal(err)
// 	}
// 	if err := ioutil.WriteFile(PATH+"local/mail9_directeur.html", []byte(html), 0o666); err != nil {
// 		t.Fatal(err)
// 	}
// 	ccs := []string{}
// 	err = NewMailer(logs.SmtpDev).SendMail("bench26@gmail.com", "Test", html, ccs, DefaultReplyTo)
// 	if err != nil {
// 		t.Fatal(err)
// 	}
// 	err = NewMailer(logs.SmtpDev).SendMail("bench26@gmail.com", "Test", html, ccs, CustomReplyTo("x.ben.x@free.fr"))
// 	if err != nil {
// 		t.Fatal(err)
// 	}
// }
