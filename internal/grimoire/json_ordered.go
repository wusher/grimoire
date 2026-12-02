package grimoire

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// jsonObject is a JSON object that remembers key order, so rewriting a user's
// settings file does not reshuffle keys it never meant to touch. Values stay
// raw, so unrelated settings keep their own inner key order.
type jsonObject struct {
	keys   []string
	vals   map[string]json.RawMessage
	isNull bool
}

func newJSONObject() *jsonObject {
	return &jsonObject{vals: map[string]json.RawMessage{}}
}

func (o *jsonObject) len() int { return len(o.keys) }

func (o *jsonObject) get(key string) (json.RawMessage, bool) {
	raw, ok := o.vals[key]
	return raw, ok
}

// set replaces an existing key in place or appends a new one.
func (o *jsonObject) set(key string, raw json.RawMessage) {
	if _, ok := o.vals[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.vals[key] = raw
}

func (o *jsonObject) remove(key string) {
	if _, ok := o.vals[key]; !ok {
		return
	}
	delete(o.vals, key)
	for i, existing := range o.keys {
		if existing == key {
			o.keys = append(o.keys[:i], o.keys[i+1:]...)
			return
		}
	}
}

func (o *jsonObject) UnmarshalJSON(data []byte) error {
	o.keys, o.vals, o.isNull = nil, map[string]json.RawMessage{}, false
	if string(bytes.TrimSpace(data)) == "null" {
		o.isNull = true
		return nil
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	token, err := decoder.Token()
	if err != nil {
		return err
	}
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		return fmt.Errorf("not a JSON object")
	}
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return err
		}
		key, ok := keyToken.(string)
		if !ok {
			return fmt.Errorf("invalid object key")
		}
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil {
			return err
		}
		o.set(key, raw)
	}
	_, err = decoder.Token()
	return err
}

func (o *jsonObject) MarshalJSON() ([]byte, error) {
	var out bytes.Buffer
	out.WriteByte('{')
	for i, key := range o.keys {
		if i > 0 {
			out.WriteByte(',')
		}
		name, err := marshalLiteral(key)
		if err != nil {
			return nil, err
		}
		out.Write(name)
		out.WriteByte(':')
		out.Write(o.vals[key])
	}
	out.WriteByte('}')
	return out.Bytes(), nil
}

// marshalLiteral encodes value compactly without HTML escaping, so commands
// containing &, < and > stay literal.
func marshalLiteral(value any) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimRight(out.Bytes(), "\n"), nil
}

// marshalIndentLiteral is marshalLiteral with two-space indent and a final newline.
func marshalIndentLiteral(value any) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
