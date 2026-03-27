package ui

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"codechat/internal/config"
	"codechat/internal/history"
	"codechat/internal/ollama"
	"codechat/internal/prompt"
)

// REPL provides an interactive read-eval-print loop for chat dialog.
type REPL struct {
	client         *ollama.Client
	store          *history.Store
	cfg            *config.AppConfig
	profile        *config.ModelProfile
	currentSession string
	systemPrompt   string
	scanner        *bufio.Scanner
}

// NewREPL creates a new REPL with active profile, system prompt, and a fresh session.
func NewREPL(client *ollama.Client, store *history.Store, cfg *config.AppConfig) (*REPL, error) {
	profile, err := config.ActiveProfile(cfg)
	if err != nil {
		return nil, fmt.Errorf("get active profile: %w", err)
	}

	var systemPrompt string
	if profile.SystemPromptTemplate != "" {
		systemPrompt, err = prompt.BuildSystemPrompt(profile.SystemPromptTemplate, "")
		if err != nil {
			return nil, fmt.Errorf("build system prompt: %w", err)
		}
	}

	sessionID := store.NewSession()

	return &REPL{
		client:         client,
		store:          store,
		cfg:            cfg,
		profile:        profile,
		currentSession: sessionID,
		systemPrompt:   systemPrompt,
		scanner:        bufio.NewScanner(os.Stdin),
	}, nil
}

// SetSession overrides the current session ID (e.g. to continue a previous session).
func (r *REPL) SetSession(sessionID string) {
	r.currentSession = sessionID
}

// Run starts the main REPL loop. It blocks until the user exits or the context is cancelled.
func (r *REPL) Run(ctx context.Context) error {
	fmt.Printf("codechat — model: %s | session: %s\n", r.profile.ModelName, r.currentSession)
	fmt.Println("Type /help for commands")
	fmt.Println()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		fmt.Print("you> ")
		if !r.scanner.Scan() {
			// EOF or scanner error
			fmt.Println()
			return r.scanner.Err()
		}

		input := strings.TrimSpace(r.scanner.Text())
		if input == "" {
			continue
		}

		shouldExit, err := r.handleInput(ctx, input)
		if err != nil {
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
		}
		if shouldExit {
			return nil
		}
	}
}

// handleInput processes a single line of user input.
// It returns true if the REPL should exit.
func (r *REPL) handleInput(ctx context.Context, input string) (bool, error) {
	if strings.HasPrefix(input, "/") {
		return r.handleCommand(ctx, input)
	}
	return false, r.sendMessage(ctx, input)
}

func (r *REPL) handleCommand(_ context.Context, input string) (bool, error) {
	parts := strings.SplitN(input, " ", 2)
	cmd := parts[0]
	arg := ""
	if len(parts) > 1 {
		arg = strings.TrimSpace(parts[1])
	}

	switch cmd {
	case "/exit", "/quit":
		fmt.Println("Goodbye!")
		return true, nil

	case "/new", "/clear":
		r.currentSession = r.store.NewSession()
		fmt.Printf("New session: %s\n", r.currentSession)

	case "/history":
		sessions, err := r.store.ListSessions()
		if err != nil {
			return false, fmt.Errorf("list sessions: %w", err)
		}
		if len(sessions) == 0 {
			fmt.Println("No sessions found.")
			return false, nil
		}
		fmt.Printf("%-30s  %8s  %s\n", "ID", "Messages", "Last Activity")
		fmt.Println(strings.Repeat("-", 70))
		for _, s := range sessions {
			lastAct := s.LastActivity.Format(time.DateTime)
			fmt.Printf("%-30s  %8d  %s\n", s.ID, s.MessageCount, lastAct)
		}

	case "/load":
		if arg == "" {
			return false, fmt.Errorf("usage: /load <session-id>")
		}
		if !r.store.SessionExists(arg) {
			return false, fmt.Errorf("session %q not found", arg)
		}
		msgs, err := r.store.Load(arg)
		if err != nil {
			return false, fmt.Errorf("load session: %w", err)
		}
		r.currentSession = arg
		fmt.Printf("Loaded session %s (%d messages)\n", arg, len(msgs))

	case "/context":
		if !r.store.SessionExists(r.currentSession) {
			fmt.Printf("Session: %s | Messages: 0 | Estimated tokens: 0\n", r.currentSession)
			return false, nil
		}
		msgs, err := r.store.Load(r.currentSession)
		if err != nil {
			return false, fmt.Errorf("load session: %w", err)
		}
		totalTokens := 0
		for _, m := range msgs {
			totalTokens += m.TokenEstimate
		}
		fmt.Printf("Session: %s | Messages: %d | Estimated tokens: %d\n",
			r.currentSession, len(msgs), totalTokens)

	case "/profile":
		if arg == "" {
			return false, fmt.Errorf("usage: /profile <name>")
		}
		p, err := config.GetProfile(r.cfg, arg)
		if err != nil {
			return false, err
		}
		r.profile = p
		sp, err := prompt.BuildSystemPrompt(p.SystemPromptTemplate, "")
		if err != nil {
			return false, fmt.Errorf("build system prompt: %w", err)
		}
		r.systemPrompt = sp
		fmt.Printf("Switched to profile %q (model: %s)\n", p.Name, p.ModelName)

	case "/profiles":
		fmt.Printf("%-15s  %-20s  %s\n", "Name", "Model", "Template")
		fmt.Println(strings.Repeat("-", 55))
		for name, p := range r.cfg.Profiles {
			marker := ""
			if name == r.cfg.DefaultProfile {
				marker = " *"
			}
			fmt.Printf("%-15s  %-20s  %s%s\n", name, p.ModelName, p.SystemPromptTemplate, marker)
		}

	case "/system":
		if arg == "" {
			return false, fmt.Errorf("usage: /system <text>")
		}
		r.systemPrompt = arg
		fmt.Println("System prompt updated.")

	case "/help":
		fmt.Println("Commands:")
		fmt.Println("  /new           Create a new session")
		fmt.Println("  /history       List saved sessions")
		fmt.Println("  /load <id>     Load a previous session")
		fmt.Println("  /context       Show current session info")
		fmt.Println("  /profile <n>   Switch model profile")
		fmt.Println("  /profiles      List available profiles")
		fmt.Println("  /system <text> Override system prompt")
		fmt.Println("  /clear         Clear and start new session")
		fmt.Println("  /help          Show this help")
		fmt.Println("  /exit, /quit   Exit codechat")

	default:
		return false, fmt.Errorf("unknown command: %s (type /help for commands)", cmd)
	}

	return false, nil
}

