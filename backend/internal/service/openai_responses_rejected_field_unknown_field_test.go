package service

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// Perplexity 严格校验请求体，Codex 新版带的 client_metadata 会被 400 拒绝。
func TestNormalizeOpenAIResponsesRejectedFieldRetryBodyRemovesUnknownClientMetadata(t *testing.T) {
	body := []byte(`{"model":"gpt-6.3-astra","input":"hi","client_metadata":{"session_id":"s1"}}`)
	for _, resp := range []string{
		`{"error":{"code":"400","message":"invalid request body: json: unknown field \"client_metadata\"","param":"client_metadata","type":"invalid_request"}}`,
		`{"error":{"code":400,"message":"invalid request body: json: unknown field \"client_metadata\"","type":"invalid_request"}}`,
	} {
		retryBody, reason, changed, err := normalizeOpenAIResponsesRejectedFieldRetryBody(http.StatusBadRequest, body, []byte(resp))
		require.NoError(t, err)
		require.True(t, changed)
		require.Equal(t, "client_metadata parameter rejection", reason)
		require.False(t, gjson.GetBytes(retryBody, "client_metadata").Exists())
		require.Equal(t, "gpt-6.3-astra", gjson.GetBytes(retryBody, "model").String())
		require.Equal(t, "hi", gjson.GetBytes(retryBody, "input").String())
	}
}

// 不在白名单里的 unknown field 不删；param 与 message 指向不同字段时也不删。
func TestNormalizeOpenAIResponsesRejectedFieldRetryBodyKeepsOtherUnknownFields(t *testing.T) {
	tests := []struct {
		name string
		body string
		resp string
	}{
		{
			name: "non allowlisted field",
			body: `{"tools":[{"type":"function","name":"x"}],"client_metadata":{}}`,
			resp: `{"error":{"code":"400","message":"invalid request body: json: unknown field \"tools\"","param":"tools"}}`,
		},
		{
			name: "param conflicts with message",
			body: `{"store":false,"client_metadata":{}}`,
			resp: `{"error":{"code":"400","message":"invalid request body: json: unknown field \"client_metadata\"","param":"store"}}`,
		},
		{
			name: "field absent from body",
			body: `{"input":"hi"}`,
			resp: `{"error":{"code":"400","message":"invalid request body: json: unknown field \"client_metadata\"","param":"client_metadata"}}`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			retryBody, _, changed, err := normalizeOpenAIResponsesRejectedFieldRetryBody(http.StatusBadRequest, []byte(tt.body), []byte(tt.resp))
			require.NoError(t, err)
			require.False(t, changed)
			require.Nil(t, retryBody)
		})
	}
}
