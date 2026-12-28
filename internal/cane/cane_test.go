package cane

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// The clock every test runs at: 28 December 2026.
var now = time.Date(2026, 12, 28, 10, 0, 0, 0, time.Local)

const mill = "Shri Datta SSK"

// must fails the test (by panic) on an error the test did not expect.
func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func delivery(ticket, date string, gross, tare int64) Delivery {
	return Delivery{Mill: mill, Grower: "Ram Singh", GrowerCode: "G-12", Ticket: ticket, Permit: "P-55", Date: date, GrossKg: gross, TareKg: tare, Variety: "Co 86032"}
}

func pay(date string, rupees int64) Payment {
	return Payment{Mill: mill, Grower: "Ram Singh", GrowerCode: "G-12", Date: date, Amount: rupees * 100, For: ForPrice}
}

func terms(recovery int64) Terms {
	return Terms{Mill: mill, Season: "2026-27", Recovery: recovery, Agreement: AgreementNone}
}

// workedExample is the case on the docs page: two tickets, two payments.
func workedExample(t *testing.T) *Register {
	r := New()
	must(r.SetTerms(terms(1047), now))
	must(r.AddDelivery(delivery("T-101", "2026-11-02", 12480, 4030), 0, "", now))
	must(r.AddDelivery(delivery("T-117", "2026-11-10", 11960, 3990), 0, "", now))
	must(r.AddPayment(pay("2026-11-20", 20000), 0, "", now))
	must(r.AddPayment(pay("2026-12-05", 25000), 0, "", now))
	return r
}

var key = AccountKey(mill, "Ram Singh", "G-12")

func TestFRPFormula(t *testing.T) {
	p := BuiltInPrices()[1] // 2026-27
	cases := map[int64]int64{
		1025: 36500, // the base
		1047: 37283, // 365 + 3.56 × 2.2 = 372.832 → 372.83
		1035: 36856, // one whole step up
		980:  34898, // 365 − 3.56 × 4.5 = 348.98
		950:  33830, // exactly the floor recovery gives the notified floor
		949:  33830, // below it: the floor, no further reduction
		800:  33830,
	}
	for rec, want := range cases {
		if got := FRP(p, rec); got != want {
			t.Errorf("FRP at %s%% = %s, want %s", FormatPercent(rec), FormatRupees(got), FormatRupees(want))
		}
	}
	old := BuiltInPrices()[0] // 2025-26
	if got := FRP(old, 950); got != 32905 {
		t.Errorf("2025-26 FRP at 9.5%% = %d, want 32905", got)
	}
	for _, p := range BuiltInPrices() {
		if m := FloorMismatch(p); m != "" {
			t.Errorf("built-in %s: %s", p.Season, m)
		}
		if p.Confirmed {
			t.Errorf("built-in %s must start unconfirmed", p.Season)
		}
	}
	p.Floor = 34000
	if FloorMismatch(p) == "" {
		t.Error("a floor that disagrees with the formula must be reported")
	}
}

func TestSeasonOfDeliveryDate(t *testing.T) {
	for date, want := range map[string]string{"2026-09-30": "2025-26", "2026-10-01": "2026-27", "2027-01-15": "2026-27", "2027-09-30": "2026-27"} {
		if got := SeasonOf(date); got != want {
			t.Errorf("SeasonOf(%s) = %s, want %s", date, got, want)
		}
	}
	if ValidSeason("2026-28") == nil || ValidSeason("2026-27") != nil {
		t.Error("ValidSeason")
	}
}

func TestBasisHigherPriceAndUnknowns(t *testing.T) {
	r := New()
	if b := r.Basis(mill, "2026-27"); b.Applied != 0 || !strings.Contains(b.Why, "recovery") {
		t.Errorf("no recovery must give no price, got %+v", b)
	}
	if b := r.Basis(mill, "2019-20"); b.Applied != 0 || !strings.Contains(b.Why, "no FRP figures") {
		t.Errorf("a season with no figures must give no price, got %+v", b)
	}
	tm := terms(1025)
	tm.HigherPrice, tm.HigherBasis = 40000, "State price"
	must(r.SetTerms(tm, now))
	if b := r.Basis(mill, "2026-27"); b.Applied != 40000 {
		t.Errorf("a higher State price must apply, got %d", b.Applied)
	}
	tm.HigherPrice = 30000
	must(r.SetTerms(tm, now))
	if b := r.Basis("shri  datta ssk", "2026-27"); b.Applied != 36500 || !strings.Contains(b.Why, "forbids") {
		t.Errorf("a price below the FRP must not apply, got %+v", b)
	}
}

