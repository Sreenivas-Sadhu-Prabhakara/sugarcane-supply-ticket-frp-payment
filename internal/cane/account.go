package cane

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
)

// AccountKey identifies one grower's account with one mill. Where a grower code
// is given it decides (two growers may share a name); otherwise the name does.
// Both are folded by Key, so spacing and case never split an account.
func AccountKey(mill, grower, code string) string {
	if Key(code) != "" {
		return Key(mill) + "|c:" + Key(code)
	}
	return Key(mill) + "|n:" + Key(grower)
}

// Alloc is one slice of a payment set against one ticket.
type Alloc struct {
	PaymentSeq int    `json:"paymentSeq"`
	TicketSeq  int    `json:"ticketSeq"`
	Ticket     string `json:"ticket"`
	Date       string `json:"date"` // when the money reached this ticket
	Amount     int64  `json:"amount"`
	DaysLate   int64  `json:"daysLate"`
}

// TicketLine is one supply ticket on a statement.
type TicketLine struct {
	Seq        int     `json:"seq"`
	Supersedes int     `json:"supersedes,omitempty"`
	Ticket     string  `json:"ticket"`
	Permit     string  `json:"permit,omitempty"`
	Date       string  `json:"date"`
	Season     string  `json:"season"`
	Variety    string  `json:"variety,omitempty"`
	Vehicle    string  `json:"vehicle,omitempty"`
	GrossKg    int64   `json:"grossKg"`
	TareKg     int64   `json:"tareKg"`
	NetKg      int64   `json:"netKg"`
	SlipNetKg  int64   `json:"slipNetKg,omitempty"`
	GapKg      int64   `json:"gapKg"`    // gross − tare − slip net, when the slip's net is entered
	GapValue   int64   `json:"gapValue"` // that gap at the applied price, paise
	Price      int64   `json:"price"`    // paise a quintal; 0 = unknown
	Amount     int64   `json:"amount"`   // paise; 0 when the price is unknown
	PriceKnown bool    `json:"priceKnown"`
	DueBy      string  `json:"dueBy"`
	Paid       int64   `json:"paid"`
	PaidLate   int64   `json:"paidLate"` // the part of Paid that arrived after DueBy
	Unpaid     int64   `json:"unpaid"`
	DaysLate   int64   `json:"daysLate"` // for an unpaid balance, days past DueBy at the as-of date; else the latest payment's lateness
	Interest   int64   `json:"interest"`
	TinyLate   bool    `json:"tinyLate"` // late, but the interest rounds to less than one paisa
	Status     string  `json:"status"`
	Allocs     []Alloc `json:"allocs"`
}

// Ticket statuses.
const (
	StatusPaidOnTime   = "paid on time"
	StatusPaidLate     = "paid late"
	StatusNotYetDue    = "not yet due"
	StatusOverdue      = "overdue"
	StatusPartNotDue   = "part paid, not yet due"
	StatusPriceUnknown = "price unknown"
)

// PaymentLine is one payment on a statement.
type PaymentLine struct {
	Seq        int     `json:"seq"`
	Supersedes int     `json:"supersedes,omitempty"`
	Date       string  `json:"date"`
	Amount     int64   `json:"amount"`
	For        string  `json:"for"`
	Reference  string  `json:"reference,omitempty"`
	Note       string  `json:"note,omitempty"`
	Allocs     []Alloc `json:"allocs"`
	Unapplied  int64   `json:"unapplied"` // held as credit at the as-of date
}

// Totals sum a statement. Interest is the sum of each ticket's interest,
// each rounded to the paisa.
type Totals struct {
	NetKg               int64 `json:"netKg"`
	Due                 int64 `json:"due"`
	PaidPrice           int64 `json:"paidPrice"`
	Unpaid              int64 `json:"unpaid"`
	Overdue             int64 `json:"overdue"`
	OverdueTickets      int   `json:"overdueTickets"`
	Credit              int64 `json:"credit"`
	InterestAccrued     int64 `json:"interestAccrued"`
	InterestPaid        int64 `json:"interestPaid"`
	InterestOutstanding int64 `json:"interestOutstanding"`
	UnknownTickets      int   `json:"unknownTickets"`
}

