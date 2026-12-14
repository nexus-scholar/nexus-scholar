package ai

// PresetGroup organizes provider presets in the connection wizard.
type PresetGroup string

const (
	GroupLocal        PresetGroup = "local"
	GroupCloud        PresetGroup = "cloud"
	GroupOrganization PresetGroup = "organization"
	GroupCustom       PresetGroup = "custom"
)

// Preset is one curated provider card. It is metadata only: the catalog never
// carries a credential. KeyHint describes the expected key, not its value.
type Preset struct {
	ID          string      `json:"id"`
	Label       string      `json:"label"`
	Group       PresetGroup `json:"group"`
	Kind        Kind        `json:"kind"`
	BaseURL     string      `json:"base_url"`
	KeyRequired bool        `json:"key_required"`
	KeyHint     string      `json:"key_hint"`
	DocsURL     string      `json:"docs_url"`
	Notes       string      `json:"notes"`
	Models      []string    `json:"models"`
}

var presets = []Preset{
	{
		ID: "openai", Label: "OpenAI", Group: GroupCloud, Kind: KindOpenAICompatible,
		BaseURL: "https://api.openai.com/v1", KeyRequired: true,
		KeyHint: "OpenAI API key", DocsURL: "https://platform.openai.com/api-keys",
		Notes:  "ChatGPT subscriptions do not include API access; use an API key from the OpenAI platform.",
		Models: []string{"gpt-5.2", "gpt-5.2-mini", "o4-mini"},
	},
	{
		ID: "anthropic", Label: "Anthropic", Group: GroupCloud, Kind: KindAnthropic,
		BaseURL: "https://api.anthropic.com", KeyRequired: true,
		KeyHint: "Anthropic API key", DocsURL: "https://console.anthropic.com/settings/keys",
		Notes:  "Claude Pro does not include API access; Max and Team plans grant API credits to a Console key.",
		Models: []string{"claude-opus-4-5", "claude-sonnet-4-5", "claude-haiku-4-5"},
	},
	{
		ID: "gemini", Label: "Google Gemini", Group: GroupCloud, Kind: KindGemini,
		BaseURL: defaultGeminiBaseURL, KeyRequired: true,
		KeyHint: "Google AI Studio API key", DocsURL: "https://aistudio.google.com/apikey",
		Notes:  "Uses Gemini's OpenAI-compatible endpoint.",
		Models: []string{"gemini-2.5-pro", "gemini-2.5-flash"},
	},
	{
		ID: "opencode-go", Label: "OpenCode Go", Group: GroupCloud, Kind: KindOpenAICompatible,
		BaseURL: "https://opencode.ai/inference/go", KeyRequired: true,
		KeyHint: "OpenCode API key", DocsURL: "https://opencode.ai/docs/console/go",
		Notes:  "Needs an OpenCode Go, Go Plus or Teams subscription. Models are listed by the service.",
		Models: []string{},
	},
	{
		ID: "openrouter", Label: "OpenRouter", Group: GroupCloud, Kind: KindOpenAICompatible,
		BaseURL: "https://openrouter.ai/api/v1", KeyRequired: true,
		KeyHint: "OpenRouter API key", DocsURL: "https://openrouter.ai/keys",
		Notes:  "One key for many providers; model names use the provider/model form.",
		Models: []string{},
	},
	{
		ID: "groq", Label: "Groq", Group: GroupCloud, Kind: KindOpenAICompatible,
		BaseURL: "https://api.groq.com/openai/v1", KeyRequired: true,
		KeyHint: "Groq API key", DocsURL: "https://console.groq.com/keys",
		Notes:  "Fast hosted inference for open models.",
		Models: []string{},
	},
	{
		ID: "together", Label: "Together", Group: GroupCloud, Kind: KindOpenAICompatible,
		BaseURL: "https://api.together.xyz/v1", KeyRequired: true,
		KeyHint: "Together API key", DocsURL: "https://api.together.ai/settings/api-keys",
		Notes:  "Hosted open models and embeddings.",
		Models: []string{},
	},
	{
		ID: "xai", Label: "xAI", Group: GroupCloud, Kind: KindOpenAICompatible,
		BaseURL: "https://api.x.ai/v1", KeyRequired: true,
		KeyHint: "xAI API key", DocsURL: "https://console.x.ai/",
		Notes:  "Grok models through the OpenAI-compatible API.",
		Models: []string{},
	},
	{
		ID: "ollama", Label: "Ollama", Group: GroupLocal, Kind: KindOpenAICompatible,
		BaseURL: "http://127.0.0.1:11434/v1", KeyRequired: false,
		KeyHint: "", DocsURL: "https://ollama.com/",
		Notes:  "Runs entirely on this machine. Start Ollama before testing the connection.",
		Models: []string{"llama3.2", "qwen3", "deepseek-r1"},
	},
	{
		ID: "lm-studio", Label: "LM Studio", Group: GroupLocal, Kind: KindOpenAICompatible,
		BaseURL: "http://127.0.0.1:1234/v1", KeyRequired: false,
		KeyHint: "", DocsURL: "https://lmstudio.ai/docs",
		Notes:  "Start the local server in LM Studio before testing the connection.",
		Models: []string{},
	},
	{
		ID: "vllm", Label: "vLLM / other local", Group: GroupLocal, Kind: KindOpenAICompatible,
		BaseURL: "http://127.0.0.1:8000/v1", KeyRequired: false,
		KeyHint: "", DocsURL: "https://docs.vllm.ai/",
		Notes:  "Any OpenAI-compatible local server: vLLM, llama.cpp, LocalAI, and similar.",
		Models: []string{},
	},
	{
		ID: "azure-openai", Label: "Azure OpenAI", Group: GroupOrganization, Kind: KindOpenAICompatible,
		BaseURL: "", KeyRequired: true,
		KeyHint: "Azure OpenAI API key", DocsURL: "https://learn.microsoft.com/azure/ai-services/openai/",
		Notes:  "Use an OpenAI-compatible Azure gateway endpoint and set the deployment name as the model. Native api-key paths and Microsoft Entra ID are not supported yet.",
		Models: []string{},
	},
	{
		ID: "aws-bedrock", Label: "AWS Bedrock", Group: GroupOrganization, Kind: KindOpenAICompatible,
		BaseURL: "", KeyRequired: true,
		KeyHint: "Gateway API key", DocsURL: "https://docs.aws.amazon.com/bedrock/",
		Notes:  "Use an OpenAI-compatible Bedrock gateway endpoint. AWS credential chains are not supported yet.",
		Models: []string{},
	},
	{
		ID: "google-vertex", Label: "Google Vertex AI", Group: GroupOrganization, Kind: KindOpenAICompatible,
		BaseURL: "", KeyRequired: true,
		KeyHint: "Vertex express-mode key or gateway key", DocsURL: "https://cloud.google.com/vertex-ai/docs",
		Notes:  "Use a Vertex OpenAI-compatible endpoint. Application Default Credentials are not supported yet.",
		Models: []string{},
	},
	{
		ID: "custom", Label: "Custom", Group: GroupCustom, Kind: KindOpenAICompatible,
		BaseURL: "", KeyRequired: false,
		KeyHint: "API key, if the endpoint needs one", DocsURL: "",
		Notes:  "Any OpenAI-compatible or Anthropic-compatible endpoint. Set the base URL and model yourself.",
		Models: []string{},
	},
}

// Presets returns the curated provider catalog. Callers receive a copy so the
// catalog cannot be mutated at runtime.
func Presets() []Preset {
	out := make([]Preset, len(presets))
	for i, preset := range presets {
		out[i] = preset
		out[i].Models = append([]string{}, preset.Models...)
	}
	return out
}
