package cane

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Kind is what one register entry records.
type Kind string

const (
	KindDelivery Kind = "delivery" // a supply ticket: cane weighed in at the mill or a collection centre
	KindPayment  Kind = "payment"  // money the mill paid (or set off) against cane price or interest
	KindVoid     Kind = "void"     // withdraws an earlier delivery or payment, with a reason
	KindPrice    Kind = "price"    // the FRP figures for a season were set or confirmed
	KindTerms    Kind = "terms"    // a mill's recovery, higher price or agreement for a season was set
	KindLaw      Kind = "law"      // the payment period or interest rate was changed
)

// Paid-for categories of a payment.
const (
	ForPrice    = "price"
	ForInterest = "interest"
)

// Agreement is whether grower and mill have a written agreement on payment,
// which clause 3(3) says displaces the fourteen days.
const (
	AgreementUnknown = "unknown"
	AgreementNone    = "none"
	AgreementWritten = "written"
)

// Delivery is one supply ticket as the weighbridge slip shows it. Net weight
// is never typed: it is gross minus tare.
type Delivery struct {
	Mill       string `json:"mill"`
	Grower     string `json:"grower"`
	GrowerCode string `json:"growerCode,omitempty"`
	Permit     string `json:"permit,omitempty"`
	Ticket     string `json:"ticket"`
	Date       string `json:"date"` // date of delivery, as the grower or slip states it
	GrossKg    int64  `json:"grossKg"`
	TareKg     int64  `json:"tareKg"`
	SlipNetKg  int64  `json:"slipNetKg,omitempty"` // the net the mill printed, if different checking is wanted; 0 = not entered
	Variety    string `json:"variety,omitempty"`
	Vehicle    string `json:"vehicle,omitempty"`
	Note       string `json:"note,omitempty"`
}

// NetKg is gross minus tare.
func (d Delivery) NetKg() int64 { return d.GrossKg - d.TareKg }

// Payment is one payment by the mill, or one amount the mill set off on the
// grower's behalf (a loan recovery, harvesting and transport), as the grower's
// bank or the mill's statement shows it.
type Payment struct {
	Mill       string `json:"mill"`
	Grower     string `json:"grower"`
	GrowerCode string `json:"growerCode,omitempty"`
	Date       string `json:"date"`
	Amount     int64  `json:"amount"` // paise
	For        string `json:"for"`    // ForPrice or ForInterest
	Reference  string `json:"reference,omitempty"`
	Note       string `json:"note,omitempty"`
}

// Terms is what governs one mill's price in one season.
type Terms struct {
	Mill        string `json:"mill"`
	Season      string `json:"season"`
	Recovery    int64  `json:"recovery"`              // hundredths of a per cent; 0 = not known yet
	HigherPrice int64  `json:"higherPrice,omitempty"` // paise per quintal: a State price or an agreed price; 0 = none
	HigherBasis string `json:"higherBasis,omitempty"` // what the higher price is, in the operator's words
	Agreement   string `json:"agreement"`
}

// Entry is one line of the register. Entries are only ever appended. A
// correction is a new entry that names the one it supersedes; a withdrawal is
// a void entry that names its target. Nothing is edited or deleted.
type Entry struct {
	Seq        int          `json:"seq"`
	RecordedAt string       `json:"recordedAt"` // when it was typed in: separate from any date it asserts
	Kind       Kind         `json:"kind"`
	Supersedes int          `json:"supersedes,omitempty"`
	Target     int          `json:"target,omitempty"`
	Reason     string       `json:"reason,omitempty"`
	Delivery   *Delivery    `json:"delivery,omitempty"`
	Payment    *Payment     `json:"payment,omitempty"`
	Price      *SeasonPrice `json:"price,omitempty"`
	Terms      *Terms       `json:"terms,omitempty"`
	Law        *Law         `json:"law,omitempty"`
}

// Register is the whole data file.
type Register struct {
	Format  string  `json:"format"`
	Entries []Entry `json:"entries"`
}

