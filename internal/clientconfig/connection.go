package clientconfig

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/edit"
	"github.com/yetone/magpie/internal/filelock"
	"github.com/yetone/magpie/internal/filememo"
	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/library"
	"github.com/yetone/magpie/internal/steady"
)

type Preview struct {
	File     string `json:"file"`
	Create   bool   `json:"create"`
	Base     string `json:"base,omitempty"`
	Model    string `json:"model,omitempty"`
	Revision string `json:"revision,omitempty"`
}

// Retain the original settings through any number of provider and mode
// changes. Expected covers only the fields we own. A new MCP table or an
// edit to a permission does not prevent undo or get lost during undo.
type record struct {
	Selection
	Path     string `json:"path"`
	Created  bool   `json:"created"`
	Original fields `json:"original"`
	Expected string `json:"expected"`
}

type files struct {
	path, state   string
	raw, previous []byte
	current       fields
	saved         *record
}

func (f files) matches() bool {
	return f.saved != nil && f.current.hash() == f.saved.Expected
}

var (
	errRead     = errors.New("read")
	errWrite    = errors.New("write")
	errConflict = errors.New("changed")
	errStale    = errors.New("stale")
	errRecord   = errors.New("backup")
)

// A client id is the only path selector. Use the same homes as the Library.
func paths(client string) (path, state string, err error) {
	home, err := appdir.Home()
	if err != nil {
		return "", "", errRead
	}
	var dir, name string
	switch client {
	case claude:
		dir, name = appdir.ClaudeDirIn(home), "settings.json"
	case codex:
		dir, name = appdir.CodexHomeIn(home), "config.toml"
	default:
		return "", "", errors.New("invalid")
	}
	if !filepath.IsAbs(dir) || appdir.Gone(dir) != nil {
		return "", "", errRead
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		dir = real
	} else if !os.IsNotExist(err) {
		return "", "", errRead
	} else if parent, err := filepath.EvalSymlinks(filepath.Dir(dir)); err == nil {
		// Keep the recorded name stable when the client directory is new
		// under a symlinked home (including macOS /var).
		dir = filepath.Join(parent, filepath.Base(dir))
	}
	return filepath.Join(dir, name), filepath.Join(appdir.Config(), "client-connections", client+".json"), nil
}

// A missing file is distinct from an empty one. Never follow a file link
// when copying a key, and never treat an unreadable file as empty.
func readFile(path string) ([]byte, error) {
	st, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil || !st.Mode().IsRegular() {
		return nil, errRead
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, errRead
	}
	return raw, nil
}

func readFiles(client string) (files, error) {
	var f files
	var err error
	f.path, f.state, err = paths(client)
	if err != nil {
		return f, err
	}
	if f.raw, err = readFile(f.path); err != nil {
		return f, err
	}
	if f.current, err = inspect(client, edit.TrimBOM(f.raw)); err != nil {
		return f, err
	}
	if f.previous, err = readFile(f.state); err != nil {
		return f, errRecord
	}
	if f.previous != nil {
		var r record
		if json.Unmarshal(f.previous, &r) != nil || r.Path != f.path || r.Client != client ||
			(r.Mode != direct && r.Mode != viaGateway) || r.Expected == "" ||
			r.Original.Values == nil || r.Original.Provider != nil {
			return f, errRecord
		}
		f.saved = &r
	}
	return f, nil
}

var revisionKey = func() []byte {
	key := make([]byte, 32)
	rand.Read(key)
	return key
}()

// The opaque preview binds the exact files and the server-side resolution.
// Changing a credential or an endpoint while the dialog is open requires
// another preview. No client or provider key is returned to the browser.
func (f files) revision(s Selection, d destination) string {
	mac := hmac.New(sha256.New, revisionKey)
	enc := json.NewEncoder(mac)
	_ = enc.Encode(s)
	_ = enc.Encode([]string{f.path, f.state, d.base, d.model, d.key, d.auth})
	_ = enc.Encode(d.localKey)
	_ = enc.Encode(f.raw)
	_ = enc.Encode(f.previous)
	return hex.EncodeToString(mac.Sum(nil))
}

