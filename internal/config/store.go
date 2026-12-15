package config

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
)

const MaxBytes = 2 << 20

var ErrConflict = errors.New("配置已更改，请刷新后重新编辑")

type Store struct {
	file    string
	mu      sync.Mutex
	digest  [32]byte
	current atomic.Pointer[Config]
}

func Open(file string) (*Store, error) {
	s := &Store{file: file}
	b, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			return nil, err
		}
		c := &Config{Settings: Settings{Revision: 1, Providers: []Provider{}, Routes: []Route{}}, GatewayKey: "ml-" + rand.Text(), AdminKey: "admin-" + rand.Text()}
		if err := s.write(c, true); err != nil {
			return nil, err
		}
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	if len(b) > MaxBytes {
		return nil, errors.New("configuration exceeds 2 MiB")
	}
	c := new(Config)
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(c); err != nil || d.Decode(new(any)) != io.EOF {
		return nil, fmt.Errorf("invalid JSON or unknown field in %s (file unchanged)", file)
	}
	if err := c.validate(nil); err != nil {
		return nil, err
	}
	s.digest = sha256.Sum256(b)
	s.current.Store(c)
	return s, nil
}

// Load returns a read-only snapshot. Each request uses one, including retries.
func (s *Store) Load() *Config { return s.current.Load() }

// Save takes ownership of settings. The revision protects against stale browser tabs.
func (s *Store) Save(settings Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	prev := s.Load()
	if settings.Revision != prev.Revision {
		return ErrConflict
	}
	c := *prev
	c.Settings = settings
	c.Revision++
	if err := c.validate(prev); err != nil {
		return err
	}
	return s.write(&c, false)
}

func (s *Store) Rotate(revision uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := *s.Load()
	if c.Revision != revision {
		return ErrConflict
	}
	c.GatewayKey = "ml-" + rand.Text()
	c.Revision++
	return s.write(&c, false)
}

func (s *Store) write(c *Config, first bool) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	if len(b) > MaxBytes {
		return errors.New("配置超过 2 MiB，请减少模型数量")
	}
	f, err := os.CreateTemp(filepath.Dir(s.file), ".magpie-lite-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if first {
		// Do not replace a config another process just created.
		err = os.Link(f.Name(), s.file)
	} else {
		old, e := os.ReadFile(s.file)
		if e != nil || sha256.Sum256(old) != s.digest {
			return ErrConflict
		}
		err = os.Rename(f.Name(), s.file)
	}
	if err != nil {
		return err
	}
	s.digest = sha256.Sum256(b)
	s.current.Store(c)
	return nil
}
