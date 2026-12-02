package config

import (
	"testing"

	ds "registro/sql/dossiers"
)

func TestAsso(t *testing.T) {
	if repere.ID != "repere" || acve.ID != "acve" {
		t.Fatal()
	}
	if !repere.AskedDocs.CarteId || acve.AskedDocs.CarteId {
		t.Fatal("CarteId request setting should be enabled for Repère and disabled for ACVE")
	}
	if acve.ComptaContactLabel != "le centre" || repere.ComptaContactLabel != "le comptable" {
		t.Fatal("unexpected ComptaContactLabel")
	}
	if acve.ComptaCurrency != ds.Euros || repere.ComptaCurrency != ds.FrancsSuisse {
		t.Fatal("unexpected compta currency")
	}
	if acve.OnlinePayProvider != OnlinePayStripe || repere.OnlinePayProvider != OnlinePayPayrexx {
		t.Fatal("unexpected online payment provider")
	}
	if !acve.SupportOnlinePay || repere.SupportOnlinePay {
		t.Fatal("online payment should be enabled only for ACVE")
	}
	if !acve.SupportANCVConnect || repere.SupportANCVConnect {
		t.Fatal("ANCV payment should be enabled only for ACVE")
	}
	if !acve.ShowANCV || repere.ShowANCV {
		t.Fatal("ANCV display should be enabled only for ACVE")
	}
	if !repere.DirecteursSendDocuments || acve.DirecteursSendDocuments {
		t.Fatal("directeur document sending should be enabled only for Repère")
	}
}
