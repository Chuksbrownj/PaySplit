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
	pdf.AddPage()

	pdf.SetFillColor(15, 23, 42)
	pdf.Rect(0, 0, 210, 34, "F")
	pdf.SetTextColor(255, 255, 255)
	pdf.SetFont("Helvetica", "B", 20)
	pdf.Text(15, 18, "PaySplit")
	pdf.SetFont("Helvetica", "", 11)
	pdf.Text(15, 26, "Official Transaction Receipt")

	pdf.SetTextColor(15, 23, 42)
	pdf.SetY(44)
	pdf.SetFont("Helvetica", "B", 22)
	pdf.CellFormat(0, 12, formatPDFAmount(tx.AmountKobo), "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "B", 11)
	pdf.SetTextColor(71, 85, 105)
	pdf.CellFormat(0, 7, "Status: "+strings.ToUpper(tx.Status), "", 1, "L", false, 0, "")
	pdf.Ln(6)

	rows := [][2]string{
		{"Account Holder", profile.FirstName + " " + profile.LastName},
		{"Transaction Reference", tx.Reference},
		{"Transaction Type", tx.Category},
		{"Source", tx.SourceLabel},
		{"Destination", tx.DestinationLabel},
		{"Description", tx.Description},
		{"Date & Time (UTC)", tx.CreatedAt.UTC().Format("2006-01-02 15:04:05")},
	}
	if tx.ProviderReference != nil && *tx.ProviderReference != "" {
		rows = append(rows, [2]string{"Provider Reference", *tx.ProviderReference})
	}
	if tx.FailureReason != nil && *tx.FailureReason != "" {
		rows = append(rows, [2]string{"Failure Reason", *tx.FailureReason})
	}

	pdf.SetDrawColor(226, 232, 240)
	for _, r := range rows {
		pdf.SetFont("Helvetica", "B", 10)
		pdf.SetTextColor(71, 85, 105)
		pdf.CellFormat(55, 10, r[0], "B", 0, "L", false, 0, "")
		pdf.SetFont("Helvetica", "", 10)
		pdf.SetTextColor(15, 23, 42)
		pdf.CellFormat(125, 10, r[1], "B", 1, "L", false, 0, "")
	}

	pdf.Ln(12)
	pdf.SetFont("Helvetica", "I", 9)
	pdf.SetTextColor(100, 116, 139)
	pdf.CellFormat(0, 6, "Generated from authoritative PaySplit double-entry ledger records.", "", 1, "L", false, 0, "")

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

	var totalSalaryIn, totalOut int64
	for _, tx := range txs {
		if tx.Status == "reversed" || tx.Status == "failed" {
			continue
		}
		switch tx.Category {
		case "SALARY_PAYIN":
			totalSalaryIn += tx.AmountKobo
		case "BENEFICIARY_PAYOUT", "WALLET_SPLIT":
			totalOut += tx.AmountKobo
		}
	}

	pdf := fpdf.New("L", "mm", "A4", "")
	pdf.AddPage()
	pdf.SetFont("Helvetica", "B", 16)
	pdf.CellFormat(0, 10, "PaySplit Account Statement", "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 10)
	pdf.CellFormat(0, 6, fmt.Sprintf("Holder: %s %s (%s)  |  Generated: %s UTC", profile.FirstName, profile.LastName, profile.Email, time.Now().UTC().Format("2006-01-02 15:04")), "", 1, "L", false, 0, "")
	pdf.CellFormat(0, 6, fmt.Sprintf("Confirmed Salary In: %s  |  Total Allocated/Paid Out: %s", formatPDFAmount(totalSalaryIn), formatPDFAmount(totalOut)), "", 1, "L", false, 0, "")
	pdf.Ln(4)

	headers := []string{"Date", "Reference", "Type", "Source", "Destination", "Amount", "Status"}
	widths := []float64{34, 48, 38, 42, 55, 36, 22}
	pdf.SetFont("Helvetica", "B", 9)
	pdf.SetFillColor(241, 245, 249)
	for i, h := range headers {
		pdf.CellFormat(widths[i], 8, h, "1", 0, "L", true, 0, "")
	}
	pdf.Ln(-1)

	pdf.SetFont("Helvetica", "", 8)
	for _, tx := range txs {
		pdf.CellFormat(widths[0], 7, tx.CreatedAt.UTC().Format("2006-01-02 15:04"), "1", 0, "L", false, 0, "")
		pdf.CellFormat(widths[1], 7, truncate(tx.Reference, 24), "1", 0, "L", false, 0, "")
		pdf.CellFormat(widths[2], 7, truncate(tx.Category, 20), "1", 0, "L", false, 0, "")
		pdf.CellFormat(widths[3], 7, truncate(tx.SourceLabel, 22), "1", 0, "L", false, 0, "")
		pdf.CellFormat(widths[4], 7, truncate(tx.DestinationLabel, 28), "1", 0, "L", false, 0, "")
		pdf.CellFormat(widths[5], 7, formatPDFAmount(tx.AmountKobo), "1", 0, "R", false, 0, "")
		pdf.CellFormat(widths[6], 7, tx.Status, "1", 0, "L", false, 0, "")
		pdf.Ln(-1)
	}

	var buf bytes.Buffer
	if err := pdf.Output(&buf); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), fmt.Sprintf("paysplit-statement-%s.pdf", time.Now().UTC().Format("2006-01-02")), nil
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max-1] + "."
}
