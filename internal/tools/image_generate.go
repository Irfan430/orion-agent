// Package tools — image_generate (P2-8a): text-to-image behind an
// OpenAI-compatible /images/generations endpoint.
//
// The tool is config-gated OFF by default: with no
// image_generation section in config the deps are zero, the tool
// stays registered and catalogued (deferred — only its catalog
// line costs tokens per call), and every call returns a clear
// "not configured" error without any request. Image generation
// spends the operator's provider balance, so enabling it is
// explicit config naming a provider + image model (the API-tools
// OFF-without-keys rule); there is no default model to spend on
// by accident.
//
// Scope: image only. Video generation has no OpenAI-compatible
// endpoint shape in common use (async job APIs differ per
// provider), so it is a follow-up, not a silent half of this
// tool.
//
// Delivery: the image is saved to a MEDIA-sendable directory
// (default ~/Pictures/orion-generated) and the result carries the
// path plus a MEDIA: line for the model to relay. The output dir
// is refused when it sits under a MEDIA-denylisted directory
// (~/.orion, ~/.ssh, ~/.gnupg, /etc, /proc, /sys, /dev — the
// screenshot staging problem, F-A24-4: a file the bot can never
// send is a stranded image), and the refusal happens BEFORE the
// paid request. The image bytes are not returned to the model:
// the model does not need to see its own generation to send it,
// and vision input would cost tokens on every following step.
//
// Spend safety: n is fixed at 1, the prompt is length-bounded,
// args and the output dir are validated before any request, and
// an ambiguous failure (5xx, transport error, timeout) is never
// retried — the provider may have generated and charged. The one
// retry is credential rotation: a 401/403/429 rejection happens
// before generation, so trying the next pooled key (P2-4) cannot
// double-spend.
//
// The provider must return b64_json. A URL-only response is an
// error, never fetched: the URL is provider-chosen, and fetching
// arbitrary URLs from a tool result is an SSRF surface this tool
// does not need (response_format=b64_json is requested wherever
// the model family accepts it).
package tools

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/irfan/orion/internal/model"
	"github.com/irfan/orion/internal/permissions"
)

func init() {
	RegisterFactory("image_generate", func(deps ToolDeps) (Tool, error) {
		return newImageGenerateTool(deps.ImageGen), nil
	})
}

// ImageGenDeps is the resolved image endpoint the app hands the
// tool through ToolDeps (converted from config; this package does
// not import config). The zero value — no provider, base URL or
// model — means image generation is OFF. APIKeys is the named
// provider's credential pool in rotation order (empty for a
// keyless local endpoint). OutputDir empty means the default
// ~/Pictures/orion-generated.
type ImageGenDeps struct {
	Provider  string
	BaseURL   string
	Model     string
	APIKeys   []string
	OutputDir string
}

// configured reports whether the endpoint is usable. Config
// validation rejects a half-configured section at load, so in
// production this is all-or-nothing; the tool still checks, so a
// hand-built registry can never fire a request at an empty URL.
func (d ImageGenDeps) configured() bool {
	return strings.TrimSpace(d.BaseURL) != "" && strings.TrimSpace(d.Model) != ""
}

const (
	// maxImagePromptRunes bounds the prompt (the dall-e-3 limit;
	// gpt-image allows more, but a bounded prompt is a bounded
	// request and 4k runes is far past any real image prompt).
	maxImagePromptRunes = 4000
	// maxGeneratedImageBytes caps the decoded image: far above a
	// real generated PNG/JPEG, below the 50 MiB MEDIA cap.
	maxGeneratedImageBytes = 16 << 20
)

// Package vars so tests can shrink them against fake endpoints;
// production never changes them. imageGenTimeout bounds one
// generation request (image models routinely take tens of
// seconds; the agent step context remains the outer bound).
// imageGenMaxResponseBytes caps the response body (base64 inflates
// the image by 4/3, so it sits above the decoded cap).
var (
	imageGenTimeout          = 110 * time.Second
	imageGenMaxResponseBytes = int64(32 << 20)
)

