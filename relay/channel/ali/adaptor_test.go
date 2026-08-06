package ali

import (
	"net/http"
	"net/http/httptest"
	"testing"

	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
	relayconstant "github.com/abingyyds/Coresubrouter/relay/constant"
	"github.com/abingyyds/Coresubrouter/service"
	"github.com/abingyyds/Coresubrouter/setting/system_setting"
	"github.com/abingyyds/Coresubrouter/types"
)

func TestNormalizeAliBaseURLSupportsModelStudioSDKBaseURL(t *testing.T) {
	tests := map[string]string{
		"https://dashscope.aliyuncs.com":                                         "https://dashscope.aliyuncs.com",
		"https://dashscope.aliyuncs.com/v1":                                      "https://dashscope.aliyuncs.com",
		"https://workspace.cn-beijing.maas.aliyuncs.com/compatible-mode/v1":      "https://workspace.cn-beijing.maas.aliyuncs.com",
		"https://workspace.ap-southeast-1.maas.aliyuncs.com/compatible-mode/v1/": "https://workspace.ap-southeast-1.maas.aliyuncs.com",
		"https://workspace.cn-beijing.maas.aliyuncs.com/v1/":                     "https://workspace.cn-beijing.maas.aliyuncs.com",
	}
	for input, want := range tests {
		if got := normalizeAliBaseURL(input); got != want {
			t.Fatalf("normalizeAliBaseURL(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestAliChatRequestURLDoesNotDuplicateBareV1BaseURL(t *testing.T) {
	adaptor := &Adaptor{}
	got, err := adaptor.GetRequestURL(&relaycommon.RelayInfo{
		ChannelMeta: &relaycommon.ChannelMeta{ChannelBaseUrl: "https://dashscope.aliyuncs.com/v1"},
		RelayFormat: types.RelayFormatOpenAI,
		RelayMode:   relayconstant.RelayModeChatCompletions,
	})
	if err != nil {
		t.Fatal(err)
	}
	if want := "https://dashscope.aliyuncs.com/compatible-mode/v1/chat/completions"; got != want {
		t.Fatalf("request URL = %q, want %q", got, want)
	}
}

func TestAliAsyncImagePollingNormalizesOfficialSDKBaseURL(t *testing.T) {
	fetchSetting := system_setting.GetFetchSetting()
	oldAllowPrivateIP := fetchSetting.AllowPrivateIp
	oldAllowedPorts := append([]string(nil), fetchSetting.AllowedPorts...)
	fetchSetting.AllowPrivateIp = true
	fetchSetting.AllowedPorts = []string{"1-65535"}
	defer func() {
		fetchSetting.AllowPrivateIp = oldAllowPrivateIP
		fetchSetting.AllowedPorts = oldAllowedPorts
	}()
	service.InitHttpClient()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/tasks/image-1" {
			t.Fatalf("poll path = %q", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"output":{"task_id":"image-1","task_status":"RUNNING"}}`))
	}))
	defer server.Close()

	_, err, _ := updateTask(&relaycommon.RelayInfo{ChannelMeta: &relaycommon.ChannelMeta{ChannelBaseUrl: server.URL + "/compatible-mode/v1", ApiKey: "test-key"}}, "image-1")
	if err != nil {
		t.Fatal(err)
	}
}

func TestSupportsAliAnthropicMessagesDefaultPatterns(t *testing.T) {
	t.Setenv(aliAnthropicMessagesModelsEnv, "")

	tests := []struct {
		model string
		want  bool
	}{
		{model: "qwen-max", want: true},
		{model: "deepseek-v4-pro", want: true},
		{model: "kimi-k2", want: true},
		{model: "glm-4.5", want: true},
		{model: "minimax-m1", want: true},
		{model: "other-model", want: false},
	}

	for _, tt := range tests {
		if got := supportsAliAnthropicMessages(tt.model); got != tt.want {
			t.Fatalf("%s: got %v, want %v", tt.model, got, tt.want)
		}
	}
}

func TestSupportsAliAnthropicMessagesConfiguredPatterns(t *testing.T) {
	t.Setenv(aliAnthropicMessagesModelsEnv, "foo, bar")

	if !supportsAliAnthropicMessages("my-foo-model") {
		t.Fatal("expected configured foo pattern to match")
	}
	if supportsAliAnthropicMessages("qwen-max") {
		t.Fatal("expected qwen not to match when env overrides defaults")
	}
}
