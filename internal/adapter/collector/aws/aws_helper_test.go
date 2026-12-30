package aws

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yash492/statusy/internal/domain/incidents"
)

func TestFetchComponentsHelper(t *testing.T) {
	raw := `[
		{"service":"ec2-us-west-2","service_name":"Amazon EC2","region_id":"us-west-2","region_name":"Oregon"},
		{"service":"s3-us-west-2","service_name":"Amazon S3","region_id":"us-west-2","region_name":"Oregon"},
		{"service":"ec2-eu-west-1","service_name":"Amazon EC2","region_id":"eu-west-1","region_name":"Ireland"},
		{"service":"health","service_name":"AWS Health","region_name":null}
	]`

	var req ServicesReq
	require.NoError(t, json.Unmarshal([]byte(raw), &req))

	result := fetchComponentsHelper(req)
	assert.Empty(t, result.UngroupedComponents)
	require.Len(t, result.GroupedComponents, 3)

	// groups are sorted by provider id
	assert.Equal(t, "eu-west-1", result.GroupedComponents[0].ProviderID)
	assert.Equal(t, "eu-west-1 (Ireland)", result.GroupedComponents[0].Name)
	assert.Equal(t, "global", result.GroupedComponents[1].ProviderID)
	assert.Equal(t, "Global", result.GroupedComponents[1].Name)
	assert.Equal(t, "health", result.GroupedComponents[1].Components[0].ProviderID)

	oregon := result.GroupedComponents[2]
	assert.Equal(t, "us-west-2", oregon.ProviderID)
	require.Len(t, oregon.Components, 2)
	assert.Equal(t, "Amazon EC2", oregon.Components[0].Name)
	assert.Equal(t, "ec2-us-west-2", oregon.Components[0].ProviderID)
}

