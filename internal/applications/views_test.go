package applications_test

// HTTP-level tests of the view screens. Like the auth tests they need
// STATUSY_TEST_DATABASE_URL, and they also TRUNCATE services.

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (e *env) exec(sql string, args ...any) {
	e.t.Helper()
	_, err := e.db.Exec(context.Background(), sql, args...)
	require.NoError(e.t, err)
}

func list(v any) []map[string]any {
	var result []map[string]any
	for _, item := range v.([]any) {
		result = append(result, item.(map[string]any))
	}
	return result
}

func TestEveryViewAndServiceIsListed(t *testing.T) {
	e := newEnv(t)
	e.exec("TRUNCATE services RESTART IDENTITY CASCADE")
	admin := e.setup()

	var publicID string
	for i := range 12 {
		e.exec("INSERT INTO services (name, slug) VALUES ($1, $1)", fmt.Sprintf("service-%02d", i))
		body := map[string]any{"name": fmt.Sprintf("view %02d", i), "description": ""}
		publicID = admin.expect(200, "POST", "/api/views", body).json(t)["public_id"].(string)
	}
	admin.expect(400, "POST", "/api/views", map[string]any{"name": "  ", "description": ""})

	listed := admin.expect(200, "GET", "/api/views", nil).json(t)
	assert.Len(t, listed["views"], int(listed["total_count"].(float64)))
	assert.GreaterOrEqual(t, len(list(listed["views"])), 12)

	var services []map[string]any
	res := admin.expect(200, "GET", "/api/views/"+publicID+"/unconfigured-services", nil)
	require.NoError(t, json.Unmarshal([]byte(res.body), &services))
	assert.Len(t, services, 12)
}