// Statement is one grower's account with one mill as of a date.
type Statement struct {
	AsOf       string        `json:"asOf"`
	Key        string        `json:"key"`
	Mill       string        `json:"mill"`
	Grower     string        `json:"grower"`
	GrowerCode string        `json:"growerCode,omitempty"`
	Spellings  []string      `json:"spellings"`
	LookAlikes []AccountRef  `json:"lookAlikes"`
	Law        Law           `json:"law"`
	Bases      []PriceBasis  `json:"bases"`
	Tickets    []TicketLine  `json:"tickets"`
	Payments   []PaymentLine `json:"payments"`
	Totals     Totals        `json:"totals"`
	Draft      bool          `json:"draft"`
	DraftWhy   []string      `json:"draftWhy"`
	Incomplete bool          `json:"incomplete"`
	Warnings   []string      `json:"warnings"`
	Later      int           `json:"later"` // entries dated after the as-of date, left out
}

// AccountRef names an account.
type AccountRef struct {
	Key        string `json:"key"`
	Mill       string `json:"mill"`
	Grower     string `json:"grower"`
	GrowerCode string `json:"growerCode,omitempty"`
}

// Label is "grower (code) at mill".
func (a AccountRef) Label() string {
	if a.GrowerCode != "" {
		return a.Grower + " (" + a.GrowerCode + ") at " + a.Mill
	}
	return a.Grower + " at " + a.Mill
}

func accountOf(e Entry) AccountRef {
	if e.Delivery != nil {
		d := e.Delivery
		return AccountRef{AccountKey(d.Mill, d.Grower, d.GrowerCode), d.Mill, d.Grower, d.GrowerCode}
	}
	p := e.Payment
	return AccountRef{AccountKey(p.Mill, p.Grower, p.GrowerCode), p.Mill, p.Grower, p.GrowerCode}
}

func entryDate(e Entry) string {
	if e.Delivery != nil {
		return e.Delivery.Date
	}
	return e.Payment.Date
}

// Accounts lists every account that has an active delivery or payment, with
// the latest spelling of its names, sorted by mill then grower.
func (r *Register) Accounts() []AccountRef {
	deliveries, payments := r.Active()
	seen := map[string]int{}
	var out []AccountRef
	for _, e := range append(deliveries, payments...) {
		a := accountOf(e)
		if i, ok := seen[a.Key]; ok {
			out[i] = a
			continue
		}
		seen[a.Key] = len(out)
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool {
		if Key(out[i].Mill) != Key(out[j].Mill) {
			return Key(out[i].Mill) < Key(out[j].Mill)
		}
		return Key(out[i].Grower) < Key(out[j].Grower)
	})
	return out
}

// distance is the edit distance between two short strings.
func distance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

func alike(a, b string) bool {
	if a == b {
		return true
	}
	if len([]rune(a)) < 5 || len([]rune(b)) < 5 {
		return false
	}
	return distance(a, b) <= 2 || strings.HasPrefix(a, b) || strings.HasPrefix(b, a) || strings.HasSuffix(a, b) || strings.HasSuffix(b, a)
}

// LookAlikes are other accounts whose mill and grower names nearly match this
// one's: likely the same grower typed two ways, whose deliveries and payments
// are then counted apart.
func (r *Register) LookAlikes(key string) []AccountRef {
	all := r.Accounts()
	var me *AccountRef
	for i := range all {
		if all[i].Key == key {
			me = &all[i]
		}
	}
	out := []AccountRef{}
	if me == nil {
		return out
	}
	for _, a := range all {
		if a.Key != key && alike(Key(a.Mill), Key(me.Mill)) && alike(Key(a.Grower), Key(me.Grower)) {
			out = append(out, a)
		}
	}
	return out
}

type event struct {
	date  string
	order int // deliveries before payments on the same day: money paid that day can pay that day's cane
	seq   int
	tic   int // index into tickets, or -1
	pay   int // index into payments, or -1
}

