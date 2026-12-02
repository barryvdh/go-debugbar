package debugbar

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// FileStorage stores collected data as JSON files in a directory.
//
// While saving it occasionally deletes files older than a day; see
// [FileStorage.SetAutoPrune].
type FileStorage struct {
	dirname   string
	autoPrune autoPrune
}

// NewFileStorage creates a storage that writes to the given directory. The
// directory is created on first save.
func NewFileStorage(dirname string) *FileStorage {
	return &FileStorage{dirname: dirname}
}

// SetAutoPrune configures automatic pruning: the age after which files are
// deleted (zero or less disables pruning) and the chance in percent, from 1
// to 100, that a save prunes old files. The defaults are 24 hours and 5%.
func (s *FileStorage) SetAutoPrune(maxAge time.Duration, probability int) {
	s.autoPrune.set(maxAge, probability)
}

// Filename returns the file a dataset is stored in. Ids cannot escape the
// directory.
func (s *FileStorage) Filename(id string) string {
	return filepath.Join(s.dirname, basename(id)+".json")
}

func (s *FileStorage) jsonFiles() []string {
	entries, err := os.ReadDir(s.dirname)
	if err != nil {
		return nil
	}
	var files []string
	for _, entry := range entries {
		if entry.Type().IsRegular() && filepath.Ext(entry.Name()) == ".json" {
			files = append(files, filepath.Join(s.dirname, entry.Name()))
		}
	}
	return files
}

// Save implements [Storage].
func (s *FileStorage) Save(id string, data Object) error {
	if _, err := os.Stat(s.dirname); errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(s.dirname, 0o777); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(s.dirname, ".gitignore"), []byte("*\n!.gitignore\n"), 0o666); err != nil {
			return err
		}
	}
	encoded, err := Encode(data)
	if err != nil {
		return err
	}
	if err := os.WriteFile(s.Filename(id), encoded, 0o666); err != nil {
		return err
	}
	if maxAge, ok := s.autoPrune.roll(); ok {
		return s.Prune(maxAge)
	}
	return nil
}

// Get implements [Storage].
func (s *FileStorage) Get(id string) (Object, error) {
	filename := s.Filename(id)
	content, err := os.ReadFile(filename)
	if errors.Is(err, fs.ErrNotExist) {
		return Object{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("debugbar: unable to read file %s: %w", filename, err)
	}
	var data Object
	if err := data.UnmarshalJSON(content); err != nil {
		return Object{}, nil
	}
	return data, nil
}

// Find implements [Storage].
func (s *FileStorage) Find(filters map[string]string, max, offset int) ([]Object, error) {
	// Ids are time-sortable, so sorting the names gives newest first
	files := s.jsonFiles()
	ids := make([]string, len(files))
	for i, file := range files {
		ids[i] = strings.TrimSuffix(filepath.Base(file), ".json")
	}
	sort.Sort(sort.Reverse(sort.StringSlice(ids)))

	utime, hasUtime, filters := splitUtime(filters)
	results := []Object{}
	for i, id := range ids {
		if len(results) >= max {
			break
		}
		// Without filters the offset can be applied without reading files
		if len(filters) == 0 && !hasUtime && i < offset {
			continue
		}
		data, err := s.Get(id)
		if err != nil {
			return nil, err
		}
		meta, ok := metaOf(data)
		if !ok {
			continue
		}
		if t, _ := metaUtime(meta); hasUtime && t <= utime {
			break
		}
		if !matchesFilters(meta, filters) {
			continue
		}
		if (len(filters) > 0 || hasUtime) && offset > 0 {
			offset--
			continue
		}
		results = append(results, meta)
	}
	return results, nil
}

// Clear implements [Storage].
func (s *FileStorage) Clear() error {
	for _, file := range s.jsonFiles() {
		if err := os.Remove(file); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Prune implements [Storage]: it deletes files last written more than
// maxAge ago.
func (s *FileStorage) Prune(maxAge time.Duration) error {
	cutoff := time.Now().Add(-maxAge)
	for _, file := range s.jsonFiles() {
		if info, err := os.Stat(file); err == nil && info.ModTime().Before(cutoff) {
			_ = os.Remove(file)
		}
	}
	return nil
}
