package service

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

const invalidEncryptedReasoningUpstreamBody = `{"error":{"message":"invalid encrypted reasoning"}}`

const invalidEncryptedReasoningRequestBody = `{"model":"gpt-5.2","stream":false,"input":[` +
	`{"type":"reasoning","id":"rs_foreign","summary":[],"encrypted_content":"gAAAAforeign"},` +
	`{"type":"message","role":"user","content":[{"type":"input_text","text":"hi"}]}]}`

func newInvalidEncryptedReasoningTestResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}

func newInvalidEncryptedReasoningPassthroughAccount() *Account {
	return &Account{
		ID: 3905, Name: "relay", Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Concurrency: 1,
		Credentials: map[string]any{"api_key": "sk-test", "base_url": "https://relay.example.test"},
		Extra:       map[string]any{"openai_passthrough": true},
		Status:      StatusActive, Schedulable: true,
	}
}

func newInvalidEncryptedReasoningTestContext(body string) (*gin.Context, *httptest.ResponseRecorder) {
	gin.SetMode(gin.TestMode)
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", bytes.NewReader([]byte(body)))
	c.Request.Header.Set("Content-Type", "application/json")
	return c, rec
}

func TestOpenAIPassthrough_InvalidEncryptedReasoningRetriesOnceWithoutEncryptedItems(t *testing.T) {
	c, rec := newInvalidEncryptedReasoningTestContext(invalidEncryptedReasoningRequestBody)
	upstream := &httpUpstreamRecorder{responses: []*http.Response{
		newInvalidEncryptedReasoningTestResponse(http.StatusBadRequest, invalidEncryptedReasoningUpstreamBody),
		newInvalidEncryptedReasoningTestResponse(http.StatusOK,
			`{"id":"resp_1","object":"response","model":"gpt-5.2","status":"completed","output":[],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}`),
	}}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}

	_, err := svc.Forward(context.Background(), c, newInvalidEncryptedReasoningPassthroughAccount(), []byte(invalidEncryptedReasoningRequestBody))

	require.NoError(t, err)
	require.Equal(t, http.StatusOK, rec.Code)
	require.Len(t, upstream.bodies, 2)
	require.Contains(t, string(upstream.bodies[0]), "encrypted_content")
	retryBody := upstream.bodies[1]
	require.NotContains(t, string(retryBody), "encrypted_content")
	require.NotContains(t, string(retryBody), "rs_foreign")
	require.Equal(t, "hi", gjson.GetBytes(retryBody, "input.0.content.0.text").String())
}

func TestOpenAIPassthrough_InvalidEncryptedReasoningRetriesAtMostOnce(t *testing.T) {
	c, rec := newInvalidEncryptedReasoningTestContext(invalidEncryptedReasoningRequestBody)
	upstream := &httpUpstreamRecorder{responses: []*http.Response{
		newInvalidEncryptedReasoningTestResponse(http.StatusBadRequest, invalidEncryptedReasoningUpstreamBody),
		newInvalidEncryptedReasoningTestResponse(http.StatusBadRequest, invalidEncryptedReasoningUpstreamBody),
		newInvalidEncryptedReasoningTestResponse(http.StatusBadRequest, invalidEncryptedReasoningUpstreamBody),
	}}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}

	_, err := svc.Forward(context.Background(), c, newInvalidEncryptedReasoningPassthroughAccount(), []byte(invalidEncryptedReasoningRequestBody))

	require.Error(t, err)
	require.Len(t, upstream.bodies, 2)
	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Contains(t, rec.Body.String(), "invalid encrypted reasoning")
}

func TestOpenAIPassthrough_InvalidEncryptedReasoningWithoutEncryptedItemsDoesNotRetry(t *testing.T) {
	body := `{"model":"gpt-5.2","stream":false,"input":[{"type":"message","role":"user","content":[{"type":"input_text","text":"hi"}]}]}`
	c, rec := newInvalidEncryptedReasoningTestContext(body)
	upstream := &httpUpstreamRecorder{responses: []*http.Response{
		newInvalidEncryptedReasoningTestResponse(http.StatusBadRequest, invalidEncryptedReasoningUpstreamBody),
	}}
	svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}

	_, err := svc.Forward(context.Background(), c, newInvalidEncryptedReasoningPassthroughAccount(), []byte(body))

	require.Error(t, err)
	require.Len(t, upstream.bodies, 1)
	require.Equal(t, http.StatusBadRequest, rec.Code)
}

func TestIsOpenAIInvalidEncryptedContentError_MessageOnlyVariant(t *testing.T) {
	body := []byte(invalidEncryptedReasoningUpstreamBody)
	require.True(t, isOpenAIInvalidEncryptedContentError(http.StatusBadRequest, "invalid encrypted reasoning", body))
	require.True(t, isOpenAIInvalidEncryptedContentError(http.StatusBadRequest, "", body))
	require.False(t, isOpenAIInvalidEncryptedContentError(http.StatusInternalServerError, "invalid encrypted reasoning", body))
	require.False(t, isOpenAIInvalidEncryptedContentError(http.StatusBadRequest, "model not found", []byte(`{"error":{"message":"model not found"}}`)))
}

