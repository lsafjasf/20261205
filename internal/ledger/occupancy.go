package ledger

import (
	"sort"
	"time"
)

type SourceOccupancy struct {
	Source         Source `json:"source"`
	Count          int    `json:"count"`
	ReservedAmount int64  `json:"reserved_amount"`
}

type AccountOccupancy struct {
	Account
	ActiveReservationCount  int               `json:"active_reservation_count"`
	ActiveReservationAmount int64             `json:"active_reservation_amount"`
	SourceGroups            []SourceOccupancy `json:"source_groups"`
	Reservations            []Reservation     `json:"reservations"`
}

type OccupancyReport struct {
	GeneratedAt             time.Time          `json:"generated_at"`
	AccountID               string             `json:"account_id,omitempty"`
	Accounts                []AccountOccupancy `json:"accounts"`
	CreditLimit             int64              `json:"credit_limit"`
	Reserved                int64              `json:"reserved"`
	Charged                 int64              `json:"charged"`
	Available               int64              `json:"available"`
	ActiveReservationCount  int                `json:"active_reservation_count"`
	ActiveReservationAmount int64              `json:"active_reservation_amount"`
	SourceGroups            []SourceOccupancy  `json:"source_groups"`
}

func (l *Ledger) Occupancy(accountID string) (OccupancyReport, error) {
	now := l.now()
	report := OccupancyReport{GeneratedAt: now, AccountID: accountID, Accounts: make([]AccountOccupancy, 0)}

	l.mu.RLock()
	defer l.mu.RUnlock()

	if accountID != "" {
		if _, exists := l.accounts[accountID]; !exists {
			return OccupancyReport{}, ErrAccountNotFound
		}
	}

	accountIDs := make([]string, 0, len(l.accounts))
	for id := range l.accounts {
		if accountID == "" || id == accountID {
			accountIDs = append(accountIDs, id)
		}
	}
	sort.Strings(accountIDs)

	globalGroups := make(map[string]*SourceOccupancy)
	for _, id := range accountIDs {
		account := l.accounts[id]
		item := AccountOccupancy{Account: account, SourceGroups: make([]SourceOccupancy, 0), Reservations: make([]Reservation, 0)}
		groups := make(map[string]*SourceOccupancy)

		for _, reservation := range l.reservations {
			if reservation.AccountID != id || reservation.Status != StatusReserved {
				continue
			}
			item.Reservations = append(item.Reservations, reservation)
			item.ActiveReservationCount++
			item.ActiveReservationAmount += reservation.Amount

			key := reservation.Source.Type + "\x00" + reservation.Source.ID
			group := groups[key]
			if group == nil {
				group = &SourceOccupancy{Source: reservation.Source}
				groups[key] = group
			}
			group.Count++
			group.ReservedAmount += reservation.Amount

			globalGroup := globalGroups[key]
			if globalGroup == nil {
				globalGroup = &SourceOccupancy{Source: reservation.Source}
				globalGroups[key] = globalGroup
			}
			globalGroup.Count++
			globalGroup.ReservedAmount += reservation.Amount
		}

		for _, group := range groups {
			item.SourceGroups = append(item.SourceGroups, *group)
		}
		sortSourceGroups(item.SourceGroups)
		sort.Slice(item.Reservations, func(i, j int) bool {
			return item.Reservations[i].ReservedAt.After(item.Reservations[j].ReservedAt)
		})

		report.Accounts = append(report.Accounts, item)
		report.CreditLimit += account.CreditLimit
		report.Reserved += account.Reserved
		report.Charged += account.Charged
		report.Available += account.Available()
		report.ActiveReservationCount += item.ActiveReservationCount
		report.ActiveReservationAmount += item.ActiveReservationAmount
	}

	report.SourceGroups = make([]SourceOccupancy, 0, len(globalGroups))
	for _, group := range globalGroups {
		report.SourceGroups = append(report.SourceGroups, *group)
	}
	sortSourceGroups(report.SourceGroups)
	return report, nil
}

func sortSourceGroups(groups []SourceOccupancy) {
	sort.Slice(groups, func(i, j int) bool {
		if groups[i].ReservedAmount != groups[j].ReservedAmount {
			return groups[i].ReservedAmount > groups[j].ReservedAmount
		}
		if groups[i].Source.Type != groups[j].Source.Type {
			return groups[i].Source.Type < groups[j].Source.Type
		}
		return groups[i].Source.ID < groups[j].Source.ID
	})
}
