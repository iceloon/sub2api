package apicompat

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func collectChatToolArgs(t *testing.T, events []*ResponsesStreamEvent) (string, int) {
	t.Helper()
	state := NewResponsesEventToChatState()
	state.Model = "gemini-helium"
	state.SentRole = true
	var args string
	argChunks := 0
	for _, evt := range events {
		for _, chunk := range ResponsesEventToChatChunks(evt, state) {
			for _, tc := range chunk.Choices[0].Delta.ToolCalls {
				if tc.Function.Arguments != "" {
					args += tc.Function.Arguments
					argChunks++
				}
			}
		}
	}
	return args, argChunks
}

// Perplexity 只发 output_item.added/done（item 自带完整参数），不发 *_arguments.delta。
func TestResponsesEventToChatChunks_OutputItemDoneFillsMissingArgs(t *testing.T) {
	item := &ResponsesOutput{Type: "function_call", CallID: "call_1", Name: "terminal", Arguments: `{"command":"echo ok"}`}
	args, n := collectChatToolArgs(t, []*ResponsesStreamEvent{
		{Type: "response.output_item.added", OutputIndex: 0, Item: item},
		{Type: "response.output_item.done", OutputIndex: 0, Item: item},
	})
	assert.Equal(t, `{"command":"echo ok"}`, args)
	assert.Equal(t, 1, n)
}

// 标准 OpenAI 流程：分片已经发完，output_item.done 不应再重复下发参数。
func TestResponsesEventToChatChunks_OutputItemDoneNoDuplicateAfterDeltas(t *testing.T) {
	full := `{"command":"echo ok"}`
	args, n := collectChatToolArgs(t, []*ResponsesStreamEvent{
		{Type: "response.output_item.added", OutputIndex: 0, Item: &ResponsesOutput{Type: "function_call", CallID: "call_1", Name: "terminal"}},
		{Type: "response.function_call_arguments.delta", OutputIndex: 0, Delta: `{"command":`},
		{Type: "response.function_call_arguments.delta", OutputIndex: 0, Delta: `"echo ok"}`},
		{Type: "response.function_call_arguments.done", OutputIndex: 0, Arguments: full},
		{Type: "response.output_item.done", OutputIndex: 0, Item: &ResponsesOutput{Type: "function_call", CallID: "call_1", Name: "terminal", Arguments: full}},
	})
	assert.Equal(t, full, args)
	assert.Equal(t, 2, n)
}

// 只收到部分分片时，output_item.done 只补剩余部分。
func TestResponsesEventToChatChunks_OutputItemDoneCompletesPartialDeltas(t *testing.T) {
	full := `{"command":"echo ok"}`
	args, _ := collectChatToolArgs(t, []*ResponsesStreamEvent{
		{Type: "response.output_item.added", OutputIndex: 0, Item: &ResponsesOutput{Type: "function_call", CallID: "call_1", Name: "terminal"}},
		{Type: "response.function_call_arguments.delta", OutputIndex: 0, Delta: `{"command":`},
		{Type: "response.output_item.done", OutputIndex: 0, Item: &ResponsesOutput{Type: "function_call", CallID: "call_1", Name: "terminal", Arguments: full}},
	})
	assert.Equal(t, full, args)
}

func TestResponsesEventToChatChunks_OutputItemDoneCustomToolInput(t *testing.T) {
	item := &ResponsesOutput{Type: "custom_tool_call", CallID: "call_p", Name: "apply_patch", Input: "*** Begin Patch"}
	args, n := collectChatToolArgs(t, []*ResponsesStreamEvent{
		{Type: "response.output_item.added", OutputIndex: 2, Item: &ResponsesOutput{Type: "custom_tool_call", CallID: "call_p", Name: "apply_patch"}},
		{Type: "response.output_item.done", OutputIndex: 2, Item: item},
	})
	assert.Equal(t, "*** Begin Patch", args)
	assert.Equal(t, 1, n)
}

// 非工具 item 或未注册的 output_index 不产生任何 chunk。
func TestResponsesEventToChatChunks_OutputItemDoneIgnoresOthers(t *testing.T) {
	state := NewResponsesEventToChatState()
	state.SentRole = true
	require.Empty(t, ResponsesEventToChatChunks(&ResponsesStreamEvent{
		Type: "response.output_item.done", OutputIndex: 0,
		Item: &ResponsesOutput{Type: "message", Role: "assistant"},
	}, state))
	require.Empty(t, ResponsesEventToChatChunks(&ResponsesStreamEvent{
		Type: "response.output_item.done", OutputIndex: 5,
		Item: &ResponsesOutput{Type: "function_call", CallID: "x", Name: "y", Arguments: "{}"},
	}, state))
}
