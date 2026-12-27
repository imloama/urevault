package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/imloama/urevault/internal/models"
)

type desensitizedItem struct {
	ID          string   `json:"id"`
	Category    string   `json:"category"`
	Name        string   `json:"name"`
	LogicalPath string   `json:"logicalPath"`
	TotalMB     float64  `json:"totalMB"`
	CleanMB     float64  `json:"cleanMB"`
	CacheMB     float64  `json:"cacheMB"`
	FileCount   int      `json:"fileCount"`
	TopChildren []string `json:"topChildren,omitempty"`
}

var (
	emailRe = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	tokenRe = regexp.MustCompile(`(?i)(sk-[a-z0-9]{12,}|ghp_[a-z0-9]{12,}|akia[0-9a-z]{12,}|[0-9a-f]{32,})`)
	fenceRe = regexp.MustCompile("(?s)```(?:json)?\\s*(\\[.*?\\])\\s*```")
)

func redactChildName(name string) string {
	s := emailRe.ReplaceAllString(name, "<email>")
	s = tokenRe.ReplaceAllString(s, "<redacted>")
	if len(s) > 60 {
		s = s[:60] + "..."
	}
	return s
}

func BuildDesensitizedPayload(items []models.BackupItem) []desensitizedItem {
	out := make([]desensitizedItem, 0, len(items))
	for _, it := range items {
		d := desensitizedItem{
			ID:          it.ID,
			Category:    string(it.Category),
			Name:        redactChildName(it.Name),
			LogicalPath: it.LogicalPath,
			TotalMB:     roundMB(it.TotalBytes),
			CleanMB:     roundMB(it.CleanBytes),
			CacheMB:     roundMB(it.CacheBytes),
			FileCount:   it.FileCount,
		}
		if it.IsDir && !it.IsVirtual && it.SourcePath != "" {
			if entries, err := os.ReadDir(it.SourcePath); err == nil {
				for _, e := range entries {
					d.TopChildren = append(d.TopChildren, redactChildName(e.Name()))
					if len(d.TopChildren) >= 8 {
						break
					}
				}
			}
		}
		out = append(out, d)
	}
	return out
}

func roundMB(b int64) float64 {
	return float64(int64(float64(b)/(1024*1024)*10+0.5)) / 10
}

const systemPromptZH = `你是 Windows 重装系统备份顾问。用户即将格式化 C 盘并重装系统，请根据提供的脱敏目录元数据（不包含任何文件内容或个人用户名），逐项评估：
1. software_name: 推测所属软件或用途（简短中文）
2. recommend: 必须是 "must"、"recommended"、"optional"、"cache_skip" 之一
3. encrypt_suggested: boolean（是否可能含密钥/Token/登录凭据/连接密码，建议启用主密码加密）
4. rationale: 一句话中文理由（说明不备份会有什么后果，或为什么可跳过，不超过 50 字）

严格只返回 JSON 数组（不要 markdown 解释文字），元素格式：
[{"id":"...","software_name":"...","recommend":"recommended","encrypt_suggested":false,"rationale":"..."}]`

const systemPromptEN = `You are a Windows reinstall backup advisor. The user is about to format drive C: and reinstall Windows. Based on the desensitized directory metadata below (no file contents or real username), evaluate each item:
1. software_name: probable software or purpose (concise English)
2. recommend: must be one of "must", "recommended", "optional", "cache_skip"
3. encrypt_suggested: boolean (true if it may contain keys, tokens, credentials, or passwords)
4. rationale: one concise sentence explaining the impact of skipping or why it is safe to skip (max 25 words)

Return ONLY a JSON array (no markdown explanation):
[{"id":"...","software_name":"...","recommend":"recommended","encrypt_suggested":false,"rationale":"..."}]`

const chatSystemPromptZH = `你是 ReVault 的 Windows 重装系统备份顾问。以下是用户本机待评估目录的脱敏元数据（不含任何文件内容或个人用户名）。请用简洁、准确的中文回答用户的追问。
如果且仅如果用户明确要求更新、修改或重新生成某些项的备份建议时，请在回复末尾附带一个 ` + "```json" + ` 代码块，包含需要更新项的 JSON 数组，格式为：
[{"id":"...","software_name":"...","recommend":"must|recommended|optional|cache_skip","encrypt_suggested":false,"rationale":"..."}]`

