package virements

import (
	"bytes"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	ds "registro/sql/dossiers"
	"registro/sql/shared"

	"github.com/xuri/excelize/v2"
)

const (
	accountStatementSheet     = "Cpt 07916 000310822003"
	accountStatementHeaderRow = 5
)

// ParseCreditMutuelBankWorkbook reads the account statement sheet from the supplied bank workbook.
func ParseCreditMutuelBankWorkbook(content []byte) ([]MatchedTransaction, error) {
	book, err := excelize.OpenReader(bytes.NewReader(content))
	if err != nil {
		return nil, fmt.Errorf("open bank workbook: %w", err)
	}
	defer book.Close()

	if !slices.Contains(book.GetSheetList(), accountStatementSheet) {
		return nil, fmt.Errorf("bank workbook is missing sheet %q", accountStatementSheet)
	}

	for col, want := range map[string]string{
		"A": "Date",
		"C": "Libellé",
		"D": "Débit",
		"E": "Crédit",
		"G": "Dev",
	} {
		got, err := book.GetCellValue(accountStatementSheet, col+strconv.Itoa(accountStatementHeaderRow))
		if err != nil {
			return nil, fmt.Errorf("read bank statement header %s%d: %w", col, accountStatementHeaderRow, err)
		}
		if !strings.EqualFold(strings.TrimSpace(got), want) {
			return nil, fmt.Errorf("unexpected bank statement header in %s%d: got %q, want %q", col, accountStatementHeaderRow, got, want)
		}
	}

	rows, err := book.GetRows(accountStatementSheet)
	if err != nil {
		return nil, fmt.Errorf("read bank statement rows: %w", err)
	}

	var transactions []MatchedTransaction
	for row := accountStatementHeaderRow + 1; row <= len(rows); row++ {
		dateValue, err := rawCellValue(book, "A", row)
		if err != nil {
			return nil, err
		}
		label, err := rawCellValue(book, "C", row)
		if err != nil {
			return nil, err
		}
		debit, err := rawCellValue(book, "D", row)
		if err != nil {
			return nil, err
		}
		credit, err := rawCellValue(book, "E", row)
		if err != nil {
			return nil, err
		}
		currencyValue, err := rawCellValue(book, "G", row)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(dateValue+label+debit+credit+currencyValue) == "" {
			continue
		}
		// Summary and footer rows (e.g. "Solde au 01/12/2026 :") carry no
		// date or label and are not transactions.
		if strings.TrimSpace(dateValue) == "" && strings.TrimSpace(label) == "" {
			continue
		}

		date, err := parseBankDate(dateValue)
		if err != nil {
			return nil, fmt.Errorf("invalid date at row %d: %w", row, err)
		}
		if strings.TrimSpace(label) == "" {
			return nil, fmt.Errorf("missing transaction label at row %d", row)
		}
		if strings.TrimSpace(currencyValue) == "" {
			return nil, fmt.Errorf("missing transaction currency at row %d", row)
		}
		currency, err := ds.ParseCurrency(currencyValue)
		if err != nil {
			return nil, fmt.Errorf("invalid currency at row %d: %w", row, err)
		}
		if debit != "" && credit != "" {
			return nil, fmt.Errorf("both debit and credit are set at row %d", row)
		}
		amount, err := parseBankAmount(debit, credit)
		if err != nil {
			return nil, fmt.Errorf("invalid amount at row %d: %w", row, err)
		}

		row := Transaction{
			Date:     date,
			Libelle:  strings.TrimSpace(label),
			Montant:  amount,
			Currency: currency,
		}
		transactions = append(transactions, MatchedTransaction{row, parseVirementLibelle(row.Libelle)})
	}
	return transactions, nil
}

func rawCellValue(book *excelize.File, col string, row int) (string, error) {
	value, err := book.GetCellValue(accountStatementSheet, col+strconv.Itoa(row), excelize.Options{RawCellValue: true})
	if err != nil {
		return "", fmt.Errorf("read bank statement cell %s%d: %w", col, row, err)
	}
	return value, nil
}

func parseBankDate(value string) (shared.Date, error) {
	value = strings.TrimSpace(value)
	if serial, err := strconv.ParseFloat(value, 64); err == nil {
		date, err := excelize.ExcelDateToTime(serial, false)
		if err != nil {
			return shared.Date{}, err
		}
		return shared.NewDateFrom(date), nil
	}
	for _, layout := range []string{time.DateOnly, "02/01/2006", "2/1/2006"} {
		if date, err := time.Parse(layout, value); err == nil {
			return shared.NewDateFrom(date), nil
		}
	}
	return shared.Date{}, fmt.Errorf("unrecognized date %q", value)
}

func parseBankAmount(debit, credit string) (int, error) {
	if debit == "" && credit == "" {
		return 0, nil
	}
	value := credit
	sign := 1.0
	if debit != "" {
		value = debit
		sign = -1
	}
	value = strings.TrimSpace(value)
	if strings.Contains(value, ",") && !strings.Contains(value, ".") {
		value = strings.ReplaceAll(value, ",", ".")
	}
	amount, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0, err
	}
	const maxInt64 = int64(1<<63 - 1)
	if math.IsNaN(amount) || math.IsInf(amount, 0) || math.Abs(amount) > float64(maxInt64)/100 {
		return 0, fmt.Errorf("amount is outside the supported range")
	}
	return int(math.Round(sign * math.Abs(amount) * 100)), nil
}