// Statement replays one account's deliveries and payments in the order of
// the dates they assert, never the order they were typed, so a payment
// recorded late gives the same result as one recorded on time.
//
// Payments for cane price are set against the oldest unpaid ticket first. A
// payment larger than what is then due is held as credit and used by the next
// tickets on their own delivery dates. A ticket whose price is unknown cannot
// take a payment, so the statement is then marked incomplete.
func (r *Register) Statement(key, asOf string) (Statement, error) {
	st := Statement{AsOf: asOf, Key: key, Law: r.CurrentLaw(), Spellings: []string{}, DraftWhy: []string{}, Warnings: []string{},
		Tickets: []TicketLine{}, Payments: []PaymentLine{}, Bases: []PriceBasis{}}
	deliveries, payments := r.Active()
	spell := map[string]bool{}
	found := false
	var interestPaid int64
	var events []event
	bases := map[string]PriceBasis{}
	all := append(deliveries, payments...)
	// Tickets and payments are listed in the order of the dates they assert.
	sort.SliceStable(all, func(i, j int) bool { return entryDate(all[i]) < entryDate(all[j]) })
	for _, e := range all {
		a := accountOf(e)
		if a.Key != key {
			continue
		}
		found = true
		st.Mill, st.Grower, st.GrowerCode = a.Mill, a.Grower, a.GrowerCode
		spell[a.Grower+" at "+a.Mill] = true
		if entryDate(e) > asOf {
			st.Later++
			continue
		}
		if d := e.Delivery; d != nil {
			season := SeasonOf(d.Date)
			b, ok := bases[season]
			if !ok {
				b = r.Basis(d.Mill, season)
				bases[season] = b
			}
			t := TicketLine{Seq: e.Seq, Supersedes: e.Supersedes, Ticket: d.Ticket, Permit: d.Permit, Date: d.Date, Season: season,
				Variety: d.Variety, Vehicle: d.Vehicle, GrossKg: d.GrossKg, TareKg: d.TareKg, NetKg: d.NetKg(), SlipNetKg: d.SlipNetKg,
				DueBy: AddDays(d.Date, st.Law.PaymentDays), Price: b.Applied, PriceKnown: b.Applied > 0, Allocs: []Alloc{}}
			if t.PriceKnown {
				t.Amount = Amount(t.NetKg, t.Price)
			}
			if d.SlipNetKg > 0 && d.SlipNetKg != t.NetKg {
				t.GapKg = t.NetKg - d.SlipNetKg
				if t.PriceKnown {
					t.GapValue = Amount(t.GapKg, t.Price)
				}
			}
			events = append(events, event{date: d.Date, order: 0, seq: e.Seq, tic: len(st.Tickets), pay: -1})
			st.Tickets = append(st.Tickets, t)
			continue
		}
		p := e.Payment
		if p.For == ForInterest {
			interestPaid += p.Amount
		}
		events = append(events, event{date: p.Date, order: 1, seq: e.Seq, tic: -1, pay: len(st.Payments)})
		st.Payments = append(st.Payments, PaymentLine{Seq: e.Seq, Supersedes: e.Supersedes, Date: p.Date, Amount: p.Amount, For: p.For,
			Reference: p.Reference, Note: p.Note, Allocs: []Alloc{}})
	}
	if !found {
		return Statement{}, fmt.Errorf("no account %q in the register", key)
	}
	sort.Slice(events, func(i, j int) bool {
		a, b := events[i], events[j]
		if a.date != b.date {
			return a.date < b.date
		}
		if a.order != b.order {
			return a.order < b.order
		}
		return a.seq < b.seq
	})

	// Replay. open holds indices of tickets with something still to pay, oldest first.
	type creditChunk struct {
		pay    int
		amount int64
	}
	var open []int
	var credit []creditChunk
	owing := make([]int64, len(st.Tickets))
	numer := make([]*big.Int, len(st.Tickets)) // Σ amount × days late, for interest
	for i := range numer {
		numer[i] = new(big.Int)
	}
	apply := func(ti, pi int, amount int64, date string) {
		t := &st.Tickets[ti]
		late := max(0, DaysBetween(t.DueBy, date))
		a := Alloc{PaymentSeq: st.Payments[pi].Seq, TicketSeq: t.Seq, Ticket: t.Ticket, Date: date, Amount: amount, DaysLate: late}
		t.Allocs = append(t.Allocs, a)
		st.Payments[pi].Allocs = append(st.Payments[pi].Allocs, a)
		t.Paid += amount
		if late > 0 {
			t.PaidLate += amount
			t.DaysLate = max(t.DaysLate, late)
			numer[ti].Add(numer[ti], new(big.Int).Mul(big.NewInt(amount), big.NewInt(late)))
		}
		owing[ti] -= amount
	}
	for _, ev := range events {
		if ev.tic >= 0 {
			t := &st.Tickets[ev.tic]
			if !t.PriceKnown {
				continue
			}
			owing[ev.tic] = t.Amount
			for owing[ev.tic] > 0 && len(credit) > 0 {
				take := min(owing[ev.tic], credit[0].amount)
				apply(ev.tic, credit[0].pay, take, t.Date)
				if credit[0].amount -= take; credit[0].amount == 0 {
					credit = credit[1:]
				}
			}
			if owing[ev.tic] > 0 {
				open = append(open, ev.tic)
			}
			continue
		}
		p := st.Payments[ev.pay]
		if p.For != ForPrice {
			continue
		}
		left := p.Amount
		for left > 0 && len(open) > 0 {
			ti := open[0]
			take := min(left, owing[ti])
			apply(ti, ev.pay, take, p.Date)
			left -= take
			if owing[ti] == 0 {
				open = open[1:]
			}
		}
		if left > 0 {
			credit = append(credit, creditChunk{ev.pay, left})
		}
	}
	for _, c := range credit {
		st.Payments[c.pay].Unapplied += c.amount
		st.Totals.Credit += c.amount
	}

	// Close each ticket at the as-of date.
	den := big.NewInt(10_000 * InterestDaysPerYear)
	for i := range st.Tickets {
		t := &st.Tickets[i]
		st.Totals.NetKg += t.NetKg
		if !t.PriceKnown {
			t.Status = StatusPriceUnknown
			st.Totals.UnknownTickets++
			continue
		}
		t.Unpaid = owing[i]
		if t.Unpaid > 0 {
			if late := DaysBetween(t.DueBy, asOf); late > 0 {
				t.DaysLate = late
				numer[i].Add(numer[i], new(big.Int).Mul(big.NewInt(t.Unpaid), big.NewInt(late)))
			}
		}
		n := new(big.Int).Mul(numer[i], big.NewInt(st.Law.InterestBp))
		t.Interest = divRound(n, den)
		t.TinyLate = t.Interest == 0 && numer[i].Sign() > 0 && st.Law.InterestBp > 0
		switch {
		case t.Unpaid > 0 && asOf > t.DueBy:
			t.Status = StatusOverdue
			st.Totals.Overdue += t.Unpaid
			st.Totals.OverdueTickets++
		case t.Unpaid > 0 && t.Paid > 0:
			t.Status = StatusPartNotDue
		case t.Unpaid > 0:
			t.Status = StatusNotYetDue
		case t.PaidLate > 0:
			t.Status = StatusPaidLate
		default:
			t.Status = StatusPaidOnTime
		}
		st.Totals.Due += t.Amount
		st.Totals.PaidPrice += t.Paid
		st.Totals.Unpaid += t.Unpaid
		st.Totals.InterestAccrued += t.Interest
	}
	st.Totals.InterestPaid = interestPaid
	st.Totals.InterestOutstanding = st.Totals.InterestAccrued - interestPaid

	// Price bases, draft stamp and warnings.
	seasons := make([]string, 0, len(bases))
	for s := range bases {
		seasons = append(seasons, s)
	}
	sort.Strings(seasons)
	for _, s := range seasons {
		b := bases[s]
		st.Bases = append(st.Bases, b)
		if b.HasSeason && !b.Confirmed {
			st.DraftWhy = append(st.DraftWhy, fmt.Sprintf("the FRP figures for %s have not been confirmed by you against the notification", s))
		}
		if b.Applied == 0 {
			st.Warnings = append(st.Warnings, fmt.Sprintf("Season %s: %s.", s, b.Why))
		}
		if b.FloorNote != "" {
			st.Warnings = append(st.Warnings, fmt.Sprintf("Season %s: %s.", s, b.FloorNote))
		}
		switch b.Agreement {
		case AgreementUnknown:
			st.Warnings = append(st.Warnings, fmt.Sprintf("Season %s: you have not said whether there is a written payment agreement with this mill. These figures assume there is none. Under %s a written agreement can set a different payment date.", s, PaymentClause))
		case AgreementWritten:
			st.Warnings = append(st.Warnings, fmt.Sprintf("Season %s: there is a written agreement with this mill. %s lets it set a different payment date; the overdue dates and interest here are counted from day %d of %s as written, so read them against your agreement.", s, PaymentClause, st.Law.PaymentDays, InterestClause))
		}
	}
	if st.Totals.UnknownTickets > 0 {
		st.Incomplete = true
		st.DraftWhy = append(st.DraftWhy, fmt.Sprintf("%d ticket(s) have no price, so no payment could be set against them and every total below will change", st.Totals.UnknownTickets))
	}
	if st.Law != DefaultLaw() {
		st.Warnings = append(st.Warnings, fmt.Sprintf("The payment period (%d days) or interest rate (%s%% a year) differs from the %s's 14 days and 15%%.", st.Law.PaymentDays, FormatPercent(st.Law.InterestBp), Order))
	}
	if st.Totals.Credit > 0 {
		st.Warnings = append(st.Warnings, fmt.Sprintf("The mill has paid ₹%s more than the cane recorded here is worth. Either a delivery is missing from this register or a price is lower than the mill's.", FormatRupees(st.Totals.Credit)))
	}
	if st.Totals.InterestOutstanding < 0 {
		st.Warnings = append(st.Warnings, fmt.Sprintf("Interest received (₹%s) is more than this tool counts as due (₹%s).", FormatRupees(interestPaid), FormatRupees(st.Totals.InterestAccrued)))
	}
	if st.Later > 0 {
		st.Warnings = append(st.Warnings, fmt.Sprintf("%d entry(ies) dated after %s are left out of this statement.", st.Later, asOf))
	}
	for _, t := range st.Tickets {
		if t.TinyLate {
			st.Warnings = append(st.Warnings, fmt.Sprintf("Ticket %s was paid late, but the interest comes to less than one paisa and shows as 0.00.", t.Ticket))
		}
	}
	st.Draft = len(st.DraftWhy) > 0
	for s := range spell {
		st.Spellings = append(st.Spellings, s)
	}
	sort.Strings(st.Spellings)
	st.LookAlikes = r.LookAlikes(key)
	// In the warnings, not only on screen, so the CSV and the overdue list carry them too.
	for _, a := range st.LookAlikes {
		st.Warnings = append(st.Warnings, fmt.Sprintf("Look-alike account kept separate: %s. Its deliveries and payments are not counted here; if it is the same grower, correct its entries so they match.", a.Label()))
	}
	return st, nil
}