// FormatTag names the shape of the data file.
const FormatTag = "sugarcane-frp-register-v1"

// New is an empty register.
func New() *Register { return &Register{Format: FormatTag, Entries: []Entry{}} }

// Check refuses a file this tool did not write or cannot trust: a wrong format
// tag, entries out of sequence, or an entry missing what its kind needs.
func (r *Register) Check() error {
	if r.Format != FormatTag {
		return fmt.Errorf("the data file is not a %s register (it says %q)", FormatTag, r.Format)
	}
	for i, e := range r.Entries {
		if e.Seq != i+1 {
			return fmt.Errorf("entry %d of the data file carries number %d: the file has been cut or reordered", i+1, e.Seq)
		}
		ok := map[Kind]bool{
			KindDelivery: e.Delivery != nil, KindPayment: e.Payment != nil, KindVoid: e.Target > 0,
			KindPrice: e.Price != nil, KindTerms: e.Terms != nil, KindLaw: e.Law != nil,
		}
		if e.Supersedes >= e.Seq || e.Target >= e.Seq || e.Supersedes < 0 || e.Target < 0 {
			return fmt.Errorf("entry %d of the data file points forward to an entry that does not exist yet", e.Seq)
		}
		if v, known := ok[e.Kind]; !known || !v {
			return fmt.Errorf("entry %d of the data file is damaged (kind %q)", e.Seq, e.Kind)
		}
		// The date and weight arithmetic trusts these; a hand-damaged value would give a nonsense due date or a negative amount.
		if d := e.Delivery; e.Kind == KindDelivery && (!isDate(d.Date) || d.TareKg <= 0 || d.GrossKg <= d.TareKg || d.GrossKg > MaxKg) {
			return fmt.Errorf("entry %d of the data file is damaged (delivery date %q, gross %d kg, tare %d kg)", e.Seq, d.Date, d.GrossKg, d.TareKg)
		}
		if p := e.Payment; e.Kind == KindPayment && (!isDate(p.Date) || p.Amount <= 0 || p.Amount > MaxAmount || (p.For != ForPrice && p.For != ForInterest)) {
			return fmt.Errorf("entry %d of the data file is damaged (payment date %q, amount %d paise, for %q)", e.Seq, p.Date, p.Amount, p.For)
		}
	}
	return nil
}

func isDate(s string) bool { d, err := ParseDate(s); return err == nil && d == s }

// ---------- states ----------

// State of a delivery or payment entry.
const (
	StateActive     = "active"
	StateSuperseded = "superseded"
	StateVoided     = "voided"
)

// States maps each delivery and payment to whether it still counts, and if
// not, which entry replaced or withdrew it.
func (r *Register) States() map[int]EntryState {
	out := map[int]EntryState{}
	for _, e := range r.Entries {
		if e.Kind == KindDelivery || e.Kind == KindPayment {
			out[e.Seq] = EntryState{State: StateActive}
		}
		switch {
		case e.Supersedes > 0:
			out[e.Supersedes] = EntryState{State: StateSuperseded, By: e.Seq}
		case e.Kind == KindVoid:
			out[e.Target] = EntryState{State: StateVoided, By: e.Seq}
		}
	}
	return out
}

// EntryState is the standing of one delivery or payment.
type EntryState struct {
	State string `json:"state"`
	By    int    `json:"by,omitempty"`
}

func (r *Register) entry(seq int) *Entry {
	if seq < 1 || seq > len(r.Entries) {
		return nil
	}
	return &r.Entries[seq-1]
}

// Active returns the deliveries and payments that still count.
func (r *Register) Active() (deliveries, payments []Entry) {
	states := r.States()
	for _, e := range r.Entries {
		if states[e.Seq].State != StateActive {
			continue
		}
		switch e.Kind {
		case KindDelivery:
			deliveries = append(deliveries, e)
		case KindPayment:
			payments = append(payments, e)
		}
	}
	return deliveries, payments
}

