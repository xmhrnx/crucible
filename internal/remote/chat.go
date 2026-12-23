package remote

import (
	"context"
	"errors"
	"strings"

	"crucible/internal/manifest"
)

// Chat uses the OpenAI-compatible API exposed by local inference servers
// (Ollama, llama.cpp, LM Studio) and hosted text providers.
const Chat = "chat"

func (c *Client) chatModels(ctx context.Context) error {
	ids := strings.Split(c.cfg.Models, ",")
	if strings.TrimSpace(c.cfg.Models) == "" {
		var reply struct{ Data []struct{ ID string } }
		if err := c.json(ctx, "/models", nil, &reply); err != nil {
			return err
		}
		for _, item := range reply.Data {
			ids = append(ids, item.ID)
		}
	} else if err := c.checkHTTPS(ctx); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		c.addModel(id, "", &manifest.Manifest{Name: id, Architecture: "Prompt enhancement", Inputs: []manifest.Input{
			promptInput(),
			{ID: "instructions", Type: manifest.TypeText, Multiline: true, Label: "Instructions (optional)", Placeholder: "Keep the style, add camera movement…"},
		}}, nil)
	}
	if len(c.Models) == 0 {
		return errors.New("no text models found. Load a model or enter a chat model ID")
	}
	return nil
}

const enhancePrompt = "Rewrite the user's image or video prompt into a clear, vivid generation prompt in the original language. Preserve the intent, subjects, constraints, quoted text, and numbered references. Add useful visual detail without inventing unrelated content. Return only the revised prompt."

func (m *Model) Enhance(ctx context.Context, prompt, instructions string) (string, error) {
	if m.client.cfg.Provider != Chat {
		return "", errors.New("choose a text model")
	}
	if strings.TrimSpace(prompt) == "" {
		return "", errors.New("enter a prompt to enhance")
	}
	system := enhancePrompt
	if s := strings.TrimSpace(instructions); s != "" {
		system += "\n" + s
	}
	req := map[string]any{"model": m.id, "stream": false, "messages": []map[string]string{
		{"role": "system", "content": system}, {"role": "user", "content": prompt},
	}}
	var reply struct {
		Choices []struct{ Message struct{ Content string } }
	}
	if err := m.client.json(ctx, "/chat/completions", req, &reply); err != nil {
		return "", err
	}
	if len(reply.Choices) > 0 {
		text := strings.TrimSpace(reply.Choices[0].Message.Content)
		if strings.HasPrefix(text, "<think>") {
			_, text, _ = strings.Cut(text, "</think>")
			text = strings.TrimSpace(text)
		}
		if text != "" {
			return text, nil
		}
	}
	return "", errors.New("the text model returned an empty prompt")
}
