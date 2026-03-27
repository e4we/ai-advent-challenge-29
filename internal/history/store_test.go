package history

import (
	"os"
	"path/filepath"
	"regexp"
	"testing"
	"time"
)

func TestNewStore(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "history")
	s, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	if s == nil {
		t.Fatal("expected non-nil store")
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("directory not created: %v", err)
	}
	if !info.IsDir() {
		t.Fatal("expected directory")
	}
}

func TestNewSession(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	id := s.NewSession()
	// Format: YYYYMMDD_HHMMSS_<6 hex chars>
	re := regexp.MustCompile(`^\d{8}_\d{6}_[0-9a-f]{6}$`)
	if !re.MatchString(id) {
		t.Fatalf("session ID %q does not match expected format", id)
	}

	// Ensure uniqueness.
	id2 := s.NewSession()
	if id == id2 {
		t.Fatal("two session IDs should not be equal")
	}
}

func TestAppendAndLoad(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	sid := s.NewSession()
	now := time.Now().Truncate(time.Millisecond)

	msgs := []Message{
		{Role: "system", Content: "You are helpful.", Timestamp: now, TokenEstimate: 4},
		{Role: "user", Content: "Hello", Timestamp: now.Add(time.Second), TokenEstimate: 2},
		{Role: "assistant", Content: "Hi there!", Timestamp: now.Add(2 * time.Second), TokenEstimate: 3},
	}

	for _, m := range msgs {
		if err := s.Append(sid, m); err != nil {
			t.Fatalf("Append: %v", err)
		}
	}

	loaded, err := s.Load(sid)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(loaded) != 3 {
		t.Fatalf("expected 3 messages, got %d", len(loaded))
	}

	for i, m := range loaded {
		if m.Role != msgs[i].Role {
			t.Errorf("msg %d: role = %q, want %q", i, m.Role, msgs[i].Role)
		}
		if m.Content != msgs[i].Content {
			t.Errorf("msg %d: content = %q, want %q", i, m.Content, msgs[i].Content)
		}
		if !m.Timestamp.Equal(msgs[i].Timestamp) {
			t.Errorf("msg %d: timestamp = %v, want %v", i, m.Timestamp, msgs[i].Timestamp)
		}
		if m.TokenEstimate != msgs[i].TokenEstimate {
			t.Errorf("msg %d: tokens = %d, want %d", i, m.TokenEstimate, msgs[i].TokenEstimate)
		}
	}
}

func TestAppendAutoEstimate(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	sid := s.NewSession()
	msg := Message{
		Role:      "user",
		Content:   "This is a test message with some content",
		Timestamp: time.Now(),
		// TokenEstimate intentionally 0
	}

	if err := s.Append(sid, msg); err != nil {
		t.Fatalf("Append: %v", err)
	}

	loaded, err := s.Load(sid)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(loaded) != 1 {
		t.Fatalf("expected 1 message, got %d", len(loaded))
	}

	expected := msg.EstimateTokens()
	if loaded[0].TokenEstimate != expected {
		t.Errorf("TokenEstimate = %d, want %d", loaded[0].TokenEstimate, expected)
	}
	if loaded[0].TokenEstimate == 0 {
		t.Error("TokenEstimate should not be 0 after auto-estimate")
	}
}