// Prices returns the FRP figures in force for each season: the built-in ones,
// each replaced by the latest price entry for that season.
func (r *Register) Prices() map[string]SeasonPrice {
	out := map[string]SeasonPrice{}
	for _, p := range BuiltInPrices() {
		out[p.Season] = p
	}
	for _, e := range r.Entries {
		if e.Kind == KindPrice {
			out[e.Price.Season] = *e.Price
		}
	}
	return out
}

// TermsFor is the latest terms entry for a mill (matched by Key) and season.
func (r *Register) TermsFor(mill, season string) (Terms, bool) {
	var found Terms
	ok := false
	for _, e := range r.Entries {
		if e.Kind == KindTerms && Key(e.Terms.Mill) == Key(mill) && e.Terms.Season == season {
			found, ok = *e.Terms, true
		}
	}
	return found, ok
}

// AllTerms is the latest terms for every mill and season, in first-set order.
func (r *Register) AllTerms() []Terms {
	idx := map[string]int{}
	var out []Terms
	for _, e := range r.Entries {
		if e.Kind != KindTerms {
			continue
		}
		k := Key(e.Terms.Mill) + "|" + e.Terms.Season
		if i, ok := idx[k]; ok {
			out[i] = *e.Terms
			continue
		}
		idx[k] = len(out)
		out = append(out, *e.Terms)
	}
	return out
}

// CurrentLaw is the latest law entry, or the Order's own figures.
func (r *Register) CurrentLaw() Law {
	law := DefaultLaw()
	for _, e := range r.Entries {
		if e.Kind == KindLaw {
			law = *e.Law
		}
	}
	return law
}

// ---------- appending ----------

func (r *Register) append(e Entry, now time.Time) Entry {
	e.Seq = len(r.Entries) + 1
	e.RecordedAt = now.Format(time.RFC3339)
	r.Entries = append(r.Entries, e)
	return e
}

func clean(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len([]rune(s)) > max {
		s = string([]rune(s)[:max])
	}
	return s
}

// checkCorrection validates a supersedes reference for an entry of kind k.
func (r *Register) checkCorrection(k Kind, supersedes int, reason string) error {
	if supersedes == 0 {
		return nil
	}
	target := r.entry(supersedes)
	if target == nil || target.Kind != k {
		return fmt.Errorf("entry %d is not a %s, so this cannot correct it", supersedes, k)
	}
	if st := r.States()[supersedes]; st.State != StateActive {
		return fmt.Errorf("entry %d was already %s by entry %d: correct the latest one", supersedes, st.State, st.By)
	}
	if strings.TrimSpace(reason) == "" {
		return errors.New("say why the entry is being corrected")
	}
	return nil
}

func checkPastDate(raw, today, what string) (string, error) {
	d, err := ParseDate(raw)
	if err != nil {
		return "", fmt.Errorf("%s: %w", what, err)
	}
	if d > today {
		return "", fmt.Errorf("%s %s is after today (%s)", what, d, today)
	}
	if d < "2000-01-01" {
		return "", fmt.Errorf("%s %s is too far back", what, d)
	}
	return d, nil
}

