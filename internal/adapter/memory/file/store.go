package file

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"numen/internal/core/memory"
	"numen/internal/core/run"
)

// Store implements a Markdown-file memory source of truth.
type Store struct {
	root   string
	mu     sync.RWMutex
	Traces run.TraceStore
	Now    func() time.Time
}

// New creates the memory storage root.
func New(root string) (*Store, error) {
	if err := os.MkdirAll(filepath.Join(root, "memory"), 0o755); err != nil {
		return nil, err
	}
	return &Store{root: root}, nil
}

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Store) trace(action string, detail map[string]any) {
	if s.Traces == nil {
		return
	}
	_ = s.Traces.Append(run.Trace{
		TraceID: run.NewTraceID(), Kind: "memory", Action: action,
		Detail: detail, Timestamp: s.now(),
	})
}

func (s *Store) Write(req memory.MemoryWriteRequest) (memory.MemoryWriteResult, error) {
	if err := req.Validate(); err != nil {
		return memory.MemoryWriteResult{}, err
	}
	if err := memory.ValidateScopeIDs(req.UserID, req.RoleID, req.Category); err != nil {
		return memory.MemoryWriteResult{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	path := s.filePath(req.UserID, req.RoleID, req.Category)
	entries, err := s.readEntries(path)
	if err != nil {
		return memory.MemoryWriteResult{}, err
	}
	now := s.now()
	for i, e := range entries {
		if e.Archived || !sameText(e.Content, req.Content) {
			continue
		}
		updated := e
		updated.Sources = appendSource(updated.Sources, req, now)
		updated.Confidence = bumpConfidence(e.Confidence)
		updated.UpdatedAt = now
		entries[i] = updated
		if err := s.writeEntries(path, entries); err != nil {
			return memory.MemoryWriteResult{}, err
		}
		s.trace(run.MemoryWriteDuplicate, map[string]any{
			"memoryId": e.MemoryID, "userId": req.UserID, "roleId": req.RoleID,
			"category": string(req.Category), "confidence": updated.Confidence,
		})
		return memory.MemoryWriteResult{
			MemoryID: e.MemoryID, FilePath: relPath(s.root, path), Success: true,
			DuplicateOf: e.MemoryID, Outcome: memory.OutcomeDuplicate,
			Similarity: 1, Confidence: updated.Confidence,
		}, nil
	}
	id := fmt.Sprintf("mem-%d-%d", now.UnixNano(), len(entries))
	source := memory.MemorySource{
		SessionID: req.SourceSessionID, MessageID: req.SourceMessageID,
		TraceID: req.SourceTraceID, RecordedAt: now,
	}
	entry := memory.MemoryEntry{
		MemoryID:        id,
		UserID:          req.UserID,
		RoleID:          req.RoleID,
		Category:        req.Category,
		Scope:           memory.ScopeRole,
		Content:         strings.TrimSpace(req.Content),
		SourceSessionID: req.SourceSessionID,
		SourceMessageID: req.SourceMessageID,
		SourceTraceID:   req.SourceTraceID,
		Sources:         []memory.MemorySource{source},
		Confidence:      req.Confidence,
		FilePath:        path,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := s.appendEntry(path, entry); err != nil {
		return memory.MemoryWriteResult{}, err
	}
	s.trace(run.MemoryWriteCreated, map[string]any{
		"memoryId": id, "userId": req.UserID, "roleId": req.RoleID,
		"category": string(req.Category), "confidence": entry.Confidence,
	})
	return memory.MemoryWriteResult{
		MemoryID: id, FilePath: relPath(s.root, path), Success: true,
		Outcome: memory.OutcomeCreated, Confidence: entry.Confidence,
	}, nil
}

func (s *Store) Update(req memory.MemoryUpdateRequest) (memory.MemoryEntry, error) {
	if req.UserID == "" || req.MemoryID == "" {
		return memory.MemoryEntry{}, fmt.Errorf("userId and memoryId required")
	}
	if req.Source.TraceID == "" {
		return memory.MemoryEntry{}, fmt.Errorf("source trace required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, path, err := s.find(req.UserID, req.MemoryID)
	if err != nil {
		return memory.MemoryEntry{}, err
	}
	now := s.now()
	if req.Content != "" {
		entry.Content = strings.TrimSpace(req.Content)
	}
	if req.Confidence > 0 {
		entry.Confidence = req.Confidence
	} else if entry.Confidence == 0 {
		entry.Confidence = 80
	}
	entry.Sources = append(entry.Sources, req.Source)
	entry.UpdatedAt = now
	entries, err := s.readEntries(path)
	if err != nil {
		return memory.MemoryEntry{}, err
	}
	for i := range entries {
		if entries[i].MemoryID == req.MemoryID {
			entries[i] = entry
			break
		}
	}
	if err := s.writeEntries(path, entries); err != nil {
		return memory.MemoryEntry{}, err
	}
	s.trace(run.MemoryWriteUpdated, map[string]any{
		"memoryId": entry.MemoryID, "userId": req.UserID, "roleId": entry.RoleID,
		"category": string(entry.Category), "confidence": entry.Confidence,
	})
	return entry, nil
}

func (s *Store) Archive(userID, memoryID string) (memory.MemoryEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, path, err := s.find(userID, memoryID)
	if err != nil {
		return memory.MemoryEntry{}, err
	}
	if entry.Archived {
		return entry, nil
	}
	lines, err := readLines(path)
	if err != nil {
		return memory.MemoryEntry{}, err
	}
	out := make([]string, 0, len(lines)+1)
	for _, line := range lines {
		out = append(out, line)
		if strings.Contains(line, "memory-id: "+memoryID) {
			out = append(out, "<!-- archived -->")
		}
	}
	if err := writeLines(path, out); err != nil {
		return memory.MemoryEntry{}, err
	}
	entry.Archived = true
	return entry, nil
}

func (s *Store) Read(userID, memoryID string) (memory.MemoryEntry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	entry, _, err := s.find(userID, memoryID)
	return entry, err
}

func (s *Store) Search(query memory.MemorySearchQuery) (memory.MemorySearchResult, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if err := memory.ValidateScopeIDs(query.UserID, query.RoleID, query.Category); err != nil {
		if query.Category == "" {
			if !memory.ValidScopeID(query.UserID) || !memory.ValidScopeID(query.RoleID) {
				return memory.MemorySearchResult{}, err
			}
		} else {
			return memory.MemorySearchResult{}, err
		}
	}
	roleDir := filepath.Join(s.root, "memory", query.UserID, query.RoleID)
	var paths []string
	if query.Category != "" {
		paths = []string{s.filePath(query.UserID, query.RoleID, query.Category)}
	} else {
		var err error
		paths, err = allMarkdown(roleDir)
		if err != nil {
			return memory.MemorySearchResult{}, err
		}
	}
	var out []memory.MemoryEntry
	for _, p := range paths {
		entries, err := s.readEntries(p)
		if err != nil {
			return memory.MemorySearchResult{}, err
		}
		for _, e := range entries {
			if !query.IncludeArchived && e.Archived {
				continue
			}
			if query.Query != "" && !strings.Contains(strings.ToLower(e.Content), strings.ToLower(query.Query)) {
				continue
			}
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.Before(out[j].CreatedAt) })
	if query.Limit > 0 && len(out) > query.Limit {
		out = out[:query.Limit]
	}
	return memory.MemorySearchResult{Entries: out, Total: len(out)}, nil
}

func (s *Store) filePath(userID, roleID string, category memory.MemoryCategory) string {
	return filepath.Join(s.root, "memory", userID, roleID, string(category)+".md")
}

func (s *Store) find(userID, memoryID string) (memory.MemoryEntry, string, error) {
	userDir := filepath.Join(s.root, "memory", userID)
	files, err := allMarkdown(userDir)
	if err != nil {
		return memory.MemoryEntry{}, "", err
	}
	for _, path := range files {
		entries, err := s.readEntries(path)
		if err != nil {
			return memory.MemoryEntry{}, "", err
		}
		for _, e := range entries {
			if e.MemoryID == memoryID {
				return e, path, nil
			}
		}
	}
	return memory.MemoryEntry{}, "", memory.ErrNotFound
}

func (s *Store) readEntries(path string) ([]memory.MemoryEntry, error) {
	lines, err := readLines(path)
	if err != nil {
		return nil, err
	}
	var out []memory.MemoryEntry
	var current *memory.MemoryEntry
	var content []string
	flush := func() {
		if current != nil {
			current.Content = strings.TrimSpace(strings.Join(content, "\n"))
			if len(current.Sources) == 0 && current.SourceTraceID != "" {
				current.Sources = []memory.MemorySource{{
					SessionID:  current.SourceSessionID,
					MessageID:  current.SourceMessageID,
					TraceID:    current.SourceTraceID,
					RecordedAt: current.CreatedAt,
				}}
			}
			out = append(out, *current)
		}
		current = nil
		content = nil
	}
	for _, line := range lines {
		if strings.HasPrefix(line, "<!-- memory-id: ") {
			flush()
			e := parseMeta(line)
			if e.MemoryID != "" {
				e.FilePath = path
				current = &e
			}
			continue
		}
		if current != nil {
			trimmed := strings.TrimSpace(line)
			if strings.HasPrefix(trimmed, "<!-- sources:") && strings.HasSuffix(trimmed, "-->") {
				var sources []memory.MemorySource
				inner := strings.TrimSuffix(strings.TrimPrefix(trimmed, "<!-- sources:"), "-->")
				if err := json.Unmarshal([]byte(strings.TrimSpace(inner)), &sources); err == nil {
					current.Sources = sources
				}
				continue
			}
			if strings.Contains(trimmed, "archived") && strings.HasPrefix(trimmed, "<!--") {
				current.Archived = true
				continue
			}
			content = append(content, line)
		}
	}
	flush()
	return out, nil
}

func (s *Store) appendEntry(path string, entry memory.MemoryEntry) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = fmt.Fprintf(f, "%s\n%s\n%s\n\n", entryMeta(entry), sourcesLine(entry), entry.Content)
	return err
}

func (s *Store) writeEntries(path string, entries []memory.MemoryEntry) error {
	var buf bytes.Buffer
	for _, e := range entries {
		buf.WriteString(entryMeta(e))
		buf.WriteByte('\n')
		if line := sourcesLine(e); line != "" {
			buf.WriteString(line)
			buf.WriteByte('\n')
		}
		if e.Archived {
			buf.WriteString("<!-- archived -->\n")
		}
		buf.WriteString(e.Content)
		buf.WriteString("\n\n")
	}
	return writeBytes(path, buf.Bytes())
}

func entryMeta(entry memory.MemoryEntry) string {
	return fmt.Sprintf("<!-- memory-id: %s; user: %s; role: %s; category: %s; source-session: %s; source-message: %s; source-trace: %s; created: %s; confidence: %d -->",
		entry.MemoryID, entry.UserID, entry.RoleID, entry.Category, entry.SourceSessionID, entry.SourceMessageID, entry.SourceTraceID,
		entry.CreatedAt.UTC().Format(time.RFC3339), entry.Confidence)
}

func sourcesLine(entry memory.MemoryEntry) string {
	if len(entry.Sources) == 0 {
		return ""
	}
	data, err := json.Marshal(entry.Sources)
	if err != nil {
		return ""
	}
	return "<!-- sources: " + string(data) + " -->"
}

func parseMeta(line string) memory.MemoryEntry {
	inner := strings.TrimSuffix(strings.TrimPrefix(line, "<!-- "), " -->")
	fields := map[string]string{}
	for _, part := range strings.Split(inner, "; ") {
		if k, v, ok := strings.Cut(part, ": "); ok {
			fields[k] = v
		}
	}
	created, _ := time.Parse(time.RFC3339, fields["created"])
	confidence, _ := strconv.Atoi(fields["confidence"])
	return memory.MemoryEntry{
		MemoryID:        fields["memory-id"],
		UserID:          fields["user"],
		RoleID:          fields["role"],
		Category:        memory.MemoryCategory(fields["category"]),
		Scope:           memory.ScopeRole,
		SourceSessionID: fields["source-session"],
		SourceMessageID: fields["source-message"],
		SourceTraceID:   fields["source-trace"],
		Confidence:      confidence,
		CreatedAt:       created,
		UpdatedAt:       created,
	}
}

func allMarkdown(dir string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".md") {
			out = append(out, path)
		}
		return nil
	})
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return out, err
}

func relPath(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return rel
}

func readLines(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()
	var out []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		out = append(out, scanner.Text())
	}
	return out, scanner.Err()
}

func writeLines(path string, lines []string) error {
	var buf bytes.Buffer
	for _, line := range lines {
		buf.WriteString(line)
		buf.WriteByte('\n')
	}
	return writeBytes(path, buf.Bytes())
}

func writeBytes(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, path)
}

func sameText(a, b string) bool {
	return strings.TrimSpace(a) == strings.TrimSpace(b)
}

func appendSource(sources []memory.MemorySource, req memory.MemoryWriteRequest, now time.Time) []memory.MemorySource {
	return append(sources, memory.MemorySource{
		SessionID: req.SourceSessionID, MessageID: req.SourceMessageID,
		TraceID: req.SourceTraceID, RecordedAt: now,
	})
}

func bumpConfidence(current int) int {
	if current >= 100 {
		return 100
	}
	if current+5 > 100 {
		return 100
	}
	return current + 5
}
