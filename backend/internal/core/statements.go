package core

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
)

func formatPDFAmount(kobo int64) string {
	sign := ""
	if kobo < 0 {
		sign = "-"
		kobo = -kobo
	}
	naira := kobo / 100
	rem := kobo % 100
	s := fmt.Sprintf("%d", naira)
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	return fmt.Sprintf("%sNGN %s.%02d", sign, strings.Join(parts, ","), rem)
}

func isCreditCategory(cat string) bool {
	switch cat {
	case "SALARY_PAYIN", "REVERSAL", "WALLET_TO_SALARY":
		return true
	default:
		return false
	}
}

func formatSignedPDFAmount(kobo int64, cat string) string {
	if isCreditCategory(cat) {
		return "+" + formatPDFAmount(kobo)
	}
	return "-" + formatPDFAmount(kobo)
}

func formatHumanCategory(cat string) string {
	switch cat {
	case "SALARY_PAYIN":
		return "Salary Pay-In"
	case "WALLET_SPLIT":
		return "Wallet Split"
	case "BENEFICIARY_PAYOUT":
		return "Beneficiary Payout"
	case "WALLET_TO_SALARY":
		return "Wallet to Salary"
	case "REVERSAL":
		return "Reversal"
	default:
		return strings.ReplaceAll(cat, "_", " ")
	}
}

// Draw PaySplit brand badge mark in PDF header.
func drawBrandMark(pdf *fpdf.Fpdf, x, y, size float64) {
	pdf.SetFillColor(51, 167, 245)
	pdf.Circle(x+size/2, y+size/2, size/2, "F")
	pdf.SetDrawColor(255, 255, 255)
	pdf.SetLineWidth(0.9)
	pdf.Line(x+size*0.28, y+size*0.72, x+size*0.72, y+size*0.28)
	pdf.SetLineWidth(0.2)
}

