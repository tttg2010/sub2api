package service

import (
	"fmt"

	"github.com/Wei-Shaw/sub2api/internal/pkg/claude"
	"github.com/tidwall/gjson"
	"github.com/tidwall/sjson"
)

// adaptClaude56Sampling omits legacy sampling controls that Claude 5.6 and
// Opus 5.5 no longer accept. Only the resolved model determines compatibility;
// nested tool inputs and signed conversation history are left byte-for-byte intact.
// DeleteBytes allocates new storage, preserving the body borrowed by other attempts.
func adaptClaude56Sampling(body []byte, model string) ([]byte, error) {
	fields := []string{"temperature", "top_k"}
	if claude.Claude56ModelID(model) != "" {
		fields = append(fields, "top_p")
	} else if !claude.IsOpus55(model) {
		return body, nil
	}
	for _, field := range fields {
		// Remove repeated top-level keys too, rather than letting an upstream
		// parser find a second value after the first one has been deleted.
		for duplicates := 0; gjson.GetBytes(body, field).Exists(); duplicates++ {
			if duplicates >= 8 {
				return nil, fmt.Errorf("too many duplicate sampling fields: %s", field)
			}
			next, err := sjson.DeleteBytes(body, field)
			if err != nil || len(next) >= len(body) {
				return nil, fmt.Errorf("could not adapt Claude sampling field %s", field)
			}
			body = next
		}
	}
	return body, nil
}

func prepareClaudeRequest(body []byte, model string) ([]byte, error) {
	body, err := adaptClaude56Sampling(body, model)
	if err != nil {
		return nil, err
	}
	// Reuse the existing enabled -> adaptive mapping before validation. Do
	// not reinterpret disabled thinking or forced tools for models that cannot
	// implement those semantics.
	if gjson.GetBytes(body, "thinking.type").String() == "enabled" {
		body = adaptThinkingToClaude55(body, model)
	}
	if err := validateClaude55Request(body, model); err != nil {
		return nil, err
	}
	return body, nil
}

func prepareClaudeParsedRequest(parsed *ParsedRequest, model string) error {
	body, err := prepareClaudeRequest(parsed.Body.Bytes(), model)
	if err != nil {
		return err
	}
	if len(body) != parsed.Body.Len() || (len(body) > 0 && &body[0] != &parsed.Body.Bytes()[0]) {
		return parsed.ReplaceBody(body)
	}
	return nil
}
