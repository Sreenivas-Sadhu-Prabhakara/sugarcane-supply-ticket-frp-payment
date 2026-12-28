package cane

import "fmt"

// FRP is the Fair and Remunerative Price, in paise a quintal, for a mill whose
// sugar recovery is recovery (hundredths of a per cent): the base price, plus
// or minus Step for each 0.1 point away from the base recovery (a part of 0.1
// counted pro rata and the result rounded half up to the paisa), and the floor
// price when the recovery is below the floor recovery.
func FRP(p SeasonPrice, recovery int64) int64 {
	if recovery < p.FloorRecovery {
		return p.Floor
	}
	// 0.1 point is 10 hundredths of a per cent.
	return p.Base + mulDiv(p.Step, recovery-p.BaseRecovery, 10)
}

// FloorMismatch reports when the floor price typed does not equal what the
// formula gives at the floor recovery: one of the figures is likely wrong.
func FloorMismatch(p SeasonPrice) string {
	at := p.Base + mulDiv(p.Step, p.FloorRecovery-p.BaseRecovery, 10)
	if at == p.Floor {
		return ""
	}
	return fmt.Sprintf("at %s%% the formula gives ₹%s a quintal but the floor price entered is ₹%s: check both against the notification",
		FormatPercent(p.FloorRecovery), FormatRupees(at), FormatRupees(p.Floor))
}

// PriceBasis is how one season's price for one mill was arrived at.
type PriceBasis struct {
	Season      string `json:"season"`
	Mill        string `json:"mill"`
	HasSeason   bool   `json:"hasSeason"` // FRP figures exist for the season
	Recovery    int64  `json:"recovery"`  // 0 = not entered
	FRP         int64  `json:"frp"`       // 0 = could not be worked out
	Higher      int64  `json:"higher"`
	HigherBasis string `json:"higherBasis,omitempty"`
	Applied     int64  `json:"applied"` // 0 = unknown
	Why         string `json:"why"`
	Confirmed   bool   `json:"confirmed"`
	Source      string `json:"source,omitempty"`
	Agreement   string `json:"agreement"`
	FloorNote   string `json:"floorNote,omitempty"`
}

// Basis works out the price that applies to cane delivered to mill in season.
// Clause 3(2) forbids buying below the FRP, so a higher State or agreed price
// applies only when it is higher; a lower one is ignored and said so.
func (r *Register) Basis(mill, season string) PriceBasis {
	b := PriceBasis{Season: season, Mill: mill, Agreement: AgreementUnknown}
	sp, hasSeason := r.Prices()[season]
	t, hasTerms := r.TermsFor(mill, season)
	if hasTerms {
		b.Recovery, b.Higher, b.HigherBasis, b.Agreement = t.Recovery, t.HigherPrice, t.HigherBasis, t.Agreement
	}
	b.HasSeason = hasSeason
	if hasSeason {
		b.Confirmed, b.Source, b.FloorNote = sp.Confirmed, sp.Source, FloorMismatch(sp)
	}
	if hasSeason && b.Recovery > 0 {
		b.FRP = FRP(sp, b.Recovery)
	}
	switch {
	case b.FRP > 0 && b.Higher > b.FRP:
		b.Applied = b.Higher
		b.Why = fmt.Sprintf("%s ₹%s a quintal, higher than the FRP of ₹%s at %s%% recovery", b.HigherBasis, FormatRupees(b.Higher), FormatRupees(b.FRP), FormatPercent(b.Recovery))
	case b.FRP > 0 && b.Higher > 0:
		b.Applied = b.FRP
		b.Why = fmt.Sprintf("FRP ₹%s a quintal at %s%% recovery; the %s of ₹%s is lower, and the Order forbids paying below the FRP", FormatRupees(b.FRP), FormatPercent(b.Recovery), b.HigherBasis, FormatRupees(b.Higher))
	case b.FRP > 0:
		b.Applied = b.FRP
		b.Why = fmt.Sprintf("FRP ₹%s a quintal at %s%% recovery", FormatRupees(b.FRP), FormatPercent(b.Recovery))
		if b.Recovery < sp.FloorRecovery {
			b.Why += fmt.Sprintf(" (the floor price: recovery is below %s%%)", FormatPercent(sp.FloorRecovery))
		}
	case b.Higher > 0:
		b.Applied = b.Higher
		b.Why = fmt.Sprintf("%s ₹%s a quintal. The FRP could not be worked out (no recovery or no season figures), so this tool cannot check the price is not below it", b.HigherBasis, FormatRupees(b.Higher))
	case !hasSeason:
		b.Why = fmt.Sprintf("no FRP figures for season %s: add them under Prices and terms", season)
	default:
		b.Why = fmt.Sprintf("the mill's sugar recovery for %s is not entered: add it under Prices and terms", season)
	}
	return b
}