func TestWorkedExample(t *testing.T) {
	st := must(workedExample(t).Statement(key, "2026-12-28"))
	t1, t2 := st.Tickets[0], st.Tickets[1]
	if t1.NetKg != 8450 || t1.Amount != 3150414 || t1.DueBy != "2026-11-16" {
		t.Fatalf("T-101 %+v", t1)
	}
	if t2.NetKg != 7970 || t2.Amount != 2971455 || t2.DueBy != "2026-11-24" {
		t.Fatalf("T-117 %+v", t2)
	}
	// T-101: ₹20,000 four days late, ₹11,504.14 nineteen days late.
	if t1.Unpaid != 0 || t1.PaidLate != 3150414 || t1.Interest != 12270 || t1.Status != StatusPaidLate {
		t.Errorf("T-101 %+v", t1)
	}
	// T-117: ₹13,495.86 eleven days late, ₹16,218.69 still unpaid 34 days late.
	if t2.Unpaid != 1621869 || t2.DaysLate != 34 || t2.Interest != 28763 || t2.Status != StatusOverdue {
		t.Errorf("T-117 %+v", t2)
	}
	tt := st.Totals
	if tt.Due != 6121869 || tt.PaidPrice != 4500000 || tt.Unpaid != 1621869 || tt.Overdue != 1621869 || tt.InterestAccrued != 41033 {
		t.Errorf("totals %+v", tt)
	}
	if !st.Draft {
		t.Error("an unconfirmed season price must stamp the statement DRAFT")
	}
}

func TestDayFourteenIsOnTimeDayFifteenIsLate(t *testing.T) {
	for _, c := range []struct {
		paid string
		late int64
	}{{"2026-11-16", 0}, {"2026-11-17", 1}} {
		r := New()
		must(r.SetTerms(terms(1025), now))
		must(r.AddDelivery(delivery("T-1", "2026-11-02", 10100, 100), 0, "", now)) // 100 qtl = ₹36,500
		must(r.AddPayment(pay(c.paid, 36500), 0, "", now))
		st := must(r.Statement(key, "2026-12-28"))
		tk := st.Tickets[0]
		want := int64(0)
		if c.late == 1 {
			want = 1500 // ₹36,500 × 15% / 365 = ₹15.00 for one day
		}
		if tk.DaysLate != c.late || tk.Interest != want || tk.Unpaid != 0 {
			t.Errorf("paid %s: days late %d interest %d, want %d and %d", c.paid, tk.DaysLate, tk.Interest, c.late, want)
		}
	}
}

func TestReplayOrderDoesNotMatter(t *testing.T) {
	inOrder := workedExample(t)
	shuffled := New()
	must(shuffled.AddPayment(pay("2026-12-05", 25000), 0, "", now))
	must(shuffled.AddDelivery(delivery("T-117", "2026-11-10", 11960, 3990), 0, "", now))
	must(shuffled.AddPayment(pay("2026-11-20", 20000), 0, "", now))
	must(shuffled.AddDelivery(delivery("T-101", "2026-11-02", 12480, 4030), 0, "", now))
	must(shuffled.SetTerms(terms(1047), now))
	a := must(inOrder.Statement(key, "2026-12-28")).Totals
	b := must(shuffled.Statement(key, "2026-12-28")).Totals
	if a != b {
		t.Fatalf("recording order changed the totals:\n%+v\n%+v", a, b)
	}

	// A correction recorded late gives the same result as the right figure recorded first.
	late := workedExample(t)
	wrong := must(late.AddDelivery(delivery("T-130", "2026-11-12", 9000, 3000), 0, "", now))
	must(late.AddPayment(pay("2026-12-20", 1000), 0, "", now))
	must(late.AddDelivery(delivery("T-130", "2026-11-12", 9500, 3000), wrong.Seq, "gross misread", now))
	right := workedExample(t)
	must(right.AddDelivery(delivery("T-130", "2026-11-12", 9500, 3000), 0, "", now))
	must(right.AddPayment(pay("2026-12-20", 1000), 0, "", now))
	a = must(late.Statement(key, "2026-12-28")).Totals
	b = must(right.Statement(key, "2026-12-28")).Totals
	if a != b {
		t.Fatalf("a late correction changed the totals:\n%+v\n%+v", a, b)
	}
}