const chatSystemPromptEN = `You are ReVault's Windows reinstall backup advisor. Below is the desensitized metadata of the user's scanned directories (no file contents or real username). Answer follow-up questions clearly and concisely in English.
If and only if the user explicitly asks to update, change, or regenerate backup recommendations, append a ` + "```json" + ` code block at the end containing a JSON array of the updated items:
[{"id":"...","software_name":"...","recommend":"must|recommended|optional|cache_skip","encrypt_suggested":false,"rationale":"..."}]`

func auditPromptForLang(lang string) string {
	if lang == "en" {
		return systemPromptEN
	}
	return systemPromptZH
}

func chatPromptForLang(lang string) string {
	if lang == "en" {
		return chatSystemPromptEN
	}
	return chatSystemPromptZH
}

func BuildOfflinePrompt(items []models.BackupItem, lang string) string {
	payload := BuildDesensitizedPayload(items)
	b, _ := json.MarshalIndent(payload, "", "  ")
	if lang == "en" {
		return systemPromptEN + "\n\nDesensitized directory list:\n```json\n" + string(b) + "\n```\n"
	}
	return systemPromptZH + "\n\n待分析的脱敏目录清单如下：\n```json\n" + string(b) + "\n```\n"
}

func ParseAIResponseJSON(raw string) ([]models.AIAnalysisItem, error) {
	cleaned := strings.TrimSpace(raw)
	if idx := strings.Index(cleaned, "["); idx >= 0 {
		if end := strings.LastIndex(cleaned, "]"); end > idx {
			cleaned = cleaned[idx : end+1]
		}
	}
	var rawList []struct {
		ID               string `json:"id"`
		SoftwareName     string `json:"software_name"`
		Recommend        string `json:"recommend"`
		EncryptSuggested bool   `json:"encrypt_suggested"`
		Rationale        string `json:"rationale"`
	}
	if err := json.Unmarshal([]byte(cleaned), &rawList); err != nil {
		return nil, fmt.Errorf("无法解析 AI 返回的 JSON 数组: %w", err)
	}
	if len(rawList) == 0 {
		return nil, errors.New("AI 返回结果为空")
	}

	out := make([]models.AIAnalysisItem, 0, len(rawList))
	for _, r := range rawList {
		if r.ID == "" {
			continue
		}
		out = append(out, models.AIAnalysisItem{
			ID:               r.ID,
			SoftwareName:     r.SoftwareName,
			Recommend:        normalizeRecommend(r.Recommend),
			EncryptSuggested: r.EncryptSuggested,
			Rationale:        r.Rationale,
		})
	}
	return out, nil
}

// extractOptionalRecommendations pulls a fenced JSON array from a mixed natural-language reply.
func extractOptionalRecommendations(reply string) (cleanReply string, recs []models.AIAnalysisItem) {
	matches := fenceRe.FindAllStringSubmatch(reply, -1)
	if len(matches) == 0 {
		return strings.TrimSpace(reply), nil
	}
	lastJSON := matches[len(matches)-1][1]
	parsed, err := ParseAIResponseJSON(lastJSON)
	if err != nil || len(parsed) == 0 {
		return strings.TrimSpace(reply), nil
	}
	stripped := strings.TrimSpace(fenceRe.ReplaceAllString(reply, ""))
	return stripped, parsed
}

func normalizeRecommend(s string) models.RecommendLevel {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "must":
		return models.RecommendMust
	case "recommended":
		return models.RecommendRecommended
	case "cache_skip", "skip", "cache":
		return models.RecommendCacheSkip
	default:
		return models.RecommendOptional
	}
}

func resolveEndpoint(baseURL string) (string, error) {
	u := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if u == "" {
		return "", errors.New("请先填写 API Base URL / Please configure API Base URL")
	}
	if strings.HasSuffix(u, "/chat/completions") {
		return u, nil
	}
	if strings.HasSuffix(u, "/v1") || strings.HasSuffix(u, "/openai") {
		return u + "/chat/completions", nil
	}
	return u + "/v1/chat/completions", nil
}

func callChatCompletions(cfg models.AIConfig, messages []map[string]string) (string, error) {
	endpoint, err := resolveEndpoint(cfg.BaseURL)
	if err != nil {
		return "", err
	}
	model := strings.TrimSpace(cfg.Model)
	if model == "" {
		return "", errors.New("请先填写模型名称 / Please specify a model name")
	}

	reqBody := map[string]any{
		"model":       model,
		"temperature": 0.2,
		"messages":    messages,
	}
	bodyBytes, _ := json.Marshal(reqBody)

	client := &http.Client{Timeout: 60 * time.Second}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(bodyBytes))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if key := strings.TrimSpace(cfg.APIKey); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("请求 AI 接口失败: %w", err)
	}
	respData, _ := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	_ = resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("AI 接口返回 HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(respData)))
	}

	var chatResp struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(respData, &chatResp); err != nil {
		return "", fmt.Errorf("解析 AI 响应失败: %w", err)
	}
	if len(chatResp.Choices) == 0 {
		return "", errors.New("AI 响应缺少 choices 内容")
	}
	return chatResp.Choices[0].Message.Content, nil
}

