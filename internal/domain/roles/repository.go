package roles

import "context"

type Repository interface {
	List(ctx context.Context) ([]Role, error)
	Get(ctx context.Context, id int) (Role, error)
	Create(ctx context.Context, role Role) (Role, error)
	Update(ctx context.Context, role Role) (Role, error)
	Delete(ctx context.Context, id int) error
}
