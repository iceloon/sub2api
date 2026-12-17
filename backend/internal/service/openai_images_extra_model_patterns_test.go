//go:build unit

package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestImagesModelMatchesExtraPrefixWildcard(t *testing.T) {
	cases := []struct {
		model    string
		patterns []string
		want     bool
	}{
		// 含 * 的条目按通配符整串匹配
		{"doubao-seedream-5-5-261028", []string{"*seedream*"}, true},
		{"seedream-4.0", []string{"*seedream*"}, true},
		{"byteplus/Seedream-5-0-pro", []string{"*seedream*"}, true}, // * 可跨 /，不区分大小写
		{"doubao-seedance-2-0", []string{"*seedream*"}, false},
		{"gemini-nano-banana-2.1", []string{"*-banana-*"}, true},
		{"nano-banana", []string{"*-banana-*"}, false}, // 末尾没有 "-"
		{"flux-image-pro", []string{"*-image-*"}, true},
		{"doubao-seedream-5-0", []string{"doubao-*-5-0"}, true},      // 中间通配
		{"doubao-seedream-5-0-pro", []string{"doubao-*-5-0"}, false}, // 末段锚定结尾
		{"seedream", []string{"seedream*"}, true},                    // * 可匹配空串
		{"seedream", []string{"*seedream"}, true},
		{"aseedream", []string{"seedream*"}, false}, // 首段锚定开头
		{"abab", []string{"*ab*ab"}, true},
		{"anything", []string{"*"}, true},
		{"x", []string{"**"}, true},
		// 不含 * 的条目保持前缀匹配，兼容旧配置
		{"doubao-seedream-5-5", []string{"doubao-seedream-"}, true},
		{"x-doubao-seedream", []string{"doubao-seedream-"}, false},
		// 多条规则任一命中即可；空白条目忽略
		{"flux-1", []string{" ", "*seedream*", "flux-"}, true},
		{"", []string{"*"}, false},
	}
	for _, c := range cases {
		require.Equal(t, c.want, imagesModelMatchesExtraPrefix(c.model, c.patterns), "model=%q patterns=%q", c.model, c.patterns)
	}
}

// 内置原生生图模型不参与额外规则，宽泛规则不能把它们改成只走 api_key 账号。
func TestImagesModelMatchesExtraPrefixSkipsBuiltinNative(t *testing.T) {
	broad := []string{"*", "*-image-*", "*image*", "gpt-", "grok-"}
	for _, m := range []string{"gpt-image-2", "gpt-image-2.5-flare", "GPT-Image-2.6-sunburst", "grok-imagine", "grok-imagine-image-2.0"} {
		require.False(t, imagesModelMatchesExtraPrefix(m, broad), m)
	}

	req := &OpenAIImagesRequest{Model: "grok-imagine-image-2.0", extraModelPrefixes: broad}
	require.NotEqual(t, OpenAIImagesCapabilityAPIKey, req.RequiredCapabilityForModel("grok-imagine-image-2.0"))

	req = &OpenAIImagesRequest{Model: "doubao-seedream-5-5-261028", extraModelPrefixes: []string{"*seedream*"}}
	require.Equal(t, OpenAIImagesCapabilityAPIKey, req.RequiredCapabilityForModel("doubao-seedream-5-5-261028"))
	require.NoError(t, validateCompatibleImagesModelWithExtras("doubao-seedream-5-5-261028", []string{"*seedream*"}))
	require.Error(t, validateCompatibleImagesModelWithExtras("doubao-seedance-2-0", []string{"*seedream*"}))
}
