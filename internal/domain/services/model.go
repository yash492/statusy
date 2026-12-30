package services

type ServiceSlug string

type Service struct {
	ID uint
}

func (s ServiceSlug) String() string {
	return string(s)
}
