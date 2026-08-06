package constant

type ContextKey string

const (
	ContextKeyTokenCountMeta  ContextKey = "token_count_meta"
	ContextKeyPromptTokens    ContextKey = "prompt_tokens"
	ContextKeyEstimatedTokens ContextKey = "estimated_tokens"

	ContextKeyOriginalModel    ContextKey = "original_model"
	ContextKeyRequestStartTime ContextKey = "request_start_time"
	ContextKeyRequestIsStream  ContextKey = "request_is_stream"

	/* token related keys */
	ContextKeyTokenUnlimited                         ContextKey = "token_unlimited_quota"
	ContextKeyTokenKey                               ContextKey = "token_key"
	ContextKeyTokenId                                ContextKey = "token_id"
	ContextKeyTokenGroup                             ContextKey = "token_group"
	ContextKeyTokenSpecificChannelId                 ContextKey = "specific_channel_id"
	ContextKeyTokenModelLimitEnabled                 ContextKey = "token_model_limit_enabled"
	ContextKeyTokenModelLimit                        ContextKey = "token_model_limit"
	ContextKeyTokenCrossGroupRetry                   ContextKey = "token_cross_group_retry"
	ContextKeySubrouterSortMode                      ContextKey = "subrouter_sort_mode"
	ContextKeySubrouterRoutePreference               ContextKey = "subrouter_route_preference"
	ContextKeyIncludeOfficialChannels                ContextKey = "include_official_channels"
	ContextKeyOfficialKeyMaxDiscount                 ContextKey = "official_key_max_discount"
	ContextKeyOfficialChannelId                      ContextKey = "official_channel_id"
	ContextKeyDistributorOfficialChannelMaxDiscounts ContextKey = "distributor_official_channel_max_discounts"
	ContextKeyDistributorOfficialChannelMarkups      ContextKey = "distributor_official_channel_markups"
	ContextKeyDistributorOfficialPriceChannelId      ContextKey = "distributor_official_price_channel_id"

	/* channel related keys */
	ContextKeyChannelId                ContextKey = "channel_id"
	ContextKeyChannelName              ContextKey = "channel_name"
	ContextKeyChannelCreateTime        ContextKey = "channel_create_time"
	ContextKeyChannelBaseUrl           ContextKey = "base_url"
	ContextKeyChannelType              ContextKey = "channel_type"
	ContextKeyChannelSetting           ContextKey = "channel_setting"
	ContextKeyChannelOtherSetting      ContextKey = "channel_other_setting"
	ContextKeyChannelProviderId        ContextKey = "channel_provider_id"
	ContextKeyChannelIsMarketplace     ContextKey = "channel_is_marketplace"
	ContextKeyChannelParamOverride     ContextKey = "param_override"
	ContextKeyChannelHeaderOverride    ContextKey = "header_override"
	ContextKeyChannelOrganization      ContextKey = "channel_organization"
	ContextKeyChannelAutoBan           ContextKey = "auto_ban"
	ContextKeyChannelModelMapping      ContextKey = "model_mapping"
	ContextKeyChannelStatusCodeMapping ContextKey = "status_code_mapping"
	ContextKeyChannelIsMultiKey        ContextKey = "channel_is_multi_key"
	ContextKeyChannelMultiKeyIndex     ContextKey = "channel_multi_key_index"
	ContextKeyChannelKey               ContextKey = "channel_key"

	ContextKeyAutoGroup           ContextKey = "auto_group"
	ContextKeyAutoGroupIndex      ContextKey = "auto_group_index"
	ContextKeyAutoGroupRetryIndex ContextKey = "auto_group_retry_index"

	ContextKeySubrouterProviderIndex       ContextKey = "subrouter_provider_index"
	ContextKeySubrouterProviderRound       ContextKey = "subrouter_provider_round"
	ContextKeySubrouterFailedChannels      ContextKey = "subrouter_failed_channels"
	ContextKeyRetryExcludedChannels        ContextKey = "retry_excluded_channels"
	ContextKeySubrouterFailedProviders     ContextKey = "subrouter_failed_providers"
	ContextKeySubrouterProviderFilter      ContextKey = "subrouter_provider_filter"
	ContextKeySubrouterModelProviderFilter ContextKey = "subrouter_model_provider_filter"
	ContextKeySubrouterProvidersExhausted  ContextKey = "subrouter_providers_exhausted"
	ContextKeySubrouterResponsesReplay     ContextKey = "subrouter_responses_replay"
	ContextKeySubrouterClaudeReplay        ContextKey = "subrouter_claude_replay"

	/* distributor (分销商) related keys */
	ContextKeyDistributorId               ContextKey = "distributor_id"
	ContextKeyDistributor                 ContextKey = "distributor"
	ContextKeyIsDistSite                  ContextKey = "is_dist_site"
	ContextKeyDistSiteCandidate           ContextKey = "dist_site_candidate"
	ContextKeyDistMarkup                  ContextKey = "dist_markup"
	ContextKeyDistributorKeyGroupDiscount ContextKey = "distributor_key_group_discount"

	/* user related keys */
	ContextKeyUserId      ContextKey = "id"
	ContextKeyUserSetting ContextKey = "user_setting"
	ContextKeyUserQuota   ContextKey = "user_quota"
	ContextKeyUserStatus  ContextKey = "user_status"
	ContextKeyUserEmail   ContextKey = "user_email"
	ContextKeyUserGroup   ContextKey = "user_group"
	ContextKeyUsingGroup  ContextKey = "group"
	ContextKeyUserName    ContextKey = "username"

	ContextKeyLocalCountTokens ContextKey = "local_count_tokens"

	ContextKeySystemPromptOverride ContextKey = "system_prompt_override"

	// ContextKeyFileSourcesToCleanup stores file sources that need cleanup when request ends
	ContextKeyFileSourcesToCleanup ContextKey = "file_sources_to_cleanup"

	// ContextKeyAdminRejectReason stores an admin-only reject/block reason extracted from upstream responses.
	// It is not returned to end users, but can be persisted into consume/error logs for debugging.
	ContextKeyAdminRejectReason ContextKey = "admin_reject_reason"

	// ContextKeyResponseHasUsableOutput marks whether the upstream response produced any usable
	// user-facing output (text, tool calls, or media result). This is used to avoid charging
	// fixed-price requests that only returned reasoning/usage but no actual result.
	ContextKeyResponseHasUsableOutput       ContextKey = "response_has_usable_output"
	ContextKeyResponsesBillableStreamOutput ContextKey = "responses_billable_stream_output"

	// ContextKeyResponsePollutionDetected marks upstream output blocked by response pollution guard.
	ContextKeyResponsePollutionDetected ContextKey = "response_pollution_detected"
	ContextKeyResponsePollutionMatches  ContextKey = "response_pollution_matches"

	// ContextKeyOpenAIResponseId stores the latest OpenAI Responses/Compaction response id seen
	// during the current request so subrouter can keep follow-up requests pinned to the same provider.
	ContextKeyOpenAIResponseId ContextKey = "openai_response_id"
	// ContextKeyOpenAIResponseItemIds stores Responses output item IDs from the
	// current attempt. Codex clients can replay these IDs without a
	// previous_response_id, so smart routing uses them as provider affinity keys.
	ContextKeyOpenAIResponseItemIds ContextKey = "openai_response_item_ids"

	// ContextKeyResponsesTerminalEventSent records that a Responses SSE terminal
	// event (completed/failed/incomplete/cancelled) was already delivered.
	// The outer retry/error handler uses it to avoid appending a duplicate
	// response.failed event after a provider error.
	ContextKeyResponsesTerminalEventSent ContextKey = "responses_terminal_event_sent"
	// ContextKeyResponsesLastSequenceNumber records the last Responses SSE
	// sequence_number successfully delivered to the downstream client. Synthetic
	// terminal events must continue this sequence or strict clients may ignore
	// them and report that the stream disconnected before completion.
	ContextKeyResponsesLastSequenceNumber ContextKey = "responses_last_sequence_number"

	// ContextKeyLanguage stores the user's language preference for i18n
	ContextKeyLanguage ContextKey = "language"

	// ContextKeyIsChannelTest marks internal model/channel probe requests.
	ContextKeyIsChannelTest ContextKey = "is_channel_test"

	// ContextKeyConsumeQuota controls whether a probe request should consume user quota.
	ContextKeyConsumeQuota ContextKey = "consume_quota"
)

const ProviderModelProbeNoChargeTokenPrefix = "SubRouter 管理员模型检测免计费 - "
