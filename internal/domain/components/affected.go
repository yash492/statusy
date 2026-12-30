package components

// Affected is a component an incident or maintenance touches.
type Affected struct {
	ID        uint
	Name      string
	GroupName *string
	Recovered bool // while the incident goes on for others
}
