package scheduledmaintenance

import (
	"time"

	"github.com/yash492/statusy/internal/domain/components"
	"github.com/yash492/statusy/internal/domain/services"
)

// Detail is one maintenance with everything recorded about it.
type Detail struct {
	ID                uint
	Title             string
	Status            string
	Impact            *string
	Link              string
	ProviderCreatedAt time.Time
	StartsAt          time.Time
	EndsAt            time.Time
	Service           services.Ref
	Updates           []TimelineUpdate // newest first
	Components        []components.Affected
}

type TimelineUpdate struct {
	Status         string
	ProviderStatus string
	Description    string
	StatusTime     time.Time
}
