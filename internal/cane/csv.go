package cane

import (
	"encoding/csv"
	"io"
	"strconv"
	"strings"
)

// WriteStatementCSV writes a statement as a spreadsheet that reconciles on its
// own: the price basis, every ticket, every payment, then the totals.
func WriteStatementCSV(w io.Writer, st Statement) error {
	out := csv.NewWriter(w)
	head := "Statement"
	if st.Draft {
		head = "DRAFT statement (" + strings.Join(st.DraftWhy, "; ") + ")"
	}
	rows := [][]string{
		{head, "grower", safe(st.Grower), "code", safe(st.GrowerCode), "mill", safe(st.Mill), "as of", st.AsOf},
		{"Rule", Order + " " + PaymentClause + " and " + InterestClause, "payment days", strconv.Itoa(st.Law.PaymentDays), "interest % a year", FormatPercent(st.Law.InterestBp), "days in a year", strconv.Itoa(InterestDaysPerYear)},
		{},
		{"Season", "Recovery %", "FRP Rs/qtl", "Higher price Rs/qtl", "Applied Rs/qtl", "How", "FRP figures confirmed"},
	}
	for _, b := range st.Bases {
		rows = append(rows, []string{b.Season, pctCell(b.Recovery), rsCell(b.FRP), rsCell(b.Higher), rsCell(b.Applied), safe(b.Why), strconv.FormatBool(b.Confirmed)})
	}
	rows = append(rows, []string{},
		[]string{"Entry", "Ticket", "Permit", "Delivered", "Season", "Variety", "Gross kg", "Tare kg", "Net kg", "Slip net kg", "Weight gap kg",
			"Price Rs/qtl", "Amount Rs", "Due by", "Paid Rs", "Paid late Rs", "Unpaid Rs", "Days late", "Interest Rs", "Status"})
	for _, t := range st.Tickets {
		rows = append(rows, []string{strconv.Itoa(t.Seq), safe(t.Ticket), safe(t.Permit), t.Date, t.Season, safe(t.Variety),
			strconv.FormatInt(t.GrossKg, 10), strconv.FormatInt(t.TareKg, 10), strconv.FormatInt(t.NetKg, 10), kgCell(t.SlipNetKg), kgCell(t.GapKg),
			rsCell(t.Price), rsCell(t.Amount), t.DueBy, FormatRupees(t.Paid), FormatRupees(t.PaidLate), FormatRupees(t.Unpaid),
			strconv.FormatInt(t.DaysLate, 10), FormatRupees(t.Interest), t.Status})
	}
	rows = append(rows, []string{}, []string{"Entry", "Paid on", "Amount Rs", "For", "Reference", "Set against", "Held as credit Rs"})
	for _, p := range st.Payments {
		var parts []string
		for _, a := range p.Allocs {
			parts = append(parts, "ticket "+a.Ticket+" "+FormatRupees(a.Amount))
		}
		rows = append(rows, []string{strconv.Itoa(p.Seq), p.Date, FormatRupees(p.Amount), p.For, safe(p.Reference), safe(strings.Join(parts, "; ")), FormatRupees(p.Unapplied)})
	}
	tt := st.Totals
	rows = append(rows, []string{},
		[]string{"Cane price due Rs", FormatRupees(tt.Due)},
		[]string{"Paid against cane price Rs", FormatRupees(tt.PaidPrice)},
		[]string{"Unpaid Rs", FormatRupees(tt.Unpaid)},
		[]string{"Of which past the payment date Rs", FormatRupees(tt.Overdue)},
		[]string{"Interest counted Rs", FormatRupees(tt.InterestAccrued)},
		[]string{"Interest received Rs", FormatRupees(tt.InterestPaid)},
		[]string{"Interest outstanding Rs", FormatRupees(tt.InterestOutstanding)},
		[]string{"Paid beyond the cane recorded Rs", FormatRupees(tt.Credit)},
		[]string{"Tickets with no price", strconv.Itoa(tt.UnknownTickets)},
	)
	for _, w := range st.Warnings {
		rows = append(rows, []string{"Note", safe(w)})
	}
	if err := out.WriteAll(rows); err != nil {
		return err
	}
	out.Flush()
	return out.Error()
}

func rsCell(v int64) string {
	if v == 0 {
		return ""
	}
	return FormatRupees(v)
}

func pctCell(v int64) string {
	if v == 0 {
		return ""
	}
	return FormatPercent(v)
}

func kgCell(v int64) string {
	if v == 0 {
		return ""
	}
	return strconv.FormatInt(v, 10)
}

// safe stops a typed name or note being read as a formula by a spreadsheet.
func safe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}