func AnalyzeWithLLM(cfg models.AIConfig, items []models.BackupItem, lang string) ([]models.AIAnalysisItem, error) {
	const batchSize = 40
	var allResults []models.AIAnalysisItem
	sys := auditPromptForLang(lang)

	for start := 0; start < len(items); start += batchSize {
		end := start + batchSize
		if end > len(items) {
			end = len(items)
		}
		payload := BuildDesensitizedPayload(items[start:end])
		payloadJSON, _ := json.Marshal(payload)
		userMsg := "请分析以下脱敏目录并只返回 JSON 数组：\n" + string(payloadJSON)
		if lang == "en" {
			userMsg = "Analyze the following desensitized directories and return ONLY a JSON array:\n" + string(payloadJSON)
		}
		content, err := callChatCompletions(cfg, []map[string]string{
			{"role": "system", "content": sys},
			{"role": "user", "content": userMsg},
		})
		if err != nil {
			return nil, err
		}
		parsed, err := ParseAIResponseJSON(content)
		if err != nil {
			return nil, err
		}
		allResults = append(allResults, parsed...)
	}
	return allResults, nil
}

func summarizeAudit(recs []models.AIAnalysisItem, lang string) string {
	var must, rec, opt, skip, enc int
	for _, r := range recs {
		switch r.Recommend {
		case models.RecommendMust:
			must++
		case models.RecommendRecommended:
			rec++
		case models.RecommendCacheSkip:
			skip++
		default:
			opt++
		}
		if r.EncryptSuggested {
			enc++
		}
	}
	if lang == "en" {
		return fmt.Sprintf("Audit completed for %d items: %d must, %d recommended, %d optional, %d cache/skip (%d suggested for encryption). You can apply the recommendations below or ask follow-up questions.", len(recs), must, rec, opt, skip, enc)
	}
	return fmt.Sprintf("已完成 %d 项脱敏目录分析：必选 %d 项、推荐 %d 项、按需 %d 项、缓存可跳过 %d 项（建议加密 %d 项）。你可以直接点击应用推荐方案，或在下方继续追问。", len(recs), must, rec, opt, skip, enc)
}

func ChatWithLLM(req models.AIChatRequest) (*models.AIChatResponse, error) {
	lang := req.Language
	if lang != "en" {
		lang = "zh"
	}
	if req.IsInitial {
		recs, err := AnalyzeWithLLM(req.Config, req.Items, lang)
		if err != nil {
			return nil, err
		}
		return &models.AIChatResponse{
			Reply:           summarizeAudit(recs, lang),
			Recommendations: recs,
		}, nil
	}

	userMsg := strings.TrimSpace(req.UserMessage)
	if userMsg == "" {
		return nil, errors.New("消息内容不能为空 / Message cannot be empty")
	}

	payload := BuildDesensitizedPayload(req.Items)
	payloadJSON, _ := json.Marshal(payload)

	messages := []map[string]string{
		{"role": "system", "content": chatPromptForLang(lang) + "\n\nDirectory metadata JSON:\n" + string(payloadJSON)},
	}
	// Limit prior history to last 16 turns to keep context compact.
	startIdx := 0
	if len(req.History) > 16 {
		startIdx = len(req.History) - 16
	}
	for _, m := range req.History[startIdx:] {
		if m.Role != "user" && m.Role != "assistant" {
			continue
		}
		text := m.Content
		if len(m.Recommendations) > 0 && len(text) < 4000 {
			if rb, err := json.Marshal(m.Recommendations); err == nil {
				text += "\n[Recommendations JSON: " + string(rb) + "]"
			}
		}
		messages = append(messages, map[string]string{"role": m.Role, "content": text})
	}
	messages = append(messages, map[string]string{"role": "user", "content": userMsg})

	rawReply, err := callChatCompletions(req.Config, messages)
	if err != nil {
		return nil, err
	}
	cleanReply, recs := extractOptionalRecommendations(rawReply)
	if cleanReply == "" && len(recs) > 0 {
		cleanReply = summarizeAudit(recs, lang)
	}
	return &models.AIChatResponse{
		Reply:           cleanReply,
		Recommendations: recs,
	}, nil
}