func TestAdvanceBecomesCreditUsedOnTime(t *testing.T) {
	r := New()
	must(r.SetTerms(terms(1025), now))
	must(r.AddPayment(pay("2026-10-20", 50000), 0, "", now))
	must(r.AddDelivery(delivery("T-1", "2026-11-02", 10100, 100), 0, "", now))
	st := must(r.Statement(key, "2026-12-28"))
	if tk := st.Tickets[0]; tk.Unpaid != 0 || tk.Interest != 0 || tk.Status != StatusPaidOnTime {
		t.Errorf("advance not used: %+v", tk)
	}
	if st.Totals.Credit != 1350000 || len(st.Warnings) == 0 {
		t.Errorf("the ₹13,500 left over must show as credit with a warning: %+v", st.Totals)
	}
}

func TestUnknownPriceIsNeverReportedAsPaid(t *testing.T) {
	r := New() // no recovery entered for the mill
	must(r.AddDelivery(delivery("T-1", "2026-11-02", 10100, 100), 0, "", now))
	must(r.AddPayment(pay("2026-11-05", 10000), 0, "", now))
	st := must(r.Statement(key, "2026-12-28"))
	if !st.Incomplete || !st.Draft || st.Tickets[0].Status != StatusPriceUnknown || st.Totals.UnknownTickets != 1 {
		t.Errorf("unknown price must be loud: %+v", st)
	}
	over := r.Overdue("2026-12-28")
	if len(over) != 1 || !over[0].Unjudged {
		t.Errorf("an unpriced ticket past its date must appear on the overdue list as unjudged: %+v", over)
	}
}

func TestDraftUntilConfirmed(t *testing.T) {
	r := workedExample(t)
	p := BuiltInPrices()[1]
	p.Confirmed = true
	must(r.SetPrice(p, now))
	if st := must(r.Statement(key, "2026-12-28")); st.Draft {
		t.Errorf("confirmed figures must lift the DRAFT stamp: %v", st.DraftWhy)
	}
}

func TestDuplicateTicketRefused(t *testing.T) {
	r := workedExample(t)
	d := delivery("t 101", "2026-11-03", 12000, 4000)
	d.Mill = "shri datta s.s.k."
	if _, err := r.AddDelivery(d, 0, "", now); err == nil || !strings.Contains(err.Error(), "already entry 2") {
		t.Fatalf("the same ticket typed another way must be refused, got %v", err)
	}
	if _, err := r.AddDelivery(delivery("T-101", "2026-11-02", 12490, 4030), 2, "slip reread", now); err != nil {
		t.Fatalf("correcting the ticket itself must be allowed: %v", err)
	}
}

func TestAppendOnlyCorrectionsAndVoids(t *testing.T) {
	r := workedExample(t)
	if _, err := r.AddDelivery(delivery("T-101", "2026-11-02", 12490, 4030), 2, "", now); err == nil {
		t.Error("a correction without a reason must be refused")
	}
	c := must(r.AddDelivery(delivery("T-101", "2026-11-02", 12490, 4030), 2, "slip reread", now))
	if _, err := r.AddDelivery(delivery("T-101", "2026-11-02", 12500, 4030), 2, "again", now); err == nil {
		t.Error("correcting an already-superseded entry must be refused")
	}
	if _, err := r.AddPayment(pay("2026-11-20", 1), c.Seq, "x", now); err == nil {
		t.Error("a payment cannot supersede a delivery")
	}
	v := must(r.Void(5, "duplicate bank entry", now))
	if _, err := r.Void(5, "again", now); err == nil {
		t.Error("voiding twice must be refused")
	}
	states := r.States()
	if states[2] != (EntryState{StateSuperseded, c.Seq}) || states[5] != (EntryState{StateVoided, v.Seq}) {
		t.Errorf("states %+v", states)
	}
	if len(r.Entries) != 7 || r.Entries[1].Delivery.GrossKg != 12480 {
		t.Error("the original entry must still be in the register, unchanged")
	}
	st := must(r.Statement(key, "2026-12-28"))
	if st.Totals.PaidPrice != 2000000 || st.Tickets[0].NetKg != 8460 {
		t.Errorf("void and correction not applied: %+v", st.Totals)
	}
}

