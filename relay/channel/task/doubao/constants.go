package doubao

import (
	"strings"

	"github.com/abingyyds/Coresubrouter/constant"
)

var LegacyModelList = []string{
	"doubao-seedance-1-0-lite-t2v",
	"doubao-seedance-1-0-lite-i2v",
}

// Keep the task adaptor aligned with the official-key market while preserving
// the two historical Lite IDs for existing manually configured channels.
var ModelList = append(
	constant.GetOfficialChannelModelList(constant.ChannelTypeDoubaoVideo),
	LegacyModelList...,
)

var ChannelName = "doubao-video"

type videoPriceKey struct {
	is1080p       bool
	is4k          bool
	hasVideo      bool
	audioDisabled bool
	isFlex        bool
}

var videoPriceTable = map[string]map[videoPriceKey]float64{
	"doubao-seedance-2-0-260128": {
		{hasVideo: false}:                46.0,
		{hasVideo: true}:                 28.0,
		{is1080p: true, hasVideo: false}: 51.0,
		{is1080p: true, hasVideo: true}:  31.0,
		{is4k: true, hasVideo: false}:    26.0,
		{is4k: true, hasVideo: true}:     16.0,
	},
	"doubao-seedance-2-0-fast-260128": {
		{hasVideo: false}: 37.0,
		{hasVideo: true}:  22.0,
	},
	"doubao-seedance-2-0-mini-260615": {
		{hasVideo: false}: 23.0,
		{hasVideo: true}:  14.0,
	},
	"doubao-seedance-1-5-pro-251215": {
		{}:                                  16.0,
		{audioDisabled: true}:               8.0,
		{isFlex: true}:                      8.0,
		{audioDisabled: true, isFlex: true}: 4.0,
	},
	"doubao-seedance-1-0-pro-250528": {
		{}:             15.0,
		{isFlex: true}: 7.5,
	},
	"doubao-seedance-1-0-pro-fast-251015": {
		{}:             4.2,
		{isFlex: true}: 2.1,
	},
}

func GetVideoInputRatio(modelName, resolution string, hasVideo, generateAudio bool, serviceTier string) (float64, bool) {
	prices, ok := videoPriceTable[modelName]
	if !ok {
		return 0, false
	}
	base := prices[videoPriceKey{}]
	if base <= 0 {
		return 0, false
	}
	res := strings.ToLower(strings.TrimSpace(resolution))
	key := videoPriceKey{}
	switch modelName {
	case "doubao-seedance-2-0-260128":
		key.is1080p = res == "1080p"
		key.is4k = res == "4k"
		key.hasVideo = hasVideo
	case "doubao-seedance-2-0-fast-260128", "doubao-seedance-2-0-mini-260615":
		key.hasVideo = hasVideo
	case "doubao-seedance-1-5-pro-251215":
		key.audioDisabled = !generateAudio
		key.isFlex = strings.EqualFold(strings.TrimSpace(serviceTier), "flex")
	case "doubao-seedance-1-0-pro-250528", "doubao-seedance-1-0-pro-fast-251015":
		key.isFlex = strings.EqualFold(strings.TrimSpace(serviceTier), "flex")
	}
	price, ok := prices[key]
	if !ok {
		return 1.0, true
	}
	return price / base, true
}
