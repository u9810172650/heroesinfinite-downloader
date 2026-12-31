package site

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/rs/zerolog/log"
)

// MANIFEST_NAME is stored in the output directory, with one JSON record per line.
const MANIFEST_NAME = ".heroesinfinite-downloader.jsonl"

type manifestRecord struct {
	Dir  string `json:"dir"` // Relative to the output directory, with slashes
	URL  string `json:"url"`
	Name string `json:"name"`
}

type manifestKey struct{ dir, value string }

// manifest remembers under which name each URL was saved, as the server may choose another name than the page.
type manifest struct {
	output string

	mu     sync.Mutex
	names  map[manifestKey]string // By directory and URL
	owners map[manifestKey]string // URL, by directory and lowercase name
}

func loadManifest(output string) *manifest {
	m := &manifest{output: output, names: map[manifestKey]string{}, owners: map[manifestKey]string{}}
	data, err := os.ReadFile(m.path())
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Warn().Err(err).Msg("cannot read the download manifest")
		}
		return m
	}
	for line := range bytes.Lines(data) {
		var record manifestRecord
		// An interrupted write may leave an incomplete line. Names never contain a path
		if json.Unmarshal(line, &record) == nil && record.Name != "" && record.Name == sanitize(record.Name) {
			m.set(record)
		}
	}
	return m
}

func (m *manifest) path() string { return filepath.Join(m.output, MANIFEST_NAME) }

func (m *manifest) set(record manifestRecord) {
	key := manifestKey{record.Dir, record.URL}
	if old, found := m.names[key]; found {
		delete(m.owners, manifestKey{record.Dir, strings.ToLower(old)})
	}
	m.names[key] = record.Name
	m.owners[manifestKey{record.Dir, strings.ToLower(record.Name)}] = record.URL
}

func (m *manifest) available(dir, url, name string) bool {
	owner, found := m.owners[manifestKey{dir, strings.ToLower(name)}]
	return !found || owner == url
}

// record must be called with the lock held. The file itself is safe at this point, so a failure is only a warning.
func (m *manifest) record(record manifestRecord) {
	if m.names[manifestKey{record.Dir, record.URL}] == record.Name {
		return
	}
	m.set(record)
	if err := m.append(record); err != nil {
		log.Warn().Err(err).Msg("cannot update the download manifest")
	}
}

func (m *manifest) append(record manifestRecord) error {
	line, err := json.Marshal(record)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(m.path(), os.O_CREATE|os.O_RDWR|os.O_APPEND, FILE_MODE)
	if err != nil {
		return err
	}
	writer := bufio.NewWriter(file)
	if info, err := file.Stat(); err == nil && info.Size() > 0 {
		last := make([]byte, 1)
		if _, err := file.ReadAt(last, info.Size()-1); err == nil && last[0] != '\n' {
			_ = writer.WriteByte('\n') // Do not extend an incomplete line
		}
	}
	_, _ = writer.Write(append(line, '\n'))
	return errors.Join(writer.Flush(), file.Close())
}

// exists tells if the file was already saved, from the manifest or else from the names found in its directory.
func (m *manifest) exists(dir, url string, file Download) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	fullDir := filepath.Join(m.output, filepath.FromSlash(dir))
	if name, found := m.names[manifestKey{dir, url}]; found {
		if info, err := os.Stat(filepath.Join(fullDir, name)); err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	entries, err := os.ReadDir(fullDir)
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if matchesDownloadName(entry, file) && m.available(dir, url, entry.Name()) {
			m.record(manifestRecord{Dir: dir, URL: url, Name: entry.Name()})
			return true
		}
	}
	return false
}

// save moves a completed download to its final name, without replacing the file of another URL.
func (m *manifest) save(source, dir, url, name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	ext := fileExtension(name)
	stem := strings.TrimSuffix(name, ext)
	for i := 2; !m.available(dir, url, name); i++ {
		name = fmt.Sprintf("%s (%d)%s", stem, i, ext)
	}
	if err := os.Rename(source, filepath.Join(m.output, filepath.FromSlash(dir), name)); err != nil {
		return err
	}
	m.record(manifestRecord{Dir: dir, URL: url, Name: name})
	return nil
}