func TestDeliveryValidation(t *testing.T) {
	r := New()
	bad := map[string]Delivery{
		"gross not above tare": delivery("A", "2026-11-02", 4000, 4000),
		"no tare":              delivery("B", "2026-11-02", 4000, 0),
		"future date":          delivery("C", "2026-12-29", 9000, 4000),
		"no ticket":            delivery("", "2026-11-02", 9000, 4000),
	}
	for name, d := range bad {
		if _, err := r.AddDelivery(d, 0, "", now); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := r.AddPayment(Payment{Mill: mill, Grower: "x", Date: "2026-11-01", Amount: 100, For: "interest-and-price"}, 0, "", now); err == nil {
		t.Error("an unknown payment category must be refused")
	}
	if _, err := ParseKg("8450.5"); err == nil {
		t.Error("a fractional kilogram must be refused, not rounded")
	}
}

func TestWeightGapFlagged(t *testing.T) {
	r := New()
	must(r.SetTerms(terms(1025), now))
	d := delivery("T-1", "2026-11-02", 10100, 100)
	d.SlipNetKg = 9950
	must(r.AddDelivery(d, 0, "", now))
	tk := must(r.Statement(key, "2026-12-28")).Tickets[0]
	if tk.NetKg != 10000 || tk.GapKg != 50 || tk.GapValue != 18250 {
		t.Errorf("gap %+v", tk)
	}
}

func TestInterestUnderOnePaisaIsSaid(t *testing.T) {
	r := New()
	must(r.SetTerms(terms(1025), now))
	must(r.AddDelivery(delivery("T-1", "2026-11-02", 101, 100), 0, "", now)) // 1 kg = ₹3.65
	must(r.AddPayment(Payment{Mill: mill, Grower: "Ram Singh", GrowerCode: "G-12", Date: "2026-11-17", Amount: 365, For: ForPrice}, 0, "", now))
	st := must(r.Statement(key, "2026-12-28"))
	if tk := st.Tickets[0]; tk.Interest != 0 || !tk.TinyLate || tk.Status != StatusPaidLate {
		t.Errorf("%+v", tk)
	}
}

func TestInterestPaymentDoesNotPayCane(t *testing.T) {
	r := workedExample(t)
	ip := pay("2026-12-20", 100)
	ip.For = ForInterest
	must(r.AddPayment(ip, 0, "", now))
	st := must(r.Statement(key, "2026-12-28"))
	if st.Totals.PaidPrice != 4500000 || st.Totals.InterestPaid != 10000 || st.Totals.InterestOutstanding != 31033 {
		t.Errorf("%+v", st.Totals)
	}
}

func TestNamesTypedTwoWays(t *testing.T) {
	r := New()
	d := delivery("T-1", "2026-11-02", 10100, 100)
	d.GrowerCode, d.Grower = "", "Ram  Singh"
	must(r.AddDelivery(d, 0, "", now))
	p := pay("2026-11-05", 10)
	p.GrowerCode, p.Grower = "", "ram-singh"
	must(r.AddPayment(p, 0, "", now))
	d2 := delivery("T-2", "2026-11-03", 10100, 100)
	d2.GrowerCode, d2.Grower = "", "Ram Sing"
	must(r.AddDelivery(d2, 0, "", now))
	if n := len(r.Accounts()); n != 2 {
		t.Fatalf("spacing and case must not split an account; got %d accounts", n)
	}
	st := must(r.Statement(AccountKey(mill, "ram singh", ""), "2026-12-28"))
	if len(st.Spellings) != 2 || len(st.LookAlikes) != 1 || st.LookAlikes[0].Grower != "Ram Sing" {
		t.Errorf("spellings %v look-alikes %+v", st.Spellings, st.LookAlikes)
	}
}

func TestChangesNameRepricedTickets(t *testing.T) {
	before := workedExample(t)
	raw, _ := json.Marshal(before)
	after := New()
	_ = json.Unmarshal(raw, after)
	must(after.SetTerms(terms(1025), now))
	ch := Changes(before, after, "2026-12-28")
	if len(ch) != 2 || ch[0].Before != 3150414 || ch[0].After != 3084250 {
		t.Errorf("%+v", ch)
	}
}

func TestAsOfLeavesOutLaterEntries(t *testing.T) {
	st := must(workedExample(t).Statement(key, "2026-11-30"))
	if st.Later != 1 || st.Totals.PaidPrice != 2000000 {
		t.Errorf("later %d paid %d", st.Later, st.Totals.PaidPrice)
	}
	// On 30 Nov T-101 is 14 days late on ₹11,504.14 and T-117 6 days late on all of it.
	if st.Tickets[0].DaysLate != 14 || st.Tickets[1].DaysLate != 6 {
		t.Errorf("%+v", st.Tickets)
	}
}

func TestCheckRefusesDamagedFiles(t *testing.T) {
	r := workedExample(t)
	if err := r.Check(); err != nil {
		t.Fatal(err)
	}
	r.Entries = r.Entries[1:]
	if r.Check() == nil {
		t.Error("a cut file must be refused")
	}
	if (&Register{Format: "x"}).Check() == nil {
		t.Error("a foreign file must be refused")
	}
}

func TestCSVDraftAndFormulaSafe(t *testing.T) {
	r := workedExample(t)
	d := delivery("=HYPERLINK(1)", "2026-11-12", 9000, 3000)
	must(r.AddDelivery(d, 0, "", now))
	var buf bytes.Buffer
	if err := WriteStatementCSV(&buf, must(r.Statement(key, "2026-12-28"))); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.HasPrefix(out, "DRAFT") || !strings.Contains(out, "'=HYPERLINK") || !strings.Contains(out, "16,218.69") {
		t.Errorf("csv:\n%s", out)
	}
}

// Review: a law change moves every due date and interest figure but no cane
// price; its preview used to say it changed nothing.
func TestLawChangePreviewNamesMovedTickets(t *testing.T) {
	before := workedExample(t)
	raw, _ := json.Marshal(before)
	after := New()
	_ = json.Unmarshal(raw, after)
	must(after.SetLaw(Law{PaymentDays: 7, InterestBp: 1800}, "test", now))
	ch := Changes(before, after, "2026-12-28")
	if len(ch) != 2 {
		t.Fatalf("a law change must name the tickets whose due date and interest move: %+v", ch)
	}
	// T-101: due 16 Nov becomes 9 Nov; interest ₹122.70 at 15% becomes (20,000×11 + 11,504.14×26) × 18% ÷ 365 = ₹255.998, so ₹256.00.
	if c := ch[0]; c.DueBefore != "2026-11-16" || c.DueAfter != "2026-11-09" || c.InterestBefore != 12270 || c.InterestAfter != 25600 || c.Before != c.After {
		t.Errorf("%+v", c)
	}
}

// Review: a payment typed without the grower code lands in a look-alike
// account. The overdue list and the CSV must say so beside the ticket, or a
// paid ticket reads as overdue with interest.
func TestLookAlikeIsNamedOnOverdueAndInCSV(t *testing.T) {
	r := New()
	must(r.SetTerms(terms(1025), now))
	must(r.AddDelivery(delivery("T-1", "2026-11-02", 10100, 100), 0, "", now)) // code G-12
	p := pay("2026-11-10", 36500)
	p.GrowerCode = ""
	must(r.AddPayment(p, 0, "", now))
	rows := r.Overdue("2026-12-28")
	if len(rows) != 1 || len(rows[0].LookAlikes) != 1 || rows[0].LookAlikes[0].GrowerCode != "" {
		t.Fatalf("overdue row must name the look-alike account: %+v", rows)
	}
	var buf bytes.Buffer
	if err := WriteStatementCSV(&buf, must(r.Statement(key, "2026-12-28"))); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "Look-alike account kept separate: Ram Singh at "+mill) {
		t.Errorf("csv must carry the look-alike warning:\n%s", buf.String())
	}
}

// Review: values the date and weight arithmetic relies on are checked when a
// file is opened, not only when typed.
func TestCheckRefusesDamagedFields(t *testing.T) {
	for name, damage := range map[string]func(r *Register){
		"short date":    func(r *Register) { r.Entries[1].Delivery.Date = "2026-11-0" },
		"tare > gross":  func(r *Register) { r.Entries[1].Delivery.TareKg = 99999 },
		"no tare":       func(r *Register) { r.Entries[1].Delivery.TareKg = 0 },
		"payment date":  func(r *Register) { r.Entries[3].Payment.Date = "" },
		"zero payment":  func(r *Register) { r.Entries[3].Payment.Amount = 0 },
		"unknown 'for'": func(r *Register) { r.Entries[3].Payment.For = "bonus" },
	} {
		r := workedExample(t)
		damage(r)
		if r.Check() == nil {
			t.Errorf("%s: a damaged entry passed the check", name)
		}
	}
}
