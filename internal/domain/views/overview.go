package views

import "time"

type ServiceRef struct {
	ID   uint
	Name string
	Slug string
}

type ActiveIncident struct {
	ServiceStatus string // of the service in the view
	ID            uint
	Title         string
	Status        string
	StartedAt     time.Time
	Service       ServiceRef
}

type UpcomingMaintenance struct {
	ID       uint
	Title    string
	Status   string
	StartsAt time.Time
	EndsAt   time.Time
	Service  ServiceRef
}
