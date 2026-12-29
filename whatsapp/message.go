package whatsapp

import "errors"

type Message struct {
	private      bool
	voiceID      string
	Kind         string   `json:"kind"`
	TextBody     string   `json:"text_body,omitempty"`
	TemplateName string   `json:"template_name,omitempty"`
	LanguageCode string   `json:"language_code,omitempty"`
	BodyParams   []string `json:"body_params,omitempty"`
	FamilyID     *int64   `json:"family_id,omitempty"`
	UserID       *int64   `json:"user_id,omitempty"`
}

func NewTextMessage(body string) Message {
	return Message{
		Kind:     "text",
		TextBody: body,
	}
}

func NewTemplateMessage(name, languageCode string, bodyParams ...string) Message {
	if languageCode == "" {
		languageCode = "en"
	}

	return Message{
		Kind:         "template",
		TemplateName: name,
		LanguageCode: languageCode,
		BodyParams:   bodyParams,
	}
}

func (m Message) Validate() error {
	switch m.Kind {
	case "text":
		if m.TextBody == "" {
			return errors.New("whatsapp text message body is required")
		}
	case "template":
		if m.TemplateName == "" {
			return errors.New("whatsapp template name is required")
		}
	case "audio":
		if !m.private || !mediaID.MatchString(m.voiceID) {
			return errMedia
		}
	default:
		return errors.New("unknown WhatsApp message kind")
	}

	return nil
}

func (m Message) ToPayload(to string) map[string]any {
	payload := map[string]any{
		"messaging_product": "whatsapp",
		"recipient_type":    "individual",
		"to":                to,
	}

	if m.Kind == "audio" {
		payload["type"] = "audio"
		payload["audio"] = map[string]any{"id": m.voiceID, "voice": true}
		return payload
	}
	if m.Kind == "template" {
		lang := m.LanguageCode
		if lang == "" {
			lang = "en"
		}
		tpl := map[string]any{
			"name":     m.TemplateName,
			"language": map[string]any{"code": lang},
		}
		if len(m.BodyParams) > 0 {
			params := make([]map[string]any, 0, len(m.BodyParams))
			for _, p := range m.BodyParams {
				params = append(params, map[string]any{
					"type": "text",
					"text": p,
				})
			}
			tpl["components"] = []map[string]any{
				{
					"type":       "body",
					"parameters": params,
				},
			}
		}
		payload["type"] = "template"
		payload["template"] = tpl
		return payload
	}

	payload["type"] = "text"
	payload["text"] = map[string]any{
		"preview_url": false,
		"body":        m.TextBody,
	}

	return payload
}
