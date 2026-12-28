package cane

// Every statutory figure this tool uses is in this one file, with where it
// came from. Each is also user-editable in the interface (the edit is logged in
// the register), because rates are re-notified every season and the 1966 Order
// is due to be replaced.

// Order is the instrument the payment deadline and interest come from. If the
// draft Sugarcane (Control) Order, 2026 is notified, change the name and the
// clause references here and nowhere else.
const (
	Order          = "Sugarcane (Control) Order, 1966"
	PaymentClause  = "clause 3(3)"
	InterestClause = "clause 3(3-A)"
	OrderSource    = "https://www.thc.nic.in/Central%20Governmental%20Ordinances/Sugarcane%20(Control)%20Order,%201966.pdf (read 2026-12-28)"
	PriceClause    = "clause 3(1) and 3(2)"
)

// Clause 3(3): pay "within fourteen days from the date of delivery", unless a
// written agreement says otherwise. Clause 3(3-A): interest "at the rate of 15
// per cent per annum for the period of such delay beyond 14 days".
const (
	DefaultPaymentDays  = 14
	DefaultInterestBp   = 1500 // 15.00% a year, in basis points
	InterestDaysPerYear = 365  // the Order says "per annum"; this tool divides by 365 in every year, leap or not
)

// The notifications give a premium "for each 0.1% increase" in recovery and a
// floor price below 9.5%. This tool counts a part of 0.1 pro rata: the floor
// prices notified (Rs 338.30 for 2026-27, Rs 329.05 for 2025-26) are exactly
// base minus 7.5 steps, which only a pro rata reading gives at 9.5%.

// SeasonPrice is the Fair and Remunerative Price notified for one sugar season
// (1 October to 30 September).
type SeasonPrice struct {
	Season        string `json:"season"`        // "2026-27"
	Base          int64  `json:"base"`          // paise per quintal at BaseRecovery
	BaseRecovery  int64  `json:"baseRecovery"`  // hundredths of a per cent
	Step          int64  `json:"step"`          // paise per quintal for each 0.1 point
	FloorRecovery int64  `json:"floorRecovery"` // no further reduction below this recovery
	Floor         int64  `json:"floor"`         // paise per quintal paid below FloorRecovery
	Source        string `json:"source"`
	// Confirmed is the operator's own statement that they have checked these
	// figures against the notification. Until then every statement that uses
	// this season is stamped DRAFT.
	Confirmed bool `json:"confirmed"`
}

// BuiltInPrices are the seasons this tool ships with. They are a starting
// point, not a confirmation: each starts unconfirmed.
func BuiltInPrices() []SeasonPrice {
	return []SeasonPrice{
		{
			Season: "2025-26", Base: 35500, BaseRecovery: 1025, Step: 346, FloorRecovery: 950, Floor: 32905,
			Source: "PIB, Cabinet approves FRP for sugar season 2025-26, https://pib.gov.in/PressReleasePage.aspx?PRID=2125473 (found 2026-12-28)",
		},
		{
			Season: "2026-27", Base: 36500, BaseRecovery: 1025, Step: 356, FloorRecovery: 950, Floor: 33830,
			Source: "DD News 2026-05-05 https://ddnews.gov.in/en/cabinet-approves-%e2%82%b9365-qtl-frp-for-sugarcane-for-2026-27-season/ and ChiniMandi https://www.chinimandi.com/2026-27-ss-ccea-approves-sugarcane-frp-at-rs-365-qtl-for-farmers/ (found 2026-12-28); the Gazette notification itself was not read",
		},
	}
}

// Law holds the payment period and interest rate in force for the register.
type Law struct {
	PaymentDays int   `json:"paymentDays"`
	InterestBp  int64 `json:"interestBp"`
}

// DefaultLaw is what the Order says.
func DefaultLaw() Law { return Law{PaymentDays: DefaultPaymentDays, InterestBp: DefaultInterestBp} }
