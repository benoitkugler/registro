package virements

import (
	"strings"
	"testing"

	ds "registro/sql/dossiers"
	"registro/sql/shared"
)

func TestParseBankWorkbook(t *testing.T) {
	got, err := ParseCreditMutuelBankWorkbook(readWorkbook(t, "bank_statement.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 {
		t.Fatal("ParseBankWorkbook() returned no transactions")
	}
	if want := (Transaction{
		Date: shared.NewDate(2026, 10, 1), Libelle: "JV LIVRET 11 VERS CPTE 01", Montant: 200000, Currency: ds.Euros,
	}); got[0].Transaction != want {
		t.Errorf("first transaction = %+v, want %+v", got[0], want)
	}

	foundDebit := false
	for _, transaction := range got {
		if transaction.Libelle == "VIR JV CPTE 01 VERS CPTE 03" {
			foundDebit = transaction.Montant == -200000
			break
		}
	}
	if !foundDebit {
		t.Error("did not find the expected negative debit transaction")
	}
}

func TestParseBankWorkbookErrors(t *testing.T) {
	tests := []struct {
		name    string
		content []byte
		wantErr string
	}{
		{
			name:    "invalid workbook",
			content: []byte("not an xlsx"),
			wantErr: "open bank workbook",
		},
		{
			name:    "missing sheet",
			content: readWorkbook(t, "bank_statement_missing_sheet.xlsx"),
			wantErr: `bank workbook is missing sheet "Cpt 07916 000310822003"`,
		},
		{
			name:    "bad header",
			content: readWorkbook(t, "bank_statement_bad_header.xlsx"),
			wantErr: "unexpected bank statement header in A5",
		},
		{
			name:    "invalid date",
			content: readWorkbook(t, "bank_statement_invalid_date.xlsx"),
			wantErr: "invalid date at row 6",
		},
		{
			name:    "missing label",
			content: readWorkbook(t, "bank_statement_missing_label.xlsx"),
			wantErr: "missing transaction label at row 6",
		},
		{
			name:    "missing currency",
			content: readWorkbook(t, "bank_statement_missing_currency.xlsx"),
			wantErr: "missing transaction currency at row 6",
		},
		{
			name:    "unknown currency",
			content: readWorkbook(t, "bank_statement_unknown_currency.xlsx"),
			wantErr: "invalid currency at row 6",
		},
		{
			name:    "both debit and credit",
			content: readWorkbook(t, "bank_statement_both_amounts.xlsx"),
			wantErr: "both debit and credit are set at row 6",
		},
		{
			name:    "invalid amount",
			content: readWorkbook(t, "bank_statement_invalid_amount.xlsx"),
			wantErr: "invalid amount at row 6",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := ParseCreditMutuelBankWorkbook(test.content)
			if err == nil {
				t.Fatal("ParseBankWorkbook() did not reject the invalid workbook")
			}
			if !strings.Contains(err.Error(), test.wantErr) {
				t.Errorf("ParseBankWorkbook() error = %q, want it to contain %q", err, test.wantErr)
			}
		})
	}
}

func TestParseBankWorkbookACVEAnonyme(t *testing.T) {
	got, err := ParseCreditMutuelBankWorkbook(readWorkbook(t, "Comptes ACVE anonyme.xlsx"))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 60 {
		t.Fatalf("ParseBankWorkbook() returned %d transactions, want 60", len(got))
	}
	if want := (Transaction{
		Date: shared.NewDate(2026, 10, 1), Libelle: "JV LIVRET 11 VERS CPTE 01", Montant: 200000, Currency: ds.Euros,
	}); got[0].Transaction != want {
		t.Errorf("first transaction = %+v, want %+v", got[0], want)
	}

	foundDebit := false
	for _, transaction := range got {
		if transaction.Date == shared.NewDate(2026, 10, 15) && transaction.Libelle == "VIR JV CPTE 01 VERS CPTE 03" {
			foundDebit = transaction.Montant == -1000000
			break
		}
	}
	if !foundDebit {
		t.Error("did not find the expected negative debit transaction")
	}

	if want := (Transaction{
		Date: shared.NewDate(2026, 12, 1), Libelle: "VIR INST YYYY xxxx YYYYY xxxxxx DON POUR ACVE DE xxxxx ET xxxxxx yyyy", Montant: 100000, Currency: ds.Euros,
	}); got[len(got)-1].Transaction != want {
		t.Errorf("last transaction = %+v, want %+v", got[len(got)-1], want)
	}

	for i, transaction := range got {
		if transaction.Currency != ds.Euros {
			t.Errorf("transaction %d has currency %v, want %v", i, transaction.Currency, ds.Euros)
		}
	}
}
