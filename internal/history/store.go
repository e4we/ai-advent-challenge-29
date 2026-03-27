package history

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Message represents a single conversation message.
type Message struct {
	Role          string    `json:"role"`
	Content       string    `json:"content"`
	Timestamp     time.Time `json:"ts"`
	TokenEstimate int       `json:"tokens"`
}

// EstimateTokens returns a rough token estimate: len(Content)/4, minimum 1.
func (m *Message) EstimateTokens() int {
	n := len(m.Content) / 4
	if n < 1 {
		return 1
	}
	return n
}

// Session represents a conversation session with its messages.
type Session struct {
	ID        string
	CreatedAt time.Time
	ModelName string
	Messages  []Message
}

// SessionMeta contains summary information about a session.
type SessionMeta struct {
	ID           string
	CreatedAt    time.Time
	MessageCount int
	LastActivity time.Time
}

// Store manages JSONL-based conversation history files.
type Store struct {
	baseDir string
}

// NewStore creates a new Store, ensuring the base directory exists.
func NewStore(baseDir string) (*Store, error) {
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return nil, fmt.Errorf("create history directory: %w", err)
	}
	return &Store{baseDir: baseDir}, nil
}

// NewSession generates a new session ID in the format YYYYMMDD_HHMMSS_<6-char-hex>.
func (s *Store) NewSession() string {
	now := time.Now()
	b := make([]byte, 3)
	if _, err := rand.Read(b); err != nil {
		// crypto/rand unavailable — fall back to nanoseconds for uniqueness.
		return fmt.Sprintf("%s_%06x", now.Format("20060102_150405"), now.UnixNano()&0xFFFFFF)
	}
	return fmt.Sprintf("%s_%s", now.Format("20060102_150405"), hex.EncodeToString(b))
}

// sessionPath returns the file path for a given session ID.
func (s *Store) sessionPath(sessionID string) string {
	return filepath.Join(s.baseDir, sessionID+".jsonl")
}

// Append writes a message as a JSON line to the session file.
// If msg.TokenEstimate is 0, EstimateTokens is called before writing.
func (s *Store) Append(sessionID string, msg Message) error {
	if msg.TokenEstimate == 0 {
		msg.TokenEstimate = msg.EstimateTokens()
	}

	f, err := os.OpenFile(s.sessionPath(sessionID), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open session file: %w", err)
	}
	defer f.Close()

	data, err := json.Marshal(msg)
	if err != nil {
		return fmt.Errorf("marshal message: %w", err)
	}

	if _, err := fmt.Fprintf(f, "%s\n", data); err != nil {
		return fmt.Errorf("write message: %w", err)
	}

	return nil
}

// Load reads all messages from a session's JSONL file.
func (s *Store) Load(sessionID string) ([]Message, error) {
	f, err := os.Open(s.sessionPath(sessionID))
	if err != nil {
		return nil, fmt.Errorf("open session file: %w", err)
	}
	defer f.Close()

	var messages []Message
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var msg Message
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			return nil, fmt.Errorf("unmarshal message: %w", err)
		}
		messages = append(messages, msg)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read session file: %w", err)
	}

	return messages, nil
}

// ListSessions returns metadata for all sessions, sorted by LastActivity descending.
func (s *Store) ListSessions() ([]SessionMeta, error) {
	entries, err := os.ReadDir(s.baseDir)
	if err != nil {
		return nil, fmt.Errorf("read history directory: %w", err)
	}

	var metas []SessionMeta
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".jsonl") {
			continue
		}

		sessionID := strings.TrimSuffix(entry.Name(), ".jsonl")
		meta, err := s.readSessionMeta(sessionID)
		if err != nil {
			continue // skip unreadable files
		}
		metas = append(metas, meta)
	}

	sort.Slice(metas, func(i, j int) bool {
		return metas[i].LastActivity.After(metas[j].LastActivity)
	})

	return metas, nil
}

// readSessionMeta extracts metadata from a session file.
func (s *Store) readSessionMeta(sessionID string) (SessionMeta, error) {
	f, err := os.Open(s.sessionPath(sessionID))
	if err != nil {
		return SessionMeta{}, err
	}
	defer f.Close()

	var (
		firstLine string
		lastLine  string
		count     int
	)

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		count++
		if firstLine == "" {
			firstLine = line
		}
		lastLine = line
	}
	if err := scanner.Err(); err != nil {
		return SessionMeta{}, err
	}

	meta := SessionMeta{
		ID:           sessionID,
		MessageCount: count,
	}

	if firstLine != "" {
		var msg Message
		if err := json.Unmarshal([]byte(firstLine), &msg); err == nil {
			meta.CreatedAt = msg.Timestamp
		}
	}
	if lastLine != "" {
		var msg Message
		if err := json.Unmarshal([]byte(lastLine), &msg); err == nil {
			meta.LastActivity = msg.Timestamp
		}
	}

	return meta, nil
}

// DeleteSession removes the JSONL file for a session.
func (s *Store) DeleteSession(sessionID string) error {
	return os.Remove(s.sessionPath(sessionID))
}

// SessionExists checks whether a session file exists.
func (s *Store) SessionExists(sessionID string) bool {
	_, err := os.Stat(s.sessionPath(sessionID))
	return err == nil
}

// TruncateToFit removes messages from the middle to fit within maxTokens.
// It always preserves the first message (system prompt) and the last 2 messages.
// Messages are removed in pairs (user+assistant) to avoid unbalanced dialogues.
// The original slice is not modified.
func TruncateToFit(messages []Message, maxTokens int) []Message {
	if len(messages) == 0 {
		return []Message{}
	}

	// Make a copy to avoid mutating the original.
	result := make([]Message, len(messages))
	copy(result, messages)

	sum := 0
	for _, m := range result {
		sum += m.TokenEstimate
	}

	// Remove oldest messages while over budget, keeping system[0] and last 2.
	// Prefer removing pairs (user+assistant at positions 1,2) to preserve dialogue balance.
	// When only 4 messages remain, remove one at a time as a fallback.
	for sum > maxTokens && len(result) > 3 {
		if len(result) >= 5 {
			// Remove an oldest user+assistant pair (positions 1 and 2).
			sum -= result[1].TokenEstimate + result[2].TokenEstimate
			result = append(result[:1], result[3:]...)
		} else {
			// len == 4: one extra message between system and the last 2; remove it.
			sum -= result[1].TokenEstimate
			result = append(result[:1], result[2:]...)
		}
	}

	return result
}