// imageSizePattern is the only size shape passed through:
// "1024x1024" or "auto". Anything else is invalid_args, never a
// provider 400 the operator has to decode. Dimensions are also
// range-checked (256–4096 per side).
var imageSizePattern = regexp.MustCompile(`^([0-9]{3,4})x([0-9]{3,4})$`)

type imageGenerateTool struct {
	deps   ImageGenDeps
	client *http.Client
}

func newImageGenerateTool(deps ImageGenDeps) *imageGenerateTool {
	return &imageGenerateTool{
		deps: deps,
		// Dedicated client, no Client.Timeout: the per-call
		// deadline is a context (imageGenTimeout, read at call
		// time) so the caller's shorter deadline still wins.
		// ProxyFromEnvironment matches the provider layer (this
		// deployment reaches the internet through an egress
		// proxy).
		client: &http.Client{Transport: &http.Transport{Proxy: http.ProxyFromEnvironment}},
	}
}

func (t *imageGenerateTool) Name() string { return "image_generate" }

// RiskClass declares the tool network: the prompt leaves the
// machine and the call spends provider balance, so gated turns
// (Telegram, CLI run/chat) prompt for approval (the gate's maps
// are the authority and must agree).
func (t *imageGenerateTool) RiskClass() permissions.Class { return permissions.ClassNetwork }

func (t *imageGenerateTool) Description() string {
	return "Generate an image from a text prompt using the configured image provider and save it to disk; returns the saved file path. Send the image to the user with a MEDIA:<path> line in your reply. Requires image_generation config (provider + image model); without it the tool reports not configured. One image per call."
}

func (t *imageGenerateTool) Definition() model.ToolDefinition {
	return model.ToolDefinition{
		Name:        t.Name(),
		Description: t.Description(),
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"prompt": map[string]any{
					"type":        "string",
					"description": "Text description of the image to generate.",
				},
				"size": map[string]any{
					"type":        "string",
					"description": "Optional image size as WIDTHxHEIGHT (e.g. 1024x1024, 1536x1024) or auto. Omit for the provider default.",
				},
			},
			"required": []string{"prompt"},
		},
	}
}

// Execute validates everything that can be validated before the
// paid request (config, args, output dir), makes one generation
// request (rotating pooled keys only on a pre-generation
// auth/rate rejection), validates the returned bytes really are
// an image, saves atomically, and returns the path with a MEDIA:
// line for the model to relay.
func (t *imageGenerateTool) Execute(ctx context.Context, args json.RawMessage) (string, error) {
	if !t.deps.configured() {
		return "", &ToolError{Tool: t.Name(), Kind: "execution", Err: fmt.Errorf(
			"image generation is not configured: set image_generation.provider and image_generation.model in ~/.orion/config.json (the named provider's base URL and API key are reused) to enable it")}
	}
	var parsed struct {
		Prompt string `json:"prompt"`
		Size   string `json:"size"`
	}
	if err := json.Unmarshal(args, &parsed); err != nil {
		return "", &ToolError{Tool: t.Name(), Kind: "invalid_args", Err: fmt.Errorf("prompt must be a string: %v", err)}
	}
	prompt := strings.TrimSpace(parsed.Prompt)
	if prompt == "" {
		return "", &ToolError{Tool: t.Name(), Kind: "invalid_args", Err: fmt.Errorf("prompt must not be empty: describe the image to generate")}
	}
	if n := utf8.RuneCountInString(prompt); n > maxImagePromptRunes {
		return "", &ToolError{Tool: t.Name(), Kind: "invalid_args", Err: fmt.Errorf("prompt is %d characters, over the %d limit: shorten it", n, maxImagePromptRunes)}
	}
	size := strings.TrimSpace(parsed.Size)
	if size != "" && size != "auto" {
		m := imageSizePattern.FindStringSubmatch(size)
		if m == nil {
			return "", &ToolError{Tool: t.Name(), Kind: "invalid_args", Err: fmt.Errorf("size %q is not WIDTHxHEIGHT or auto (e.g. 1024x1024)", size)}
		}
		for _, side := range m[1:] {
			var v int
			fmt.Sscanf(side, "%d", &v)
			if v < 256 || v > 4096 {
				return "", &ToolError{Tool: t.Name(), Kind: "invalid_args", Err: fmt.Errorf("size %q has a side outside 256-4096", size)}
			}
		}
	}
	outDir, err := t.outputDir()
	if err != nil {
		return "", &ToolError{Tool: t.Name(), Kind: "execution", Err: err}
	}

	img, revised, err := t.generate(ctx, prompt, size)
	if err != nil {
		return "", &ToolError{Tool: t.Name(), Kind: "execution", Err: err}
	}
	ext, format := sniffImageFormat(img)
	if ext == "" {
		return "", &ToolError{Tool: t.Name(), Kind: "execution", Err: fmt.Errorf(
			"provider %q returned %d bytes that are not a recognised image (PNG/JPEG/WebP/GIF); nothing saved", t.deps.Provider, len(img))}
	}
	path, err := saveGeneratedImage(outDir, img, ext)
	if err != nil {
		return "", &ToolError{Tool: t.Name(), Kind: "execution", Err: err}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Generated image saved to %s (%s, %d bytes, model %s via %s). Send it to the user by putting this line in your reply:\nMEDIA:%s",
		path, format, len(img), t.deps.Model, t.deps.Provider, path)
	if revised != "" {
		if r := []rune(revised); len(r) > 500 {
			revised = string(r[:500]) + "..."
		}
		fmt.Fprintf(&b, "\nProvider revised prompt: %s", revised)
	}
	return b.String(), nil
}

