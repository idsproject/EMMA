package manifest

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/idsproject/emma/internal/data"
	rec "github.com/idsproject/emma/internal/records/search"
	uploadview "github.com/idsproject/emma/internal/views/upload"
)

func jsonTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.UTC().Format("2006-01-02T15:04:05.000Z")
}

// ManifestJSON is manifest/_details.json.jbuilder: the columns, the item
// counts, the owner and the index URL.
func ManifestJSON(r *Row, user *data.User, baseURL string) *rec.Map {
	var uid any
	if r.M.UserID != nil {
		uid = *r.M.UserID
	}
	c := r.Counts
	return rec.NewMap().
		Set("created_at", jsonTime(r.M.CreatedAt)).Set("id", r.ID()).Set("name", strPtr(r.M.Name)).
		Set("updated_at", jsonTime(r.M.UpdatedAt)).Set("user_id", uid).
		Set("item_count", c.Active).Set("saved_item_count", c.Saved).Set("pending_item_count", c.Pending).
		Set("completed_item_count", c.Completed).Set("unsaved_item_count", c.Unsaved).
		Set("never_saved_item_count", c.NeverSaved).Set("incomplete_item_count", c.Incomplete).
		Set("to_delete_item_count", c.ToDelete).Set("user", uploadview.UserJSON(user)).
		Set("url", baseURL+"/manifest.json")
}

// RecordJSON is Manifest#as_json (id, name, user_id, created_at,
// updated_at), the create/update/cancel response.
func RecordJSON(m *data.Manifest) *rec.Map {
	var uid any
	if m.UserID != nil {
		uid = *m.UserID
	}
	return rec.NewMap().Set("id", data.ManifestID(m)).Set("name", strPtr(m.Name)).Set("user_id", uid).
		Set("created_at", jsonTime(m.CreatedAt)).Set("updated_at", jsonTime(m.UpdatedAt))
}

func strPtr(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

func xmlEscape(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(s)
}

func xmlTime(t time.Time) string { return t.UTC().Format("2006-01-02 15:04:05 UTC") }

// ManifestXML is manifest/_details.xml.builder for one manifest.
func ManifestXML(m *data.Manifest) string {
	var b strings.Builder
	b.WriteString(`<manifest id="` + xmlEscape(data.ManifestID(m)) + "\">\n")
	if m.Name != nil {
		b.WriteString("  <name>" + xmlEscape(*m.Name) + "</name>\n")
	}
	if m.UserID != nil {
		b.WriteString("  <user_id>" + itoa(int(*m.UserID)) + "</user_id>\n")
	}
	b.WriteString("  <created_at>" + xmlTime(m.CreatedAt) + "</created_at>\n")
	b.WriteString("  <updated_at>" + xmlTime(m.UpdatedAt) + "</updated_at>\n")
	b.WriteString("</manifest>\n")
	return b.String()
}

// ManifestsXML is manifest/index.xml.builder (count present for lists).
func ManifestsXML(list []*data.Manifest, count bool, now time.Time) string {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<manifests>\n")
	b.WriteString("  <timestamp>" + now.Format(time.RFC3339) + "</timestamp>\n")
	if count {
		b.WriteString("  <count>" + itoa(len(list)) + "</count>\n")
	}
	for _, m := range list {
		b.WriteString(ManifestXML(m))
	}
	b.WriteString("</manifests>\n")
	return b.String()
}

// ItemsJSON is index_values for manifest items:
// {items: {properties: {total, limit, links}, list: [...]}}.
func ItemsJSON(list []any, total int) *rec.Map {
	if list == nil {
		list = []any{}
	}
	return rec.NewMap().Set("items", rec.NewMap().
		Set("properties", rec.NewMap().Set("total", total).Set("limit", nil).Set("links", nil)).
		Set("list", list))
}

// xmlValue converts a JSON field value for rec.MakeXML.
func xmlValue(v any) any {
	switch x := v.(type) {
	case int64:
		return int(x)
	case string:
		if t, err := time.Parse("2006-01-02T15:04:05.000Z", x); err == nil {
			return xmlTime(t)
		}
		return x
	case json.RawMessage:
		var m any
		dec := json.NewDecoder(strings.NewReader(string(x)))
		dec.UseNumber()
		if dec.Decode(&m) != nil {
			return nil
		}
		return xmlValue(ordered2(x, m))
	case *rec.Map:
		out := rec.NewMap()
		for _, k := range x.Keys() {
			e, _ := x.Get(k)
			out.Set(k, xmlValue(e))
		}
		return out
	case json.Number:
		return x.String()
	}
	return v
}

// ordered2 rebuilds a decoded JSON object as an ordered map.
func ordered2(raw json.RawMessage, v any) any {
	if _, ok := v.(map[string]any); !ok {
		return v
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	if _, err := dec.Token(); err != nil {
		return v
	}
	out := rec.NewMap()
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return v
		}
		k, _ := tok.(string)
		var sub json.RawMessage
		if err := dec.Decode(&sub); err != nil {
			return v
		}
		var sv any
		_ = json.Unmarshal(sub, &sv)
		out.Set(k, ordered2(sub, sv))
	}
	return out
}

// ItemXML converts an item's show values for XML.
func ItemXML(m *rec.Map) *rec.Map {
	v, _ := xmlValue(m).(*rec.Map)
	return v
}
