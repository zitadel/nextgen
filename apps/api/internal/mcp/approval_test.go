package mcp

import (
	"net/http"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const pendingBody = `{"code":"auth.approval_required","message":"…","details":{"details":` +
	`{"decision_id":"dec_1","approval_id":"apv_1","approval_url":"https://console.example/console/approvals/apv_1"}}}`

// Only a 403 auth.approval_required that names the approval page is a call
// waiting for a person; any other refusal is the operation's own answer.
func TestApprovalPending(t *testing.T) {
	t.Parallel()
	pending, ok := approvalPending(http.StatusForbidden, []byte(pendingBody))
	require.True(t, ok)
	assert.Equal(t, "dec_1", pending.DecisionID)
	assert.Equal(t, "https://console.example/console/approvals/apv_1", pending.ApprovalURL)

	for name, answer := range map[string]struct {
		status int
		body   string
	}{
		"another status":  {http.StatusUnauthorized, pendingBody},
		"another code":    {http.StatusForbidden, `{"code":"auth.scope_insufficient","details":{"details":{"approval_url":"x"}}}`},
		"no approval url": {http.StatusForbidden, `{"code":"auth.approval_required"}`},
		"not json":        {http.StatusForbidden, `forbidden`},
	} {
		_, ok := approvalPending(answer.status, []byte(answer.body))
		assert.False(t, ok, name)
	}
}

// A client on the multi-round-trip revision that opens URLs gets the
// approval page as a URL-mode question; every other client, and a call sent
// again that is still waiting, gets the page's URL to hand the person.
func TestAskApproval(t *testing.T) {
	t.Parallel()
	pending, ok := approvalPending(http.StatusForbidden, []byte(pendingBody))
	require.True(t, ok)
	op := operation{id: "createInvitation"}
	outer := func(version string) *http.Request {
		r, err := http.NewRequest(http.MethodPost, "https://zitadel.example/mcp", nil)
		require.NoError(t, err)
		r.Header.Set(protocolVersionHeader, version)
		return r
	}

	asked := askApproval(op, pending, outer(multiRoundTripVersion), true, false)
	require.Contains(t, asked.InputRequests, approval)
	question, ok := asked.InputRequests[approval].(*sdk.ElicitParams)
	require.True(t, ok)
	assert.Equal(t, "url", question.Mode)
	assert.Equal(t, pending.ApprovalURL, question.URL)
	assert.Equal(t, "dec_1", question.ElicitationID)

	for name, result := range map[string]*sdk.CallToolResult{
		"an older revision":          askApproval(op, pending, outer("2025-11-25"), true, false),
		"a client that opens no URL": askApproval(op, pending, outer(multiRoundTripVersion), false, false),
		"sent again, still waiting":  askApproval(op, pending, outer(multiRoundTripVersion), true, true),
	} {
		assert.Empty(t, result.InputRequests, name)
		assert.True(t, result.IsError, name)
		text := result.Content[0].(*sdk.TextContent).Text
		assert.Contains(t, text, pending.ApprovalURL, name)
		assert.Contains(t, text, "auth.approval_required", name)
		assert.Contains(t, text, "createInvitation again with the same arguments", name)
	}
}