func TestLoadEmptyFile(t *testing.T) {
	dir := t.TempDir()
	s, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}

	sid := "empty_session"
	// Create an empty file.
	f, err := os.Create(filepath.Join(dir, sid+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	f.Close()

	msgs, err := s.Load(sid)
	if err != nil {
		t.Fatalf("Load empty file: %v", err)
	}
	if len(msgs) != 0 {
		t.Fatalf("expected 0 messages, got %d", len(msgs))
	}
}

func TestLoadNonExistent(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	_, err = s.Load("does_not_exist")
	if err == nil {
		t.Fatal("expected error loading non-existent session")
	}
}

func TestListSessions(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	// Create session 1 with earlier activity.
	sid1 := "20240101_100000_aaaaaa"
	t1 := time.Date(2024, 1, 1, 10, 0, 0, 0, time.UTC)
	if err := s.Append(sid1, Message{Role: "user", Content: "first", Timestamp: t1, TokenEstimate: 1}); err != nil {
		t.Fatal(err)
	}

	// Create session 2 with later activity.
	sid2 := "20240102_120000_bbbbbb"
	t2 := time.Date(2024, 1, 2, 12, 0, 0, 0, time.UTC)
	if err := s.Append(sid2, Message{Role: "user", Content: "second", Timestamp: t2, TokenEstimate: 1}); err != nil {
		t.Fatal(err)
	}
	t3 := time.Date(2024, 1, 2, 13, 0, 0, 0, time.UTC)
	if err := s.Append(sid2, Message{Role: "assistant", Content: "reply", Timestamp: t3, TokenEstimate: 1}); err != nil {
		t.Fatal(err)
	}

	metas, err := s.ListSessions()
	if err != nil {
		t.Fatalf("ListSessions: %v", err)
	}
	if len(metas) != 2 {
		t.Fatalf("expected 2 sessions, got %d", len(metas))
	}

	// Should be sorted by LastActivity descending: sid2 first.
	if metas[0].ID != sid2 {
		t.Errorf("first session = %q, want %q", metas[0].ID, sid2)
	}
	if metas[1].ID != sid1 {
		t.Errorf("second session = %q, want %q", metas[1].ID, sid1)
	}

	// Verify meta for session 2.
	if metas[0].MessageCount != 2 {
		t.Errorf("session 2 message count = %d, want 2", metas[0].MessageCount)
	}
	if !metas[0].CreatedAt.Equal(t2) {
		t.Errorf("session 2 CreatedAt = %v, want %v", metas[0].CreatedAt, t2)
	}
	if !metas[0].LastActivity.Equal(t3) {
		t.Errorf("session 2 LastActivity = %v, want %v", metas[0].LastActivity, t3)
	}
}

func TestDeleteSession(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	sid := s.NewSession()
	if err := s.Append(sid, Message{Role: "user", Content: "hi", Timestamp: time.Now(), TokenEstimate: 1}); err != nil {
		t.Fatal(err)
	}

	if !s.SessionExists(sid) {
		t.Fatal("session should exist before delete")
	}

	if err := s.DeleteSession(sid); err != nil {
		t.Fatalf("DeleteSession: %v", err)
	}

	if s.SessionExists(sid) {
		t.Fatal("session should not exist after delete")
	}
}

func TestSessionExists(t *testing.T) {
	s, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	if s.SessionExists("nonexistent") {
		t.Fatal("should return false for nonexistent session")
	}

	sid := s.NewSession()
	if err := s.Append(sid, Message{Role: "user", Content: "test", Timestamp: time.Now(), TokenEstimate: 1}); err != nil {
		t.Fatal(err)
	}

	if !s.SessionExists(sid) {
		t.Fatal("should return true for existing session")
	}
}

func TestTruncateToFit(t *testing.T) {
	t.Run("empty", func(t *testing.T) {
		result := TruncateToFit(nil, 100)
		if len(result) != 0 {
			t.Fatalf("expected empty, got %d", len(result))
		}
	})

	t.Run("within limit", func(t *testing.T) {
		msgs := []Message{
			{Role: "system", Content: "sys", TokenEstimate: 10},
			{Role: "user", Content: "hi", TokenEstimate: 5},
			{Role: "assistant", Content: "hello", TokenEstimate: 5},
			{Role: "user", Content: "bye", TokenEstimate: 5},
		}
		result := TruncateToFit(msgs, 100)
		if len(result) != 4 {
			t.Fatalf("expected 4 messages, got %d", len(result))
		}
	})

	t.Run("over limit removes middle", func(t *testing.T) {
		msgs := []Message{
			{Role: "system", Content: "sys", TokenEstimate: 10},
			{Role: "user", Content: "old1", TokenEstimate: 20},
			{Role: "assistant", Content: "old2", TokenEstimate: 20},
			{Role: "user", Content: "old3", TokenEstimate: 20},
			{Role: "user", Content: "recent", TokenEstimate: 10},
			{Role: "assistant", Content: "reply", TokenEstimate: 10},
		}
		result := TruncateToFit(msgs, 35)

		// Should keep first (system) + last 2.
		if len(result) != 3 {
			t.Fatalf("expected 3 messages, got %d", len(result))
		}
		if result[0].Role != "system" {
			t.Error("first message should be system")
		}
		if result[1].Content != "recent" {
			t.Errorf("second message content = %q, want %q", result[1].Content, "recent")
		}
		if result[2].Content != "reply" {
			t.Errorf("third message content = %q, want %q", result[2].Content, "reply")
		}

		// Verify original is not modified.
		if len(msgs) != 6 {
			t.Errorf("original modified: len = %d, want 6", len(msgs))
		}
	})

	t.Run("minimum messages never below 3", func(t *testing.T) {
		msgs := []Message{
			{Role: "system", Content: "sys", TokenEstimate: 100},
			{Role: "user", Content: "q", TokenEstimate: 100},
			{Role: "assistant", Content: "a", TokenEstimate: 100},
		}
		result := TruncateToFit(msgs, 10)
		if len(result) != 3 {
			t.Fatalf("expected 3 messages (minimum), got %d", len(result))
		}
	})
}
