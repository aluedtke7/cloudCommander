package secret

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Some keychains limit the size of an entry. The data is therefore split. The
// entry "head" says which of two sets of chunks is valid, so an interrupted
// save leaves the old data intact.
type head struct {
	Set    int `json:"set"`
	Chunks int `json:"chunks"`
}

func chunkName(set, i int) string { return fmt.Sprintf("%d-%d", set, i) }

func loadHead(get func(string) (string, bool, error)) (h head, found bool, err error) {
	value, found, err := get("head")
	if err != nil || !found {
		return head{}, false, err
	}
	if json.Unmarshal([]byte(value), &h) != nil {
		return head{}, false, errors.New("the entry is damaged")
	}
	return h, true, nil
}

func loadChunks(get func(string) (string, bool, error)) ([]byte, error) {
	h, found, err := loadHead(get)
	if err != nil || !found {
		return nil, err
	}
	var b strings.Builder
	for i := range h.Chunks {
		chunk, found, err := get(chunkName(h.Set, i))
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, errors.New("the entry is incomplete")
		}
		b.WriteString(chunk)
	}
	data, err := base64.StdEncoding.DecodeString(b.String())
	if err != nil {
		return nil, errors.New("the entry is damaged")
	}
	return data, nil
}

func saveChunks(data []byte, size int, get func(string) (string, bool, error), set func(name, value string) error,
	remove func(name string) error,
) error {
	old, _, err := loadHead(get)
	if err != nil {
		return err
	}
	next := head{Set: 1 - old.Set}
	for text := base64.StdEncoding.EncodeToString(data); text != ""; next.Chunks++ {
		n := min(size, len(text))
		if err := set(chunkName(next.Set, next.Chunks), text[:n]); err != nil {
			return err
		}
		text = text[n:]
	}
	value, err := json.Marshal(next)
	if err != nil {
		return err
	}
	if err := set("head", string(value)); err != nil {
		return err
	}
	// Best effort, the old chunks are no longer used.
	for i := range old.Chunks {
		_ = remove(chunkName(old.Set, i))
	}
	return nil
}