func (s *LedgerService) GenerateTransactionReceiptPDF(ctx context.Context, userID, txID string) ([]byte, string, error) {
	tx, err := s.GetTransactionDetail(ctx, userID, txID)
	if err != nil {
		return nil, "", err
	}
	profile, err := s.auth.GetProfileByID(ctx, userID)
	if err != nil {
		return nil, "", err
	}

	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(15, 15, 15)
	pdf.AddPage()

	pdf.SetFillColor(15, 23, 42)
	pdf.Rect(0, 0, 210, 34, "F")
	pdf.SetFillColor(51, 167, 245)
	pdf.Rect(0, 34, 210, 1.8, "F")
	drawBrandMark(pdf, 15, 10, 10)
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Helvetica", "B", 19)
	pdf.Text(28, 17.5, "PaySplit")
	pdf.SetFont("Helvetica", "", 9.5)
	pdf.SetTextColor(186, 230, 253)
	pdf.Text(28, 24.5, "OFFICIAL TRANSACTION RECEIPT")

	if isCreditCategory(tx.Category) {
		pdf.SetTextColor(15, 149, 35)
	} else {
		pdf.SetTextColor(198, 89, 72)
	}
	pdf.SetY(46)
	pdf.SetFont("Helvetica", "B", 22)
	pdf.CellFormat(0, 12, formatSignedPDFAmount(tx.AmountKobo, tx.Category), "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "B", 10)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(0, 7, "Status: "+strings.ToUpper(tx.Status), "", 1, "L", false, 0, "")
	pdf.Ln(5)

	rows := [][2]string{
		{"Account Holder", profile.FirstName + " " + profile.LastName},
		{"Transaction Reference", tx.Reference},
		{"Transaction Type", formatHumanCategory(tx.Category)},
		{"Source", tx.SourceLabel},
		{"Destination", tx.DestinationLabel},
		{"Description", tx.Description},
		{"Date & Time (UTC)", tx.CreatedAt.UTC().Format("02 Jan 2006, 15:04:05")},
	}
	if tx.ProviderReference != nil && *tx.ProviderReference != "" {
		rows = append(rows, [2]string{"Provider Reference", *tx.ProviderReference})
	}
	if tx.FailureReason != nil && *tx.FailureReason != "" {
		rows = append(rows, [2]string{"Failure Reason", *tx.FailureReason})
	}

	pdf.SetDrawColor(226, 232, 240)
	for _, r := range rows {
		pdf.SetFont("Helvetica", "B", 9.5)
		pdf.SetTextColor(71, 85, 105)
		pdf.CellFormat(55, 10, r[0], "B", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 9.5)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(125, 10, r[1], "B", 1, "L", false, 0, "")
	}

	pdf.Ln(12)
	pdf.SetFont("Helvetica", "I", 8.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(0, 6, "Generated from authoritative PaySplit double-entry ledger records. Electronically verified; no signature required.", "", 1, "L", false, 0, "")

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, "", err
	}
	filename := fmt.Sprintf("paysplit-receipt-%s.pdf", tx.Reference)
	return buf.Bytes(), filename, nil
}

func (s *LedgerService) GenerateStatementCSV(ctx context.Context, userID string, from, to *time.Time) ([]byte, string, error) {
	txs, _, err := s.ListTransactions(ctx, userID, TxFilter{From: from, To: to, Limit: 500})
	if err != nil {
		return nil, "", err
	}

	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	_ = w.Write([]string{"Date (UTC)", "Reference", "Category", "Source", "Destination", "Description", "Amount (NGN)", "Amount (Kobo)", "Status", "Provider Reference"})

	for _, tx := range txs {
		prov := ""
		if tx.ProviderReference != nil {
			prov = *tx.ProviderReference
		}
		_ = w.Write([]string{
			tx.CreatedAt.UTC().Format(time.RFC3339),
			tx.Reference,
			tx.Category,
			tx.SourceLabel,
			tx.DestinationLabel,
			tx.Description,
			fmt.Sprintf("%.2f", float64(tx.AmountKobo)/100.0),
			fmt.Sprintf("%d", tx.AmountKobo),
			tx.Status,
			prov,
		})
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), fmt.Sprintf("paysplit-statement-%s.csv", time.Now().UTC().Format("2006-01-02")), nil
}

func (s *LedgerService) GenerateStatementPDF(ctx context.Context, userID string, from, to *time.Time) ([]byte, string, error) {
	profile, err := s.auth.GetProfileByID(ctx, userID)
	if err != nil {
		return nil, "", err
	}
	txs, _, err := s.ListTransactions(ctx, userID, TxFilter{From: from, To: to, Limit: 200})
	if err != nil {
		return nil, "", err
	}

	// Fetch live salary account metadata and authoritative balances for statement header.
	var acctNumber, acctBank string
	var salaryBalance, walletBalance int64
	_ = s.pool.QueryRow(ctx, `
		SELECT COALESCE(virtual_account_number, 'Pending Provisioning'),
		       COALESCE(virtual_bank_name, 'PaySplit Collection'),
		       balance_kobo
		FROM public.account_balances
		WHERE user_id = $1 AND account_type = 'collection' AND is_archived = FALSE
		LIMIT 1
	`, userID).Scan(&acctNumber, &acctBank, &salaryBalance)
	if acctNumber == "" {
		acctNumber = "Not Provisioned"
		acctBank = "PaySplit Collection"
	}
	_ = s.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(balance_kobo), 0)::BIGINT
		FROM public.account_balances
		WHERE user_id = $1 AND account_type = 'wallet' AND is_archived = FALSE
	`, userID).Scan(&walletBalance)

	var totalSalaryIn, totalOut, totalMovedBack int64
	for _, tx := range txs {
		if tx.Status == "reversed" || tx.Status == "failed" {
			continue
		}
		switch tx.Category {
		case "SALARY_PAYIN":
			totalSalaryIn += tx.AmountKobo
		case "BENEFICIARY_PAYOUT", "WALLET_SPLIT":
			totalOut += tx.AmountKobo
		case "WALLET_TO_SALARY":
			totalMovedBack += tx.AmountKobo
		}
	}

	periodLabel := "All Recorded Activity"
	if from != nil && to != nil {
		periodLabel = fmt.Sprintf("%s to %s", from.UTC().Format("02 Jan 2006"), to.UTC().Format("02 Jan 2006"))
	} else if from != nil {
		periodLabel = fmt.Sprintf("From %s", from.UTC().Format("02 Jan 2006"))
	} else if to != nil {
		periodLabel = fmt.Sprintf("Up to %s", to.UTC().Format("02 Jan 2006"))
	}

	generatedAt := time.Now().UTC()
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.AliasNbPages("{nb}")
	pdf.SetMargins(14, 14, 14)
	pdf.SetAutoPageBreak(true, 22)

	// Render bank-grade footer with disclaimer and page numbering.
	pdf.SetFooterFunc(func() {
		pdf.SetY(-16)
		pdf.SetDrawColor(226, 232, 240)
		pdf.Line(14, pdf.GetY(), 196, pdf.GetY())
		pdf.Ln(2)
		pdf.SetFont("Helvetica", "I", 7.5)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(135, 5, "Authoritative double-entry ledger statement generated by PaySplit. Electronically verified; no signature required.", "", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "B", 7.5)
		pdf.CellFormat(47, 5, fmt.Sprintf("Page %d of {nb}", pdf.PageNo()), "", 0, "R", false, 0, "")
	})

	pdf.AddPage()

	// Navy executive header band with PaySplit accent strip.
	pdf.SetFillColor(15, 23, 42)
	pdf.Rect(0, 0, 210, 34, "F")
	pdf.SetFillColor(51, 167, 245)
	pdf.Rect(0, 34, 210, 1.8, "F")

	drawBrandMark(pdf, 14, 10, 10)
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Helvetica", "B", 19)
	pdf.Text(27, 17.5, "PaySplit")
	pdf.SetFont("Helvetica", "", 9)
	pdf.SetTextColor(186, 230, 253)
	pdf.Text(27, 24.5, "STATEMENT OF ACCOUNT")

	pdf.SetTextColor(226, 232, 240)
	pdf.SetFont("Helvetica", "", 8.5)
	pdf.SetXY(118, 9)
	pdf.CellFormat(78, 5, "Statement Period: "+periodLabel, "", 2, "R", false, 0, "")
	pdf.CellFormat(78, 5, "Generated: "+generatedAt.Format("02 Jan 2006, 15:04 UTC"), "", 2, "R", false, 0, "")
	pdf.CellFormat(78, 5, "Currency: NGN (Nigerian Naira)", "", 2, "R", false, 0, "")

	// Account holder and collection account metadata card.
	pdf.SetFillColor(248, 250, 252)
	pdf.SetDrawColor(226, 232, 240)
	pdf.Rect(14, 42, 182, 26, "DF")

	pdf.SetXY(18, 45.5)
	pdf.SetFont("Helvetica", "B", 7.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(86, 4, "ACCOUNT HOLDER", "", 2, "L", false, 0, "")
	pdf.SetFont("Helvetica", "B", 11)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(86, 6, profile.FirstName+" "+profile.LastName, "", 2, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 8.5)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(86, 4.5, profile.Email, "", 2, "L", false, 0, "")
	pdf.CellFormat(86, 4.5, fmt.Sprintf("Country: %s  |  KYC Status: %s", profile.CountryCode, strings.ToUpper(profile.KycStatus)), "", 2, "L", false, 0, "")

	pdf.SetDrawColor(226, 232, 240)
	pdf.Line(106, 45, 106, 65)

	pdf.SetXY(110, 45.5)
	pdf.SetFont("Helvetica", "B", 7.5)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(82, 4, "DEDICATED SALARY ACCOUNT", "", 2, "L", false, 0, "")
	pdf.SetFont("Helvetica", "B", 11)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(82, 6, acctNumber, "", 2, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 8.5)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(82, 4.5, "Bank: "+truncate(acctBank, 34), "", 2, "L", false, 0, "")
	pdf.CellFormat(82, 4.5, fmt.Sprintf("Salary Bal: %s  |  Wallets: %s", formatPDFAmount(salaryBalance), formatPDFAmount(walletBalance)), "", 2, "L", false, 0, "")

	// Executive 4-box financial summary strip.
	kpis := []struct {
		label string
		value string
		r, g, b int
	}{
		{"CONFIRMED SALARY IN", formatPDFAmount(totalSalaryIn), 15, 149, 35},
		{"TOTAL ALLOCATED / PAID", formatPDFAmount(totalOut), 51, 167, 245},
		{"WALLET TO SALARY", formatPDFAmount(totalMovedBack), 100, 116, 139},
		{"TOTAL CLOSING BALANCE", formatPDFAmount(salaryBalance + walletBalance), 15, 23, 42},
	}

	cardY := 73.0
	cardW := 43.25
	gap := 3.0
	for i, k := range kpis {
		x := 14.0 + float64(i)*(cardW+gap)
		pdf.SetFillColor(255, 255, 255)
		pdf.SetDrawColor(226, 232, 240)
		pdf.Rect(x, cardY, cardW, 18, "DF")
		pdf.SetFillColor(k.r, k.g, k.b)
		pdf.Rect(x, cardY, cardW, 1.4, "F")

		pdf.SetXY(x+3, cardY+3.5)
		pdf.SetFont("Helvetica", "B", 6.5)
		pdf.SetTextColor(100, 116, 139)
		pdf.CellFormat(cardW-6, 4, k.label, "", 2, "L", false, 0, "")
		pdf.SetFont("Helvetica", "B", 9.5)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(cardW-6, 6.5, k.value, "", 0, "L", false, 0, "")
	}

	// Section title above transaction ledger table.
	pdf.SetXY(14, 97)
	pdf.SetFont("Helvetica", "B", 10)
	pdf.SetTextColor(15, 23, 42)
	pdf.CellFormat(120, 6, "Transaction Activity", "", 0, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 8)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(62, 6, fmt.Sprintf("%d ledger entries", len(txs)), "", 1, "R", false, 0, "")
	pdf.Ln(1)

	headers := []string{"Date (UTC)", "Reference", "Type", "Source", "Destination", "Amount", "Status"}
	widths := []float64{25, 30, 25, 29, 29, 28, 16}
	aligns := []string{"L", "L", "L", "L", "L", "R", "C"}

	drawTableHeader := func() {
		pdf.SetFillColor(15, 23, 42)
		pdf.SetTextColor(255, 255, 255)
		pdf.SetFont("Helvetica", "B", 7.8)
		for i, h := range headers {
			pdf.CellFormat(widths[i], 8, " "+h+" ", "", 0, aligns[i], true, 0, "")
		}
		pdf.Ln(-1)
	}

	drawTableHeader()

	pdf.SetDrawColor(226, 232, 240)
	if len(txs) == 0 {
		pdf.SetFillColor(248, 250, 252)
		pdf.SetTextColor(100, 116, 139)
		pdf.SetFont("Helvetica", "I", 9)
		pdf.CellFormat(182, 12, "No transactions recorded for this statement period.", "B", 1, "C", true, 0, "")
	} else {
		for idx, tx := range txs {
			if pdf.GetY() > 266 {
				pdf.AddPage()
				drawTableHeader()
			}
			fill := idx%2 == 1
			if fill {
				pdf.SetFillColor(248, 250, 252)
			} else {
				pdf.SetFillColor(255, 255, 255)
			}

			pdf.SetFont("Helvetica", "", 7.5)
			pdf.SetTextColor(51, 65, 85)
			pdf.CellFormat(widths[0], 7.5, tx.CreatedAt.UTC().Format("02 Jan 06 15:04"), "B", 0, "L", fill, 0, "")
			pdf.SetFont("Courier", "", 7)
			pdf.CellFormat(widths[1], 7.5, truncate(tx.Reference, 18), "B", 0, "L", fill, 0, "")
			pdf.SetFont("Helvetica", "", 7.5)
			pdf.SetTextColor(15, 23, 42)
			pdf.CellFormat(widths[2], 7.5, truncate(formatHumanCategory(tx.Category), 18), "B", 0, "L", fill, 0, "")
			pdf.SetTextColor(71, 85, 105)
			pdf.CellFormat(widths[3], 7.5, truncate(tx.SourceLabel, 19), "B", 0, "L", fill, 0, "")
			pdf.CellFormat(widths[4], 7.5, truncate(tx.DestinationLabel, 20), "B", 0, "L", fill, 0, "")
			pdf.SetFont("Helvetica", "B", 7.5)
			if isCreditCategory(tx.Category) {
				pdf.SetTextColor(15, 149, 35)
			} else {
				pdf.SetTextColor(198, 89, 72)
			}
			pdf.CellFormat(widths[5], 7.5, formatSignedPDFAmount(tx.AmountKobo, tx.Category), "B", 0, "R", fill, 0, "")

			// Color-code transaction status for instant executive readability.
			switch strings.ToLower(tx.Status) {
			case "success", "completed":
				pdf.SetTextColor(15, 149, 35)
			case "failed":
				pdf.SetTextColor(198, 89, 72)
			case "reversed":
				pdf.SetTextColor(23, 65, 93)
			default:
				pdf.SetTextColor(200, 102, 9)
			}
			pdf.SetFont("Helvetica", "B", 7.2)
			pdf.CellFormat(widths[6], 7.5, strings.ToUpper(tx.Status), "B", 0, "C", fill, 0, "")
			pdf.Ln(-1)
		}
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), fmt.Sprintf("paysplit-statement-%s.pdf", generatedAt.Format("2006-01-02")), nil
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-1] + "."
}
