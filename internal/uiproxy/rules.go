package uiproxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/DavidCarliez/cover/internal/redact"
	"github.com/DavidCarliez/cover/internal/redact/detectors"
)

type Rule struct {
	Value      string `json:"value"`
	Regex      bool   `json:"regex"`
	IgnoreCase bool   `json:"ignoreCase"`
}

func compile(rules []Rule) (*detectors.RegexDetector, error) {
	patterns := make([]detectors.CustomPattern, 0, len(rules))
	for i, rule := range rules {
		p := rule.Value
		if !rule.Regex {
			p = regexp.QuoteMeta(p)
		}
		if rule.IgnoreCase {
			p = "(?i)" + p
		}
		re, err := regexp.Compile(p)
		if err != nil || re.MatchString("") {
			return nil, fmt.Errorf("规则 %d 无效或可匹配空文本", i+1)
		}
		patterns = append(patterns, detectors.CustomPattern{Name: fmt.Sprintf("custom_%d", i+1), Pattern: p})
	}
	d, err := detectors.NewRegexDetector(detectors.BuiltinCategories(), patterns)
	if err != nil {
		return nil, errors.New("无法编译脱敏规则")
	}
	return d, nil
}

// Share only the compiled detector. Original values and reverse mappings
// are scoped to one request, including its entire streaming response.
func newRedactor(d *detectors.RegexDetector) *redact.Redactor {
	return redact.New(redact.NewStore(), 0, redact.RedactorOptions{}, d)
}

func Test(rules []Rule, text string) (string, error) {
	d, err := compile(rules)
	if err != nil {
		return "", err
	}
	body, err := json.Marshal(text)
	if err != nil {
		return "", err
	}
	result, err := newRedactor(d).Transform(body, "preview", false, "allow")
	var out string
	if err != nil || result.Blocked || json.Unmarshal(result.Body, &out) != nil {
		return "", errors.New("无法安全检查文本")
	}
	return out, nil
}

// In addition to Cover’s image policy, reject opaque attachments in the
// supported APIs. Ordinary tool arguments and text still go through Transform.
func hasMedia(v any) bool {
	switch x := v.(type) {
	case []any:
		for _, item := range x {
			if hasMedia(item) {
				return true
			}
		}
	case map[string]any:
		for key, item := range x {
			switch strings.ToLower(key) {
			case "type":
				typ, _ := item.(string)
				switch strings.ToLower(typ) {
				case "image", "input_image", "image_url", "audio", "input_audio", "video", "input_video", "video_url", "file", "input_file", "document", "base64":
					return true
				}
			case "file_id", "file_data", "file_url", "input_audio", "video_url", "image_url", "attachments", "b64_json":
				return true
			}
			if hasMedia(item) {
				return true
			}
		}
	case string:
		s := strings.TrimSpace(x)
		return len(s) >= 5 && strings.EqualFold(s[:5], "data:") && strings.Contains(s, ",")
	}
	return false
}