func TestFetchIncidentsHelper(t *testing.T) {
	raw := `{
		"ec2-us-west-2": [
			{
				"arn": "arn:aws:health:us-west-2::event/EC2/ISSUE/ABC",
				"summary": "[RESOLVED] Elevated Launch Failures",
				"status": "2",
				"date": "1794005465",
				"impacted_services": {
					"ec2-us-west-2": {"service_name": "Amazon EC2", "current": "0", "max": "2"},
					"batch-us-west-2": {"service_name": "AWS Batch", "current": "0", "max": "1"}
				},
				"event_log": [
					{"summary": "Elevated Launch Failures", "message": "Investigating.", "status": "1", "timestamp": 1794005465},
					{"summary": "Elevated Launch Failures", "message": "Hidden.", "status": "-1", "timestamp": 1794006000},
					{"summary": "[RESOLVED] Elevated Launch Failures", "message": "Resolved.", "status": "0", "timestamp": 1794009665}
				]
			}
		],
		"directconnect-eu-central-1": [
			{
				"arn": "arn:aws:health:eu-central-1::event/DX/ISSUE/DEF",
				"summary": "Connectivity Issues",
				"status": "3",
				"date": "1794000000",
				"event_log": [
					{"summary": "Connectivity Issues", "message": "Investigating.", "status": 3, "timestamp": 1794000000}
				]
			},
			{
				"arn": "arn:aws:health:eu-central-1::event/DX/ISSUE/NO_LOG",
				"summary": "No updates",
				"status": "1",
				"date": "1794000001",
				"event_log": []
			}
		],
		"s3-us-west-2": [
			{
				"arn": "arn:aws:health:us-west-2::event/EC2/ISSUE/ABC",
				"summary": "Duplicate under another key",
				"status": "1",
				"date": "1794005465",
				"event_log": [{"message": "dup", "status": "1", "timestamp": 1794005465}]
			}
		]
	}`

	var req HistoryEventsReq
	require.NoError(t, json.Unmarshal([]byte(raw), &req))

	result, skipped := fetchIncidentsHelper(req, nil)
	require.Empty(t, skipped)
	// events without updates are skipped and the repeated arn is only returned once
	require.Len(t, result, 2)

	// keys are walked in sorted order
	dx := result[0]
	assert.Equal(t, "Connectivity Issues", dx.Name)
	assert.Equal(t, "arn:aws:health:eu-central-1::event/DX/ISSUE/DEF", dx.ProviderID)
	assert.Equal(t, "https://health.aws.amazon.com/health/status?eventID=arn%3Aaws%3Ahealth%3Aeu-central-1%3A%3Aevent%2FDX%2FISSUE%2FDEF", dx.Link)
	providerImpact, ok := dx.ProviderImpact.Get()
	assert.True(t, ok)
	assert.Equal(t, "3", providerImpact)
	impact, ok := dx.Impact.Get()
	assert.True(t, ok)
	assert.Equal(t, "disrupted", impact)
	// no impacted_services, falls back to the key the event is filed under
	require.Len(t, dx.Components, 1)
	assert.Equal(t, "directconnect-eu-central-1", dx.Components[0].ProviderID)
	// status given as a number instead of a string
	require.Len(t, dx.Updates, 1)
	assert.Equal(t, "investigating", dx.Updates[0].Status)
	assert.Equal(t, "3", dx.Updates[0].ProviderStatus)

	ec2 := result[1]
	assert.Equal(t, "Elevated Launch Failures", ec2.Name)
	assert.Equal(t, time.Unix(1794005465, 0).UTC(), ec2.ProviderCreatedAt)
	impact, ok = ec2.Impact.Get()
	assert.True(t, ok)
	assert.Equal(t, "degraded", impact)
	providerImpact, _ = ec2.ProviderImpact.Get()
	assert.Equal(t, "2", providerImpact)

	require.Len(t, ec2.Components, 2)
	assert.Equal(t, "batch-us-west-2", ec2.Components[0].ProviderID)
	assert.Equal(t, "AWS Batch", ec2.Components[0].Name)
	assert.Equal(t, "ec2-us-west-2", ec2.Components[1].ProviderID)

	// the hidden (-1) update is dropped
	require.Len(t, ec2.Updates, 2)
	assert.Equal(t, "investigating", ec2.Updates[0].Status)
	assert.Equal(t, "arn:aws:health:us-west-2::event/EC2/ISSUE/ABC#1794005465", ec2.Updates[0].ProviderID)
	assert.Equal(t, "resolved", ec2.Updates[1].Status)
	assert.Equal(t, "0", ec2.Updates[1].ProviderStatus)
	assert.Equal(t, "Resolved.", ec2.Updates[1].Description)
}

func TestFetchIncidentsHelperUnknownImpact(t *testing.T) {
	raw := `{"ec2-us-west-2": [{"arn": "a", "summary": "x", "status": "0", "date": "1",
		"event_log": [{"message": "m", "status": "0", "timestamp": 1}]}]}`

	var req HistoryEventsReq
	require.NoError(t, json.Unmarshal([]byte(raw), &req))

	result, skipped := fetchIncidentsHelper(req, nil)
	require.Empty(t, skipped)
	require.Len(t, result, 1)
	_, ok := result[0].Impact.Get()
	assert.False(t, ok)
	_, ok = result[0].ProviderImpact.Get()
	assert.False(t, ok)
}

