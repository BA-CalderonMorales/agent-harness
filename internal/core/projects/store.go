package projects

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Project groups related chat sessions under a user-defined name and note.
// Deleting a project never deletes the underlying session JSONL files.
type Project struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	SessionIDs  []string  `json:"session_ids,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Store persists projects atomically in <dataDir>/projects.json.
type Store struct {
	path string
}

// NewStore returns a store backed by filepath.Join(dataDir, "projects.json").
func NewStore(dataDir string) *Store {
	return &Store{path: filepath.Join(dataDir, "projects.json")}
}

// Path returns the backing JSON file path.
func (s *Store) Path() string { return s.path }

// Load reads all saved projects, returning an empty slice when the file does not exist.
func (s *Store) Load() ([]Project, error) {
	data, err := os.ReadFile(s.path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []Project{}, nil
		}
		return nil, fmt.Errorf("read projects: %w", err)
	}
	if len(strings.TrimSpace(string(data))) == 0 {
		return []Project{}, nil
	}
	var list []Project
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("parse projects: %w", err)
	}
	if list == nil {
		return []Project{}, nil
	}
	return list, nil
}

// Save writes the project list atomically using a temp file and rename.
func (s *Store) Save(list []Project) error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return fmt.Errorf("create projects dir: %w", err)
	}
	data, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal projects: %w", err)
	}
	data = append(data, '\n')
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("write projects temp file: %w", err)
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("commit projects file: %w", err)
	}
	return nil
}

func newProjectID() string {
	var b [4]byte
	_, _ = rand.Read(b[:])
	return "proj-" + hex.EncodeToString(b[:])
}

// Create adds a new project and saves it.
func (s *Store) Create(name, desc string) (Project, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Project{}, errors.New("project name is required")
	}
	list, err := s.Load()
	if err != nil {
		return Project{}, err
	}
	now := time.Now().UTC()
	p := Project{
		ID:          newProjectID(),
		Name:        name,
		Description: strings.TrimSpace(desc),
		SessionIDs:  []string{},
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	list = append(list, p)
	if err := s.Save(list); err != nil {
		return Project{}, err
	}
	return p, nil
}

// Rename updates a project's display name.
func (s *Store) Rename(id, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("project name is required")
	}
	list, err := s.Load()
	if err != nil {
		return err
	}
	for i := range list {
		if list[i].ID == id {
			list[i].Name = name
			list[i].UpdatedAt = time.Now().UTC()
			return s.Save(list)
		}
	}
	return fmt.Errorf("project %q not found", id)
}

// SetDescription updates a project's optional description.
func (s *Store) SetDescription(id, desc string) error {
	list, err := s.Load()
	if err != nil {
		return err
	}
	for i := range list {
		if list[i].ID == id {
			list[i].Description = strings.TrimSpace(desc)
			list[i].UpdatedAt = time.Now().UTC()
			return s.Save(list)
		}
	}
	return fmt.Errorf("project %q not found", id)
}

// Delete removes a project record while preserving all session files.
func (s *Store) Delete(id string) error {
	list, err := s.Load()
	if err != nil {
		return err
	}
	out := make([]Project, 0, len(list))
	found := false
	for _, p := range list {
		if p.ID == id {
			found = true
			continue
		}
		out = append(out, p)
	}
	if !found {
		return fmt.Errorf("project %q not found", id)
	}
	return s.Save(out)
}

// AssignSession attaches sessionID to projectID, removing it from any other
// project first so membership stays unique.
func (s *Store) AssignSession(projectID, sessionID string) error {
	if strings.TrimSpace(sessionID) == "" {
		return errors.New("session ID is required")
	}
	list, err := s.Load()
	if err != nil {
		return err
	}
	targetIdx := -1
	now := time.Now().UTC()
	for i := range list {
		if filtered := removeStr(list[i].SessionIDs, sessionID); len(filtered) != len(list[i].SessionIDs) {
			list[i].SessionIDs = filtered
			list[i].UpdatedAt = now
		}
		if list[i].ID == projectID {
			targetIdx = i
		}
	}
	if targetIdx < 0 {
		return fmt.Errorf("project %q not found", projectID)
	}
	list[targetIdx].SessionIDs = append(list[targetIdx].SessionIDs, sessionID)
	list[targetIdx].UpdatedAt = now
	return s.Save(list)
}

// UnassignSession removes sessionID from whichever project owns it.
func (s *Store) UnassignSession(sessionID string) error {
	list, err := s.Load()
	if err != nil {
		return err
	}
	changed := false
	now := time.Now().UTC()
	for i := range list {
		if filtered := removeStr(list[i].SessionIDs, sessionID); len(filtered) != len(list[i].SessionIDs) {
			list[i].SessionIDs = filtered
			list[i].UpdatedAt = now
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return s.Save(list)
}

// ProjectForSession returns the project containing sessionID, if any.
func (s *Store) ProjectForSession(sessionID string) (Project, bool) {
	list, err := s.Load()
	if err != nil {
		return Project{}, false
	}
	for _, p := range list {
		if slices.Contains(p.SessionIDs, sessionID) {
			return p, true
		}
	}
	return Project{}, false
}

// FindByName returns the first project matching name case-insensitively.
func (s *Store) FindByName(name string) (Project, bool) {
	target := strings.ToLower(strings.TrimSpace(name))
	if target == "" {
		return Project{}, false
	}
	list, err := s.Load()
	if err != nil {
		return Project{}, false
	}
	for _, p := range list {
		if strings.ToLower(strings.TrimSpace(p.Name)) == target {
			return p, true
		}
	}
	return Project{}, false
}

func removeStr(in []string, target string) []string {
	if !slices.Contains(in, target) {
		return in
	}
	out := make([]string, 0, len(in)-1)
	for _, s := range in {
		if s != target {
			out = append(out, s)
		}
	}
	return out
}