// AddDelivery records a supply ticket, or a correction of one when supersedes
// is set. now supplies both the recording time and "today".
func (r *Register) AddDelivery(d Delivery, supersedes int, reason string, now time.Time) (Entry, error) {
	d.Mill, d.Grower, d.GrowerCode = clean(d.Mill, 80), clean(d.Grower, 80), clean(d.GrowerCode, 30)
	d.Permit, d.Ticket, d.Variety = clean(d.Permit, 40), clean(d.Ticket, 40), clean(d.Variety, 40)
	d.Vehicle, d.Note = clean(d.Vehicle, 30), clean(d.Note, 200)
	if Key(d.Mill) == "" || Key(d.Grower) == "" {
		return Entry{}, errors.New("a delivery needs the mill and the grower")
	}
	if Key(d.Ticket) == "" {
		return Entry{}, errors.New("a delivery needs the supply ticket (weighment slip) number")
	}
	date, err := checkPastDate(d.Date, now.Format(time.DateOnly), "the delivery date")
	if err != nil {
		return Entry{}, err
	}
	d.Date = date
	if d.TareKg <= 0 {
		return Entry{}, errors.New("enter the tare (empty vehicle) weight from the slip")
	}
	if d.GrossKg <= d.TareKg {
		return Entry{}, fmt.Errorf("gross %d kg is not more than tare %d kg: check the slip", d.GrossKg, d.TareKg)
	}
	if d.SlipNetKg < 0 || d.SlipNetKg > d.GrossKg {
		return Entry{}, fmt.Errorf("the slip's net %d kg cannot be more than gross %d kg", d.SlipNetKg, d.GrossKg)
	}
	if err := r.checkCorrection(KindDelivery, supersedes, reason); err != nil {
		return Entry{}, err
	}
	deliveries, _ := r.Active()
	for _, e := range deliveries {
		if e.Seq != supersedes && Key(e.Delivery.Mill) == Key(d.Mill) && Key(e.Delivery.Ticket) == Key(d.Ticket) {
			return Entry{}, fmt.Errorf("ticket %s at %s is already entry %d (%s, %s): correct that entry instead of adding it twice",
				e.Delivery.Ticket, e.Delivery.Mill, e.Seq, e.Delivery.Grower, e.Delivery.Date)
		}
	}
	return r.append(Entry{Kind: KindDelivery, Supersedes: supersedes, Reason: clean(reason, 200), Delivery: &d}, now), nil
}

// AddPayment records a payment, or a correction of one when supersedes is set.
func (r *Register) AddPayment(p Payment, supersedes int, reason string, now time.Time) (Entry, error) {
	p.Mill, p.Grower, p.GrowerCode = clean(p.Mill, 80), clean(p.Grower, 80), clean(p.GrowerCode, 30)
	p.Reference, p.Note = clean(p.Reference, 60), clean(p.Note, 200)
	if Key(p.Mill) == "" || Key(p.Grower) == "" {
		return Entry{}, errors.New("a payment needs the mill and the grower")
	}
	date, err := checkPastDate(p.Date, now.Format(time.DateOnly), "the payment date")
	if err != nil {
		return Entry{}, err
	}
	p.Date = date
	if p.Amount <= 0 {
		return Entry{}, errors.New("the amount must be more than nothing")
	}
	if p.For != ForPrice && p.For != ForInterest {
		return Entry{}, fmt.Errorf("say whether the payment was for cane price or for interest (got %q)", p.For)
	}
	if err := r.checkCorrection(KindPayment, supersedes, reason); err != nil {
		return Entry{}, err
	}
	return r.append(Entry{Kind: KindPayment, Supersedes: supersedes, Reason: clean(reason, 200), Payment: &p}, now), nil
}

// Void withdraws a delivery or payment that should never have been recorded.
func (r *Register) Void(target int, reason string, now time.Time) (Entry, error) {
	e := r.entry(target)
	if e == nil || (e.Kind != KindDelivery && e.Kind != KindPayment) {
		return Entry{}, fmt.Errorf("entry %d is not a delivery or payment", target)
	}
	if st := r.States()[target]; st.State != StateActive {
		return Entry{}, fmt.Errorf("entry %d was already %s by entry %d", target, st.State, st.By)
	}
	if strings.TrimSpace(reason) == "" {
		return Entry{}, errors.New("say why the entry is being withdrawn")
	}
	return r.append(Entry{Kind: KindVoid, Target: target, Reason: clean(reason, 200)}, now), nil
}

var seasonPattern = regexp.MustCompile(`^(\d{4})-(\d{2})$`)