func TestClassifyOpenAIWSErrorEvent_InvalidEncryptedReasoningMessage(t *testing.T) {
	reason, recoverable := classifyOpenAIWSErrorEventFromRaw("", "", "Invalid encrypted reasoning")
	require.Equal(t, "invalid_encrypted_content", reason)
	require.True(t, recoverable)
}

// LiteLLM 把原始 OpenAI 错误整段包进 message，外层 code 只有 "400"。
const invalidEncryptedContentLiteLLMUpstreamBody = `{"error":{"code":"400","message":"litellm.BadRequestError: OpenAIException - {\n  \"error\": {\n    \"message\": \"The encrypted content gAAAA...Ag== could not be verified. Reason: Encrypted content could not be decrypted or parsed.\",\n    \"type\": \"invalid_request_error\",\n    \"param\": null,\n    \"code\": \"invalid_encrypted_content\"\n  }\n}\n\n This error occurs when load balancing Responses API across deployments with different API keys."}}`

// LiteLLM 的短句变体：只有 "Encrypted content could not be decrypted or parsed."（线上账号 4206 实际返回）。
const invalidEncryptedContentLiteLLMShortUpstreamBody = `{"error":{"code":"400","message":"litellm.BadRequestError: OpenAIException - {\n  \"error\": {\n    \"message\": \"Encrypted content could not be decrypted or parsed.\",\n    \"type\": \"invalid_request_error\",\n    \"param\": \"input[0].encrypted_content\",\n    \"code\": \"invalid_encrypted_content\"\n  }\n}\n\n This error occurs when load balancing Responses API across deployments with different API keys.","param":null,"type":"invalid_request_error"}}`

func TestIsOpenAIInvalidEncryptedContentError_LiteLLMWrappedVariant(t *testing.T) {
	body := []byte(invalidEncryptedContentLiteLLMUpstreamBody)
	require.True(t, isOpenAIInvalidEncryptedContentError(http.StatusBadRequest, "", body))
	require.True(t, isOpenAIInvalidEncryptedContentError(http.StatusBadRequest, "", []byte(invalidEncryptedContentLiteLLMShortUpstreamBody)))
	require.True(t, isOpenAIInvalidEncryptedReasoningMessage("Encrypted content could not be decrypted or parsed."))
	require.True(t, isOpenAIInvalidEncryptedReasoningMessage("The encrypted content gAAA could not be verified. Reason: Encrypted content could not be decrypted or parsed."))
	require.False(t, isOpenAIInvalidEncryptedReasoningMessage("encrypted content is not supported by this model"))
	require.False(t, isOpenAIInvalidEncryptedReasoningMessage("echoed user text: invalid_encrypted_content at secret-upstream.example"))
}

func TestOpenAIForward_LiteLLMWrappedInvalidEncryptedContentRetriesWithoutEncryptedItems(t *testing.T) {
	for _, tc := range []struct {
		passthrough bool
		upstream    string
	}{
		{true, invalidEncryptedContentLiteLLMUpstreamBody},
		{false, invalidEncryptedContentLiteLLMUpstreamBody},
		{true, invalidEncryptedContentLiteLLMShortUpstreamBody},
		{false, invalidEncryptedContentLiteLLMShortUpstreamBody},
	} {
		passthrough := tc.passthrough
		c, rec := newInvalidEncryptedReasoningTestContext(invalidEncryptedReasoningRequestBody)
		upstream := &httpUpstreamRecorder{responses: []*http.Response{
			newInvalidEncryptedReasoningTestResponse(http.StatusBadRequest, tc.upstream),
			newInvalidEncryptedReasoningTestResponse(http.StatusOK,
				`{"id":"resp_1","object":"response","model":"gpt-5.2","status":"completed","output":[],"usage":{"input_tokens":1,"output_tokens":1,"total_tokens":2}}`),
		}}
		svc := &OpenAIGatewayService{cfg: &config.Config{}, httpUpstream: upstream}
		account := newInvalidEncryptedReasoningPassthroughAccount()
		account.Extra = map[string]any{"openai_passthrough": passthrough}

		_, err := svc.Forward(context.Background(), c, account, []byte(invalidEncryptedReasoningRequestBody))

		require.NoError(t, err, "passthrough=%v", passthrough)
		require.Equal(t, http.StatusOK, rec.Code, "passthrough=%v", passthrough)
		require.Len(t, upstream.bodies, 2, "passthrough=%v", passthrough)
		require.NotContains(t, string(upstream.bodies[1]), "encrypted_content", "passthrough=%v", passthrough)
	}
}