// sendMessage sends the user's input to the LLM via streaming and persists the exchange.
func (r *REPL) sendMessage(ctx context.Context, userInput string) error {
	// Load existing history if the session has messages.
	var histMsgs []history.Message
	if r.store.SessionExists(r.currentSession) {
		var err error
		histMsgs, err = r.store.Load(r.currentSession)
		if err != nil {
			return fmt.Errorf("load history: %w", err)
		}
	}

	// Build message list: optional system + history + new user message.
	// We use history.Message for TruncateToFit, then convert to ollama.Message.
	userMsgH := history.Message{
		Role:      "user",
		Content:   userInput,
		Timestamp: time.Now(),
	}
	userMsgH.TokenEstimate = userMsgH.EstimateTokens()

	allH := make([]history.Message, 0, 1+len(histMsgs)+1)
	if r.systemPrompt != "" {
		sysMsgH := history.Message{
			Role:          "system",
			Content:       r.systemPrompt,
			Timestamp:     time.Now(),
			TokenEstimate: len(r.systemPrompt) / 4,
		}
		if sysMsgH.TokenEstimate < 1 {
			sysMsgH.TokenEstimate = 1
		}
		allH = append(allH, sysMsgH)
	}
	allH = append(allH, histMsgs...)
	allH = append(allH, userMsgH)

	// Truncate to fit within context window.
	allH = history.TruncateToFit(allH, r.profile.ContextWindow)

	// Convert to ollama.Message slice.
	ollamaMsgs := toOllamaMessages(allH)

	// Build chat request with model options from profile.
	req := ollama.ChatRequest{
		Model:    r.profile.ModelName,
		Messages: ollamaMsgs,
		Options: &ollama.ModelOptions{
			Temperature:   ptrFloat64(r.profile.Temperature),
			NumPredict:    ptrInt(r.profile.MaxTokens),
			NumCtx:        ptrInt(r.profile.ContextWindow),
			TopP:          ptrFloat64(r.profile.TopP),
			RepeatPenalty: ptrFloat64(r.profile.RepeatPenalty),
		},
	}

	// Stream the response.
	var assistantContent strings.Builder
	err := r.client.ChatStream(ctx, req, func(resp ollama.ChatResponse) {
		fmt.Print(resp.Message.Content)
		assistantContent.WriteString(resp.Message.Content)
	})
	if err != nil {
		return fmt.Errorf("chat stream: %w", err)
	}
	fmt.Println()

	// Persist user message and assistant response.
	now := time.Now()
	if err := r.store.Append(r.currentSession, history.Message{
		Role:      "user",
		Content:   userInput,
		Timestamp: now,
	}); err != nil {
		return fmt.Errorf("append user message: %w", err)
	}

	if err := r.store.Append(r.currentSession, history.Message{
		Role:      "assistant",
		Content:   assistantContent.String(),
		Timestamp: now,
	}); err != nil {
		return fmt.Errorf("append assistant message: %w", err)
	}

	return nil
}

func ptrFloat64(v float64) *float64 { return &v }
func ptrInt(v int) *int             { return &v }

// toOllamaMessages converts history.Message slice to ollama.Message slice.
// Centralising this conversion ensures any future field additions are handled in one place.
func toOllamaMessages(msgs []history.Message) []ollama.Message {
	result := make([]ollama.Message, len(msgs))
	for i, m := range msgs {
		result[i] = ollama.Message{Role: m.Role, Content: m.Content}
	}
	return result
}