func (s Selection) prepare() (files, destination, Preview, error) {
	var d destination
	var p Preview
	f, err := readFiles(s.Client)
	if err != nil {
		return f, d, p, err
	}
	if f.saved != nil && !f.matches() {
		return f, d, p, errConflict
	}
	if f.saved == nil {
		if s.Mode == restore {
			return f, d, p, errStale
		}
		if f.current.Provider != nil || f.current.Values["model_provider"] == providerID {
			return f, d, p, errors.New("reserved")
		}
	}
	if s.Mode != restore && conflicts(s.Client, edit.TrimBOM(f.raw)) {
		return f, d, p, errors.New("profile")
	}
	d, err = s.resolve()
	if err != nil {
		return f, d, p, err
	}
	p = Preview{File: f.path, Create: f.raw == nil, Base: d.base, Model: d.model, Revision: f.revision(s, d)}
	return f, d, p, nil
}

// Plan checks the actual edit in memory without creating files, directories,
// gateway keys or locks.
func Plan(s Selection) (Preview, error) {
	f, d, p, err := s.prepare()
	if err != nil {
		return Preview{}, err
	}
	_, _, err = f.render(s, d)
	return p, err
}

func (f files) render(s Selection, d destination) ([]byte, *record, error) {
	state := f.saved
	var want fields
	if s.Mode == restore {
		want = state.Original
	} else {
		want = d.settings(s.Client)
		if state == nil {
			state = &record{Path: f.path, Created: f.raw == nil, Original: f.current}
		}
		state.Selection, state.Expected = s, want.hash()
	}
	raw := edit.TrimBOM(f.raw)
	out, err := want.patch(s.Client, raw)
	if err != nil {
		return nil, nil, err
	}
	if s.Mode == restore {
		// Remove a file created by Apply only if nothing else landed there.
		var compact bytes.Buffer
		if state.Created && (len(bytes.TrimSpace(out)) == 0 ||
			s.Client == claude && json.Compact(&compact, out) == nil && compact.String() == "{}") {
			return nil, nil, nil
		}
		state = nil
	}
	if len(f.raw) != len(raw) {
		out = append(bytes.Clone(f.raw[:len(f.raw)-len(raw)]), out...)
	}
	if out == nil {
		out = []byte{}
	}
	return out, state, nil
}

// Apply is the sole write path. Serialize with the Library and other
// instances and re-read the preview before replacing either file.
func Apply(s Selection, revision string) error {
	if revision == "" {
		return errStale
	}
	_, state, err := paths(s.Client)
	if err != nil {
		return err
	}
	unlock, held := filelock.Lock(state+".lock", 2*time.Second)
	if !held {
		return errWrite
	}
	defer unlock()
	return library.WithClientFiles(func() error {
		f, d, p, err := s.prepare()
		if err != nil {
			return err
		}
		if state != f.state || !hmac.Equal([]byte(revision), []byte(p.Revision)) {
			return errStale
		}
		if d.localKey {
			d.key = gateway.LocalKey()
			if d.key == "" {
				return errors.New("gateway-key")
			}
		}
		out, r, err := f.render(s, d)
		if err != nil {
			return err
		}
		return f.commit(out, r)
	})
}

func unchanged(path string, was []byte) bool {
	b, err := readFile(path)
	return err == nil && (b == nil) == (was == nil) && bytes.Equal(b, was)
}

func (f files) commit(out []byte, r *record) error {
	if !unchanged(f.path, f.raw) || !unchanged(f.state, f.previous) {
		return errStale
	}
	if err := os.MkdirAll(filepath.Dir(f.path), 0o700); err != nil {
		return errWrite
	}
	// The undo record must exist before the first credential reaches the
	// client. A failed replacement rolls its companion back too.
	err := edit.Atomically(func() error {
		if r != nil {
			b, err := json.Marshal(r)
			if err != nil {
				return err
			}
			if err = steady.WriteFile(f.state, b, 0o600); err != nil {
				return err
			}
		}
		if out == nil {
			if err := os.Remove(f.path); err != nil {
				return err
			}
		} else if err := steady.WriteFile(f.path, out, 0o600); err != nil {
			return err
		}
		if r == nil {
			return os.Remove(f.state)
		}
		return nil
	}, f.state, f.path)
	filememo.Forget()
	if err != nil {
		return errWrite
	}
	return nil
}
