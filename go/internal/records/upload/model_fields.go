package upload

import "github.com/idsproject/emma/internal/i18n"

// LoadRecordFields is Model.database_fields(model): every field of
// en.emma.record.<model> in configuration order (no display_fields
// adjustments), with the derived properties of Field::Property.
func LoadRecordFields(store *i18n.Store, model string) []*Field {
	path := "emma.record." + model
	record, _ := store.Lookup(path)
	rm, _ := record.(map[string]any)
	var out []*Field
	for _, name := range store.Keys(path) {
		base, ok := rm[name].(map[string]any)
		if !ok || !isField(base) {
			continue
		}
		out = append(out, newField(store, path+"."+name, name, base))
	}
	return out
}