// outputDir resolves and validates the save directory BEFORE any
// request (see resolveMediaOutputDir).
func (t *imageGenerateTool) outputDir() (string, error) {
	return resolveMediaOutputDir(t.deps.OutputDir, []string{"Pictures", "orion-generated"}, "image", "image_generation.output_dir")
}

// resolveMediaOutputDir resolves and validates a generated-file
// save directory BEFORE any generation work: ~ expansion,
// absolute, and not under a MEDIA-denylisted directory (checked
// on the symlink-resolved path, like MEDIA validation itself —
// a symlinked dir into ~/.orion is still ~/.orion). The dir is
// created here (0700, like screenshot staging) so a permission
// failure surfaces before spending/exec'ing, not after. Shared
// by image_generate (P2-8a) and text_to_speech (P2-8b): noun
// names the file kind in errors ("image"/"audio"), field is
// the config key that overrides the dir, and defaultParts is
// the home-relative default (~/Pictures/orion-generated,
// ~/Music/orion-generated).
func resolveMediaOutputDir(configured string, defaultParts []string, noun, field string) (string, error) {
	dir := strings.TrimSpace(configured)
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return "", fmt.Errorf("cannot determine home directory for the default %s output dir (set %s)", noun, field)
		}
		dir = filepath.Join(append([]string{home}, defaultParts...)...)
	} else if dir == "~" || strings.HasPrefix(dir, "~/") {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return "", fmt.Errorf("cannot expand ~ in %s output dir %q", noun, dir)
		}
		dir = filepath.Join(home, strings.TrimPrefix(dir, "~/"))
		if configured == "~" {
			dir = home
		}
	}
	if !filepath.IsAbs(dir) {
		return "", fmt.Errorf("%s output dir %q must be an absolute or ~-prefixed path", noun, configured)
	}
	dir = filepath.Clean(dir)
	resolved, err := resolveSymlinks(dir)
	if err != nil {
		return "", fmt.Errorf("%s output dir: %w", noun, err)
	}
	denied := append(sensitivePaths(), "/etc", "/proc", "/sys", "/dev")
	for _, d := range denied {
		if within(resolved, d) {
			return "", fmt.Errorf("%s output dir %s is under %s, which MEDIA cannot send from in default access mode (that path is never sendable there): set %s outside it", noun, dir, d, field)
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create %s output dir %s: %w", noun, dir, err)
	}
	return dir, nil
}

