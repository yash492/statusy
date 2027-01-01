package applications_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	mcpclient "github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/client/transport"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (c *client) createAPIUser(name string, roleID int) (id int, token string) {
	res := c.expect(200, "POST", "/api/users", map[string]any{"type": "api", "name": name, "role_id": roleID, "status": "enabled"}).json(c.env.t)
	return int(res["id"].(float64)), res["token"].(string)
}

func TestMCPNeedsATokenThatCanSeeViews(t *testing.T) {
	e := newEnv(t)
	admin := e.setup()
	id, token := admin.createAPIUser("assistant", 3)
	_, blind := admin.createAPIUser("blind", admin.createRole("blind", "users:get", "notifications:get"))

	for name, res := range map[string]response{
		"nothing":                       e.client().do("POST", "/mcp", map[string]any{}),
		"a session":                     admin.do("POST", "/mcp", map[string]any{}),
		"a wrong token, with a session": admin.bearer("wrong", "POST", "/mcp"),
	} {
		assert.Equal(t, 401, res.status, "%s: %s", name, res.body)
		assert.Equal(t, "Bearer", res.header.Get("WWW-Authenticate"), name)
	}
	assert.Equal(t, 403, e.client().bearer(blind, "POST", "/mcp").status)
	assert.Equal(t, 405, e.client().bearer(token, "GET", "/mcp").status)
	e.client().expect(404, "GET", "/.well-known/oauth-protected-resource/mcp", nil)

	e.mcp(token)
	admin.expect(200, "PUT", fmt.Sprintf("/api/users/%d", id), map[string]any{"name": "assistant", "role_id": 3, "status": "disabled"})
	assert.Equal(t, 401, e.client().bearer(token, "POST", "/mcp").status)
	assert.NotContains(t, e.logs.String(), token)
}

// mcp connects a real MCP client.
func (e *env) mcp(token string) *mcpclient.Client {
	e.t.Helper()
	c, err := mcpclient.NewStreamableHttpClient(e.server.URL+"/mcp",
		transport.WithHTTPHeaders(map[string]string{"Authorization": "Bearer " + token}))
	require.NoError(e.t, err)
	e.t.Cleanup(func() { c.Close() })
	require.NoError(e.t, c.Start(context.Background()))
	_, err = c.Initialize(context.Background(), mcp.InitializeRequest{Params: mcp.InitializeParams{
		ProtocolVersion: mcp.LATEST_PROTOCOL_VERSION,
		ClientInfo:      mcp.Implementation{Name: "test", Version: "1"},
	}})
	require.NoError(e.t, err)
	return c
}

func TestMCPTools(t *testing.T) {
	e := newEnv(t)
	e.exec("TRUNCATE services RESTART IDENTITY CASCADE")
	admin := e.setup()
	_, token := admin.createAPIUser("assistant", 3)
	now := time.Now().UTC().Truncate(time.Second)

	service := e.insert("INSERT INTO services (name, slug, created_at) VALUES ('Alpha', 'alpha', $1)", now.AddDate(0, 0, -200))
	view := e.insert("INSERT INTO views (name, public_id) VALUES ('Main', 'v1')")
	e.exec("INSERT INTO view_services (view_id, service_id, include_all_components) VALUES ($1, $2, true)", view, service)
	incident := e.insert("INSERT INTO incidents (title, link, service_id, provider_id, provider_created_at, is_resolved) VALUES ('Outage', 'https://x/i', $1, 'i', $2, false)", service, now.Add(-time.Minute))
	e.exec("INSERT INTO incident_updates (incident_id, description, provider_status, status, status_time, provider_id) VALUES ($1, 'We are looking', 'investigating', 'investigating', $2, 'u')", incident, now.Add(-time.Minute))
	maintenance := e.insert(`INSERT INTO scheduled_maintenances (title, link, service_id, provider_id, provider_created_at, starts_at, ends_at)
		VALUES ('Upgrade', 'https://x/m', $1, 'm', $2, $3, $4)`, service, now, now.Add(time.Hour), now.Add(2*time.Hour))
	e.exec("INSERT INTO scheduled_maintenance_updates (scheduled_maintenance_id, description, provider_status, status, status_time, provider_id) VALUES ($1, 'Planned', 'scheduled', 'scheduled', $2, 'mu')", maintenance, now)

	c := e.mcp(token)
	tools, err := c.ListTools(context.Background(), mcp.ListToolsRequest{})
	require.NoError(t, err)
	call := func(name string, args map[string]any) (string, bool) {
		t.Helper()
		res, err := c.CallTool(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Name: name, Arguments: args}})
		require.NoError(t, err)
		return res.Content[0].(mcp.TextContent).Text, res.IsError
	}

	cases := []struct {
		tool     string
		args     map[string]any
		contains []string
	}{
		{"list_views", map[string]any{}, []string{`"public_id":"v1"`}},
		{"get_view_status", map[string]any{"view_id": "v1"}, []string{`"down_count":1`, "Outage", "Upgrade"}},
		{"list_view_services", map[string]any{"view_id": "v1"}, []string{`"slug":"alpha"`, `"status":"down"`}},
		{"get_service_status", map[string]any{"view_id": "v1", "service_id": service}, []string{`"status":"down"`, "Outage"}},
		{"find_services", map[string]any{"search": "alp"}, []string{`"slug":"alpha"`}},
		{"list_incidents", map[string]any{"service_slug": "alpha"}, []string{"Outage"}},
		{"get_incident", map[string]any{"incident_id": incident}, []string{"We are looking"}},
		{"list_maintenances", map[string]any{"service_slug": "alpha"}, []string{"Upgrade"}},
		{"get_maintenance", map[string]any{"maintenance_id": maintenance}, []string{"Planned"}},
	}
	require.Len(t, tools.Tools, len(cases))
	for _, tool := range tools.Tools {
		assert.True(t, *tool.Annotations.ReadOnlyHint, tool.Name)
	}
	for _, tc := range cases {
		text, failed := call(tc.tool, tc.args)
		assert.False(t, failed, "%s: %s", tc.tool, text)
		for _, want := range tc.contains {
			assert.Contains(t, text, want, tc.tool)
		}
		if tc.tool == "get_service_status" {
			assert.NotContains(t, text, `"up"`, "quiet days are left out")
		}
	}

	for tool, args := range map[string]map[string]any{
		"get_view_status":   {"view_id": "nope"},
		"get_incident":      {"incident_id": 999},
		"list_incidents":    {"service_slug": "nope"},
		"list_maintenances": {}, // the slug is required
	} {
		text, failed := call(tool, args)
		assert.True(t, failed, "%s: %s", tool, text)
		assert.NotContains(t, text, "internal", tool)
	}
}
