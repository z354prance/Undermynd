package pipeline

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Files Tdarr left alone on a re-encode (its flow decided they need no work).
// The library file is still in its older format, so without a record the
// daily scan of What Tdarr could still save would list it again and it would
// be sent through Tdarr over and over. A record holds while the file keeps its
// size and modification time.

const leftAloneBlob = "reencode-left-alone.json"

// LeftAlone is one file Tdarr left as it was.
type LeftAlone struct {
	Size int64     `json:"size"`
	Mod  int64     `json:"mod"`
	At   time.Time `json:"at"`
}

var leftAloneMu sync.Mutex

func (e *Engine) loadLeftAlone() map[string]LeftAlone {
	m := map[string]LeftAlone{}
	if e.Blobs != nil {
		if b, ok, err := e.Blobs.Load(leftAloneBlob); err == nil && ok {
			_ = json.Unmarshal(b, &m)
		}
	} else if e.leftAloneMem != nil {
		for k, v := range e.leftAloneMem {
			m[k] = v
		}
	}
	return m
}

func (e *Engine) saveLeftAlone(m map[string]LeftAlone) {
	if e.Blobs != nil {
		if b, err := json.Marshal(m); err == nil {
			_ = e.Blobs.Save(leftAloneBlob, b)
		}
		return
	}
	e.leftAloneMem = m
}

func (e *Engine) noteLeftAlone(path string, size, mod int64) {
	leftAloneMu.Lock()
	defer leftAloneMu.Unlock()
	m := e.loadLeftAlone()
	m[filepath.Clean(path)] = LeftAlone{Size: size, Mod: mod, At: e.Now()}
	e.saveLeftAlone(m)
}

// ReencodeLeftAlone lists the files Tdarr left alone that are still as they
// were (records for files that changed or are gone are dropped).
func (e *Engine) ReencodeLeftAlone() map[string]LeftAlone {
	leftAloneMu.Lock()
	defer leftAloneMu.Unlock()
	m := e.loadLeftAlone()
	changed := false
	for p, r := range m {
		fi, err := os.Stat(p)
		if err != nil || fi.Size() != r.Size || fi.ModTime().UnixNano() != r.Mod {
			delete(m, p)
			changed = true
		}
	}
	if changed {
		e.saveLeftAlone(m)
	}
	return m
}

// ForgetLeftAlone lets these files be sent to Tdarr again (after the flow was
// changed, say).
func (e *Engine) ForgetLeftAlone(paths []string) {
	leftAloneMu.Lock()
	defer leftAloneMu.Unlock()
	m := e.loadLeftAlone()
	for _, p := range paths {
		delete(m, filepath.Clean(p))
	}
	e.saveLeftAlone(m)
}

// leftAloneNow says whether the file is recorded as left alone and unchanged.
func (e *Engine) leftAloneNow(path string, size, mod int64) (LeftAlone, bool) {
	leftAloneMu.Lock()
	defer leftAloneMu.Unlock()
	r, ok := e.loadLeftAlone()[filepath.Clean(path)]
	return r, ok && r.Size == size && r.Mod == mod
}
