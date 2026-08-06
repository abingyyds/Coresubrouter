package tencent

import (
	"strings"

	"github.com/abingyyds/Coresubrouter/constant"
	"github.com/abingyyds/Coresubrouter/relay/channel"
	"github.com/abingyyds/Coresubrouter/relay/channel/openai"
	relaycommon "github.com/abingyyds/Coresubrouter/relay/common"
)

const tokenHubBaseURL = "https://tokenhub.tencentmaas.com"

// DispatchAdaptor routes legacy AppId|SecretId|SecretKey credentials through
// Tencent TC3 and single TokenHub keys through the OpenAI-compatible API.
type DispatchAdaptor struct {
	channel.Adaptor
}

func (a *DispatchAdaptor) Init(info *relaycommon.RelayInfo) {
	if strings.Contains(info.ApiKey, "|") {
		a.Adaptor = &Adaptor{}
	} else {
		a.Adaptor = &openai.Adaptor{}
		if info.ChannelBaseUrl == "" || info.ChannelBaseUrl == constant.ChannelBaseURLs[constant.ChannelTypeTencent] {
			info.ChannelBaseUrl = tokenHubBaseURL
		}
	}
	a.Adaptor.Init(info)
}

func (a *DispatchAdaptor) GetModelList() []string { return ModelList }

func (a *DispatchAdaptor) GetChannelName() string { return ChannelName }