// ValidSeason checks a sugar-season label such as "2026-27".
func ValidSeason(s string) error {
	m := seasonPattern.FindStringSubmatch(s)
	if m == nil {
		return fmt.Errorf("%q is not a season in the form 2026-27", s)
	}
	y, _ := strconv.Atoi(m[1])
	if fmt.Sprintf("%02d", (y+1)%100) != m[2] {
		return fmt.Errorf("%q: a sugar season runs October to September of the next year, so it is %d-%02d", s, y, (y+1)%100)
	}
	return nil
}

// SeasonOf is the sugar season (1 October to 30 September) a date falls in.
func SeasonOf(date string) string {
	y, _ := strconv.Atoi(date[:4])
	if date[5:7] < "10" {
		y--
	}
	return fmt.Sprintf("%d-%02d", y, (y+1)%100)
}

// SetPrice records the FRP figures for a season.
func (r *Register) SetPrice(p SeasonPrice, now time.Time) (Entry, error) {
	p.Source = clean(p.Source, 400)
	if err := ValidSeason(p.Season); err != nil {
		return Entry{}, err
	}
	switch {
	case p.Base <= 0 || p.Base > MaxPrice:
		return Entry{}, errors.New("the base price must be a positive amount a quintal")
	case p.BaseRecovery <= 0 || p.BaseRecovery > 2000:
		return Entry{}, errors.New("the base recovery must be between 0.01% and 20%")
	case p.Step < 0 || p.Step > p.Base:
		return Entry{}, errors.New("the step for each 0.1 point must be zero or more, and less than the base price")
	case p.FloorRecovery <= 0 || p.FloorRecovery > p.BaseRecovery:
		return Entry{}, errors.New("the floor recovery must be above zero and not above the base recovery")
	case p.Floor <= 0 || p.Floor > p.Base:
		return Entry{}, errors.New("the floor price must be above zero and not above the base price")
	case p.Source == "":
		return Entry{}, errors.New("say where these figures come from (the notification or release)")
	}
	return r.append(Entry{Kind: KindPrice, Price: &p}, now), nil
}

// SetTerms records a mill's recovery, higher price and agreement for a season.
func (r *Register) SetTerms(t Terms, now time.Time) (Entry, error) {
	t.Mill, t.HigherBasis = clean(t.Mill, 80), clean(t.HigherBasis, 120)
	if Key(t.Mill) == "" {
		return Entry{}, errors.New("name the mill")
	}
	if err := ValidSeason(t.Season); err != nil {
		return Entry{}, err
	}
	if t.Recovery < 0 || t.Recovery > 2000 {
		return Entry{}, errors.New("the recovery must be between 0 and 20%")
	}
	if t.HigherPrice < 0 || t.HigherPrice > MaxPrice {
		return Entry{}, errors.New("the higher price is out of range")
	}
	if t.HigherPrice > 0 && t.HigherBasis == "" {
		return Entry{}, errors.New("say what the higher price is: a State price (name it) or a written agreement")
	}
	if t.Agreement != AgreementUnknown && t.Agreement != AgreementNone && t.Agreement != AgreementWritten {
		return Entry{}, fmt.Errorf("agreement must be unknown, none or written (got %q)", t.Agreement)
	}
	return r.append(Entry{Kind: KindTerms, Terms: &t}, now), nil
}

// SetLaw records a change to the payment period or the interest rate.
func (r *Register) SetLaw(l Law, reason string, now time.Time) (Entry, error) {
	if l.PaymentDays < 1 || l.PaymentDays > 365 {
		return Entry{}, errors.New("the payment period must be between 1 and 365 days")
	}
	if l.InterestBp < 0 || l.InterestBp > 10_000 {
		return Entry{}, errors.New("the interest rate must be between 0 and 100% a year")
	}
	if strings.TrimSpace(reason) == "" {
		return Entry{}, errors.New("say why the Order's figures are being changed (for example, the 2026 Order was notified)")
	}
	return r.append(Entry{Kind: KindLaw, Law: &l, Reason: clean(reason, 200)}, now), nil
}