// generate makes the generation request, rotating the credential
// pool only on a pre-generation rejection (401/403/429 — the same
// statuses the chat credential pool rotates on). Every other
// failure returns at once: retrying an ambiguous failure could
// generate (and charge) twice.
func (t *imageGenerateTool) generate(ctx context.Context, prompt, size string) (img []byte, revised string, err error) {
	keys := t.deps.APIKeys
	if len(keys) == 0 {
		keys = []string{""} // keyless local endpoint: one attempt, no auth header
	}
	for i, key := range keys {
		img, revised, status, err := t.generateOnce(ctx, prompt, size, key)
		if err == nil {
			return img, revised, nil
		}
		rotating := status == http.StatusUnauthorized || status == http.StatusForbidden || status == http.StatusTooManyRequests
		if !rotating || i == len(keys)-1 {
			return nil, "", err
		}
	}
	return nil, "", fmt.Errorf("image generation failed") // unreachable: the loop returns on the last key
}

// generateOnce is one POST /images/generations attempt. status is
// the HTTP status (0 for a transport failure) so the caller can
// decide on key rotation.
func (t *imageGenerateTool) generateOnce(ctx context.Context, prompt, size, key string) ([]byte, string, int, error) {
	reqBody := map[string]any{
		"model":  t.deps.Model,
		"prompt": prompt,
		"n":      1,
	}
	if size != "" {
		reqBody["size"] = size
	}
	// gpt-image-* always returns b64_json and rejects the
	// response_format parameter; every other OpenAI-compatible
	// family accepts it and needs it to avoid a URL-only reply.
	if !strings.HasPrefix(strings.ToLower(t.deps.Model), "gpt-image") {
		reqBody["response_format"] = "b64_json"
	}
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return nil, "", 0, err
	}
	url := strings.TrimRight(t.deps.BaseURL, "/") + "/images/generations"
	ctx, cancel := context.WithTimeout(ctx, imageGenTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return nil, "", 0, fmt.Errorf("build image request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	resp, err := t.client.Do(req)
	if err != nil {
		return nil, "", 0, fmt.Errorf("image request to %s failed: %w", t.deps.Provider, err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, imageGenMaxResponseBytes+1))
	if err != nil {
		return nil, "", resp.StatusCode, fmt.Errorf("read image response from %s: %w", t.deps.Provider, err)
	}
	if int64(len(body)) > imageGenMaxResponseBytes {
		return nil, "", resp.StatusCode, fmt.Errorf("image response from %s is too large (over %d bytes); nothing saved", t.deps.Provider, imageGenMaxResponseBytes)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", resp.StatusCode, t.providerError(resp.StatusCode, body)
	}
	var decoded struct {
		Data []struct {
			B64JSON       string `json:"b64_json"`
			URL           string `json:"url"`
			RevisedPrompt string `json:"revised_prompt"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return nil, "", resp.StatusCode, fmt.Errorf("malformed image response from %s (not the OpenAI images shape): %v", t.deps.Provider, err)
	}
	if len(decoded.Data) == 0 {
		return nil, "", resp.StatusCode, fmt.Errorf("provider %q returned no image (empty data array)", t.deps.Provider)
	}
	first := decoded.Data[0]
	if first.B64JSON == "" {
		if first.URL != "" {
			return nil, "", resp.StatusCode, fmt.Errorf("provider %q returned an image URL instead of b64_json data; URLs are not fetched (configure a model/endpoint that returns b64_json)", t.deps.Provider)
		}
		return nil, "", resp.StatusCode, fmt.Errorf("provider %q returned no image data (empty b64_json)", t.deps.Provider)
	}
	img, err := base64.StdEncoding.DecodeString(first.B64JSON)
	if err != nil {
		return nil, "", resp.StatusCode, fmt.Errorf("provider %q returned invalid base64 image data: %v", t.deps.Provider, err)
	}
	if len(img) > maxGeneratedImageBytes {
		return nil, "", resp.StatusCode, fmt.Errorf("generated image is too large (%d bytes, cap %d); nothing saved", len(img), maxGeneratedImageBytes)
	}
	return img, first.RevisedPrompt, resp.StatusCode, nil
}

// providerError maps a non-2xx images response to a clean,
// classified error. Classification reuses the model layer's
// failover classifier (401/403 auth, 402 billing, 429 rate-limit,
// 404 model-not-found, 5xx transient) so the wording matches what
// chat failures already teach the model; a content-policy refusal
// is surfaced as a refusal, not a generic 400. The provider's own
// message is included, capped — the registry redacts secrets from
// tool errors before the model sees them.
func (t *imageGenerateTool) providerError(status int, body []byte) error {
	var shape struct {
		Error struct {
			Message string `json:"message"`
			Code    string `json:"code"`
			Type    string `json:"type"`
		} `json:"error"`
	}
	_ = json.Unmarshal(body, &shape)
	msg := strings.TrimSpace(shape.Error.Message)
	if len(msg) > 300 {
		msg = msg[:300] + "..."
	}
	code := strings.ToLower(shape.Error.Code + " " + shape.Error.Type)
	if strings.Contains(code, "content_policy") || strings.Contains(code, "moderation") || strings.Contains(code, "safety") {
		return fmt.Errorf("image provider %q refused the prompt under its content policy (status %d): %s", t.deps.Provider, status, msg)
	}
	class := model.ClassifyProviderError(&model.APIError{Provider: t.deps.Provider, Status: status, Body: msg})
	var what string
	switch class {
	case model.FailoverAuth:
		what = "auth rejected (check the provider API key)"
	case model.FailoverBilling:
		what = "billing/quota exhausted (the provider balance cannot pay for generation)"
	case model.FailoverRateLimit:
		what = "rate limited (wait and retry)"
	case model.FailoverModelNotFound:
		what = "model or endpoint not found (check image_generation.model and the provider base URL)"
	case model.FailoverTransient:
		what = "provider error (transient; not retried, a retry could double-spend)"
	default:
		what = "request rejected"
	}
	if msg == "" {
		return fmt.Errorf("image generation via %q failed: %s (status %d)", t.deps.Provider, what, status)
	}
	return fmt.Errorf("image generation via %q failed: %s (status %d): %s", t.deps.Provider, what, status, msg)
}

// sniffImageFormat identifies the image by magic bytes — the
// extension and MEDIA routing come from what the bytes ARE, never
// from what the provider claimed. "" means not a recognised image
// (an HTML error page with a 200, an SVG, truncated data).
func sniffImageFormat(img []byte) (ext, format string) {
	switch {
	case len(img) >= 8 && bytes.Equal(img[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}):
		return ".png", "PNG"
	case len(img) >= 3 && img[0] == 0xff && img[1] == 0xd8 && img[2] == 0xff:
		return ".jpg", "JPEG"
	case len(img) >= 6 && (string(img[:6]) == "GIF87a" || string(img[:6]) == "GIF89a"):
		return ".gif", "GIF"
	case len(img) >= 12 && string(img[:4]) == "RIFF" && string(img[8:12]) == "WEBP":
		return ".webp", "WebP"
	default:
		return "", ""
	}
}

// saveGeneratedImage writes img into dir atomically (temp file in
// the same dir + rename, 0600): a crash mid-write never leaves a
// truncated image at the final path, and the name is space-free
// so it survives as a MEDIA: path token.
func saveGeneratedImage(dir string, img []byte, ext string) (string, error) {
	var suffix [4]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return "", fmt.Errorf("name generated image: %w", err)
	}
	name := fmt.Sprintf("image-%s-%s%s", time.Now().Format("20060102-150405"), hex.EncodeToString(suffix[:]), ext)
	path := filepath.Join(dir, name)
	tmp, err := os.CreateTemp(dir, ".image-*")
	if err != nil {
		return "", fmt.Errorf("save generated image in %s: %w", dir, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // no-op after a successful rename
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return "", fmt.Errorf("save generated image: %w", err)
	}
	if _, err := tmp.Write(img); err != nil {
		tmp.Close()
		return "", fmt.Errorf("save generated image: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("save generated image: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return "", fmt.Errorf("save generated image to %s: %w", path, err)
	}
	return path, nil
}