func TestFetchIncidentsHelperResolution(t *testing.T) {
	raw := `{
		"s3-eu-central-2": [{"arn": "a", "summary": "[Resolved] Errors", "status": "2", "date": "1",
			"impacted_services": {"batch-eu-central-2": {"service_name": "AWS Batch", "current": "0"}},
			"event_log": [{"message": "x", "status": "1", "timestamp": 10}, {"message": "y", "status": "1", "timestamp": 20}]}],
		"multipleservices-me-south-1": [{"arn": "b", "summary": "Region Availability", "status": "3", "date": "1",
			"impacted_services": {
				"cloudfront": {"service_name": "Amazon CloudFront", "current": "0"},
				"route53": {"service_name": "Amazon Route 53", "current": "0"},
				"ec2-me-south-1": {"service_name": "Amazon EC2", "current": "3"}
			},
			"impacted_service_status_changes": [
				{"service": "route53", "previous_status": "0", "current_status": "1", "timestamp": 10000},
				{"service": "route53", "previous_status": "1", "current_status": "0", "timestamp": 25000}
			],
			"event_log": [{"message": "x", "status": "3", "timestamp": 30}, {"message": "y", "status": "3", "timestamp": 30}]}]
	}`
	var req HistoryEventsReq
	require.NoError(t, json.Unmarshal([]byte(raw), &req))

	result, skipped := fetchIncidentsHelper(req, nil)
	require.Empty(t, skipped)
	require.Len(t, result, 2)

	open := result[0]
	require.Len(t, open.Updates, 2)
	assert.Equal(t, "b#30", open.Updates[0].ProviderID)
	assert.Equal(t, "b#30#2", open.Updates[1].ProviderID, "updates in the same second are both kept")
	assert.Equal(t, map[string]time.Time{
		"cloudfront": time.Unix(30, 0).UTC(),
		"route53":    time.Unix(25, 0).UTC(),
	}, open.RecoveredAt)

	closed := result[1]
	assert.Equal(t, "Errors", closed.Name)
	require.Len(t, closed.Updates, 3)
	assert.Equal(t, "resolved", closed.Updates[2].Status)
	assert.Equal(t, time.Unix(20, 0).UTC(), closed.Updates[2].StatusTime)
	// the service the event is filed under is affected, listed or not
	require.Len(t, closed.Components, 2)
	assert.Equal(t, "s3-eu-central-2", closed.Components[1].ProviderID)
}

func TestFetchIncidentsHelperMalformedEvent(t *testing.T) {
	raw := `{"ec2-us-west-2": [
		{"arn": "a", "summary": "bad status", "status": "open", "date": "1", "event_log": []},
		{"arn": "b", "summary": "bad services", "status": "1", "date": "1", "impacted_services": [], "event_log": []},
		{"arn": "c", "summary": "bad time", "status": "1", "date": "1", "event_log": [{"message": "m", "status": "1", "timestamp": 1.5}]},
		{"summary": "no arn", "status": "1", "date": "1", "event_log": []},
		{"arn": "good", "summary": "o\u0000k", "status": "1", "date": "1", "event_log": [{"message": "m\u0000\u0000", "status": "1", "timestamp": "5"}]}
	]}`
	var req HistoryEventsReq
	require.NoError(t, json.Unmarshal([]byte(raw), &req))

	result, skipped := fetchIncidentsHelper(req, nil)
	assert.Len(t, skipped, 4)
	require.Len(t, result, 1)
	assert.Equal(t, "ok", result[0].Name)
	assert.Equal(t, "m", result[0].Updates[0].Description)
	assert.Equal(t, time.Unix(5, 0).UTC(), result[0].Updates[0].StatusTime)
}

func TestFetchIncidentsHelperTitleAndSeverity(t *testing.T) {
	event := func(arn, status string) string {
		return `[{"arn": "` + arn + `", "summary": "Errors", "status": "` + status + `", "date": "1", "event_log": [{"message": "m", "status": "1", "timestamp": 1}]}]`
	}
	raw := `{"cloudfront": ` + event("a", "2") + `, "new-eu-west-1": ` + event("b", "7") + `, "s3-eu-central-2": ` + event("c", "3") + `}`
	var req HistoryEventsReq
	require.NoError(t, json.Unmarshal([]byte(raw), &req))
	zurich := "Zurich"

	result, _ := fetchIncidentsHelper(req, ServicesReq{
		{Service: "cloudfront", ServiceName: "Amazon CloudFront"},
		{Service: "s3-eu-central-2", ServiceName: "Amazon S3", RegionID: "eu-central-2", RegionName: &zurich},
	})
	require.Len(t, result, 3)
	assert.Equal(t, "Amazon CloudFront: Errors", result[0].Name)
	assert.Equal(t, incidents.SeverityMinor, result[0].Severity)
	assert.Equal(t, "Errors", result[1].Name)
	assert.Equal(t, incidents.SeverityUnknown, result[1].Severity)
	assert.Equal(t, "Amazon S3 (Zurich): Errors", result[2].Name)
	assert.Equal(t, incidents.SeverityMajor, result[2].Severity)
}
