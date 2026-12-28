# Sugarcane Supply-Ticket & FRP Payment Tracker

A free, offline tracker for sugarcane growers and village cane-supply secretaries. Record each supply ticket from its weighment slip and each payment from the mill. The tool prices every ticket at the Fair and Remunerative Price (or a higher State or agreed price), sets payments against the oldest ticket first, and flags every supply unpaid past the 14 days of the Sugarcane (Control) Order, 1966, with the 15% interest then due. It prints a grower against mill statement.

Part of **[Open MSME](https://sreenivas-sadhu-prabhakara.github.io/openmsme/)**: free, open-source tools for micro and small businesses in India and the Philippines. Explainer page: <https://sreenivas-sadhu-prabhakara.github.io/sugarcane-supply-ticket-frp-payment/>

## What it does

- **Supply tickets**: mill, grower (and grower code), supply permit, ticket number, date of delivery, gross and tare in kg, the net printed on the slip (optional), variety, vehicle. Net weight is always gross minus tare. A slip net that differs is flagged in kg and rupees. A ticket number already on the register for that mill is refused, even when it is spelled another way (`T-101` = `t 101`).
- **Price per ticket**: the season comes from the delivery date (1 October to 30 September). FRP = base + step × (recovery − base recovery) ÷ 0.1, with a part of 0.1 counted pro rata and the result rounded half away from zero to the paisa. Below the floor recovery the price is the floor. A State or agreed price is applied only when it is higher than the FRP. A ticket with no season figures or no mill recovery has an **unknown** price, never ₹0. The statement is then marked incomplete and DRAFT.
- **Payment matching**: payments for cane price are set against the oldest unpaid ticket first, replayed in order of the **dates they assert**, not the order they were typed. A late-recorded payment or correction gives the same totals. Money paid before the cane arrives is held as credit and used on the delivery date. Interest payments are kept apart and reduce the interest due, not the cane price.
- **Overdue and interest**: due date = delivery + 14 days. Paying on day 14 is on time; day 15 is one day late. Interest = Σ (amount × days late) × 15% ÷ 365, per ticket, rounded half up to the paisa, then added up. Interest under one paisa is said, not shown as a silent 0.00.
- **Statement** for any account and as-of date, printable and as CSV (formula-injection safe; file name carries the date only, never a grower's name).
- **Append-only register**: no edit or delete path. A correction supersedes an entry, with a reason. A withdrawal voids it, with a reason. Changes to season FRP figures, a mill's recovery or higher price, or the payment period and interest rate are entries too. Before such a change is saved, the tool lists every ticket whose amount, due date or interest it would move. Each entry keeps its recording time apart from the delivery or payment date it asserts.
- **DRAFT stamp**: every statement that uses a season whose FRP figures you have not confirmed against the notification is stamped DRAFT, on screen, in print and in the CSV.

## Who it's for

Cane growers selling to a sugar factory in India, and the village cane-supply secretaries and cane growers' societies that keep accounts for many growers. Related Open MSME tools: [Weighbridge Slip Digitizer](https://sreenivas-sadhu-prabhakara.github.io/weighbridge-slip-digitizer/) and [FPO Pooling & Split-Payment Ledger](https://sreenivas-sadhu-prabhakara.github.io/fpo-pooling-split-payment-ledger/).

## The named rules it implements

Every figure lives in `internal/cane/rules.go` and is editable in the interface (the edit is logged).

| Rule | Figure used | Source (date checked) | Status |
|---|---|---|---|
| Sugarcane (Control) Order, 1966, clause 3(1), 3(2): minimum price; no purchase below it | FRP is the floor; a State or agreed price applies only if higher | Order text, <https://www.thc.nic.in/Central%20Governmental%20Ordinances/Sugarcane%20(Control)%20Order,%201966.pdf> (read 2026-12-28) | read in the Order |
| Clause 3(3): pay within fourteen days of delivery "unless there is an agreement in writing to the contrary" | 14 days; per-mill flag: written agreement unknown / none / written | same (2026-12-28) | read in the Order |
| Clause 3(3-A): interest "at the rate of 15 per cent per annum for the period of such delay beyond 14 days" | 15% a year, 365-day year | same (2026-12-28) | read in the Order; the 365-day divisor is this tool's choice |
| FRP 2026-27 | ₹365/qtl at 10.25%; ±₹3.56 per 0.1 point; ₹338.30 below 9.5%; from 1 Oct 2026 | DD News, 5 May 2026, <https://ddnews.gov.in/en/cabinet-approves-%e2%82%b9365-qtl-frp-for-sugarcane-for-2026-27-season/>; ChiniMandi, <https://www.chinimandi.com/2026-27-ss-ccea-approves-sugarcane-frp-at-rs-365-qtl-for-farmers/> (2026-12-28) | two news sources, Gazette not read: **unconfirmed, check current rules** |
| FRP 2025-26 | ₹355/qtl at 10.25%; ±₹3.46 per 0.1 point; ₹329.05 below 9.5% | PIB, <https://pib.gov.in/PressReleasePage.aspx?PRID=2125473> (found by search 2026-12-28); the same figures in Deccan Herald's report of the 30 April 2025 CCEA decision, <https://www.deccanherald.com/india/cabinet-approves-sugarcane-frp-by-441-to-rs-355qtl-for-2025-26-3518799> (review, 2026-12-28) | news reports agree; the PIB page refused to open, Gazette not read: **unconfirmed, check current rules** |
| Pro rata steps | a part of 0.1 counts pro rata | inferred: the notified floors equal base − 7.5 steps exactly | the tool's reading |
| State Advised Prices (UP, Punjab, Haryana, others) | none built in; you enter them | not checked | user-set |
| Draft Sugarcane (Control) Order, 2026 | not applied | <https://www.chinimandi.com/new-cane-control-order-2026-to-replace-1966-law-14-day-payment-rule-to-aid-farmers/> | draft only; the Order name sits in one constant |

## Install and run

Go 1.25+, standard library only.

```sh
go build -o sugarcane-supply-ticket-frp-payment .
./sugarcane-supply-ticket-frp-payment                         # http://127.0.0.1:8080/
./sugarcane-supply-ticket-frp-payment -addr 127.0.0.1:8640 -data ~/cane-register.json
go test ./...
```

Start under **Prices & terms**: enter the mill's sugar recovery for the season and confirm the season's FRP figures. Then add deliveries and payments.

## Scope and accuracy

- **Data and who can read it**: one JSON file at `-data`, mode 0600, so only your own user account (and an administrator of the computer) can read it. It holds growers' names, codes, deliveries and payments. Nothing leaves the machine. Writes are atomic. An empty, cut-off, foreign or reordered file is refused at start-up with a message, never opened as empty.
- **Not tamper-evident**: the register is append-only inside the tool, but anyone who can edit the file can change history.
- It knows only what you enter. A missing delivery makes the mill look overpaid (shown as credit, with a warning). It does not read mill or bank records.
- Payment matching is oldest-first. If your mill matches payments to particular tickets, its interest figures can differ. Oldest-first gives the lowest interest of any matching.
- A written agreement can change the payment date (clause 3(3)). The tool does not read agreements. It warns, and counts from day 14 as clause 3(3-A) is written.
- It does not compute harvesting and transport or other deductions. Record what the mill set off as a payment, with a note. It does not apply a society's administrative charge when interest is passed through a cane growers' society.
- It files nothing and is not legal advice. The interest shown is what the clause gives on your figures, not an amount the mill accepts.

MIT licensed.
