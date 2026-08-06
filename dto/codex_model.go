package dto

type CodexModelsResponse struct {
	Models []CodexModelInfo `json:"models"`
}

type CodexReasoningEffort struct {
	Effort      string `json:"effort"`
	Description string `json:"description"`
}

type CodexTruncationPolicy struct {
	Mode  string `json:"mode"`
	Limit int64  `json:"limit"`
}

type CodexModelInfo struct {
	Slug                        string                 `json:"slug"`
	DisplayName                 string                 `json:"display_name"`
	Description                 string                 `json:"description"`
	DefaultReasoningLevel       *string                `json:"default_reasoning_level"`
	SupportedReasoningLevels    []CodexReasoningEffort `json:"supported_reasoning_levels"`
	ShellType                   string                 `json:"shell_type"`
	Visibility                  string                 `json:"visibility"`
	SupportedInAPI              bool                   `json:"supported_in_api"`
	Priority                    int                    `json:"priority"`
	AdditionalSpeedTiers        []string               `json:"additional_speed_tiers"`
	ServiceTiers                []any                  `json:"service_tiers"`
	AvailabilityNUX             any                    `json:"availability_nux"`
	Upgrade                     any                    `json:"upgrade"`
	BaseInstructions            string                 `json:"base_instructions"`
	IncludeSkillsInstructions   bool                   `json:"include_skills_usage_instructions"`
	SupportsReasoningSummaries  bool                   `json:"supports_reasoning_summaries"`
	DefaultReasoningSummary     string                 `json:"default_reasoning_summary"`
	SupportVerbosity            bool                   `json:"support_verbosity"`
	DefaultVerbosity            *string                `json:"default_verbosity"`
	ApplyPatchToolType          *string                `json:"apply_patch_tool_type"`
	WebSearchToolType           string                 `json:"web_search_tool_type"`
	TruncationPolicy            CodexTruncationPolicy  `json:"truncation_policy"`
	SupportsParallelToolCalls   bool                   `json:"supports_parallel_tool_calls"`
	SupportsImageDetailOriginal bool                   `json:"supports_image_detail_original"`
	ContextWindow               int64                  `json:"context_window"`
	MaxContextWindow            int64                  `json:"max_context_window"`
	EffectiveContextWindowPct   int64                  `json:"effective_context_window_percent"`
	ExperimentalSupportedTools  []string               `json:"experimental_supported_tools"`
	InputModalities             []string               `json:"input_modalities"`
	SupportsSearchTool          bool                   `json:"supports_search_tool"`
	UseResponsesLite            bool                   `json:"use_responses_lite"`
}