// OverdueRow is one ticket unpaid past its due date, or one whose price is
// unknown and so cannot be judged.
type OverdueRow struct {
	Account    AccountRef   `json:"account"`
	Ticket     TicketLine   `json:"ticket"`
	Draft      bool         `json:"draft"`
	Unjudged   bool         `json:"unjudged"`
	LookAlikes []AccountRef `json:"lookAlikes"` // a payment typed under one of these is not set against this ticket
}

// Overdue lists every overdue ticket across all accounts, worst first, and
// every ticket past its due date whose price is unknown (it cannot be said to
// be paid).
func (r *Register) Overdue(asOf string) []OverdueRow {
	out := []OverdueRow{}
	for _, a := range r.Accounts() {
		st, err := r.Statement(a.Key, asOf)
		if err != nil {
			continue
		}
		for _, t := range st.Tickets {
			switch {
			case t.Status == StatusOverdue:
				out = append(out, OverdueRow{Account: a, Ticket: t, Draft: st.Draft, LookAlikes: st.LookAlikes})
			case t.Status == StatusPriceUnknown && asOf > t.DueBy:
				out = append(out, OverdueRow{Account: a, Ticket: t, Draft: st.Draft, Unjudged: true, LookAlikes: st.LookAlikes})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Unjudged != out[j].Unjudged {
			return out[i].Unjudged
		}
		return out[i].Ticket.DaysLate > out[j].Ticket.DaysLate
	})
	return out
}

// Change is one ticket whose amount, due date or interest a price, terms or
// law change would move.
type Change struct {
	Seq            int    `json:"seq"`
	Ticket         string `json:"ticket"`
	Grower         string `json:"grower"`
	Mill           string `json:"mill"`
	Before         int64  `json:"before"` // paise; 0 = unknown
	After          int64  `json:"after"`
	DueBefore      string `json:"dueBefore"`
	DueAfter       string `json:"dueAfter"`
	InterestBefore int64  `json:"interestBefore"` // paise, counted to asOf
	InterestAfter  int64  `json:"interestAfter"`
}

// lines is every active ticket as its account's statement shows it at asOf.
func (r *Register) lines(asOf string) map[int]TicketLine {
	out := map[int]TicketLine{}
	for _, a := range r.Accounts() {
		if st, err := r.Statement(a.Key, asOf); err == nil {
			for _, t := range st.Tickets {
				out[t.Seq] = t
			}
		}
	}
	return out
}

// Changes lists the tickets whose amount, due date or interest at asOf
// differs between two registers: used to show, before a price, terms or law
// change is saved, which tickets it moves.
func Changes(before, after *Register, asOf string) []Change {
	a, b := before.lines(asOf), after.lines(asOf)
	deliveries, _ := after.Active()
	out := []Change{}
	for _, e := range deliveries {
		x, y := a[e.Seq], b[e.Seq]
		if x.Amount != y.Amount || x.DueBy != y.DueBy || x.Interest != y.Interest {
			out = append(out, Change{e.Seq, e.Delivery.Ticket, e.Delivery.Grower, e.Delivery.Mill, x.Amount, y.Amount, x.DueBy, y.DueBy, x.Interest, y.Interest})
		}
	}
	return out
}
