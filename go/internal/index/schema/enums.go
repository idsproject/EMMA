package schema

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/idsproject/emma/internal/i18n"
)

// Enumeration names under "en.emma.type.search" (config/locales/type/search.en.yml).
const (
	EnumDublinCoreFormat  = "DublinCoreFormat"
	EnumFormatFeature     = "FormatFeature"
	EnumRights            = "Rights"
	EnumDcmiType          = "DcmiType"
	EnumA11yFeature       = "A11yFeature"
	EnumA11yControl       = "A11yControl"
	EnumA11yHazard        = "A11yHazard"
	EnumA11yAPI           = "A11yAPI"
	EnumA11yAccessMode    = "A11yAccessMode"
	EnumA11ySufficient    = "A11ySufficient"
	EnumSourceType        = "SourceType"
	EnumRemediatedAspects = "RemediatedAspects"
	EnumTextQuality       = "TextQuality"
	EnumRemediationStatus = "RemediationStatus"
	EnumSeriesType        = "SeriesType"
	EnumSearchSort        = "SearchSort"
	EnumSearchGroup       = "SearchGroup"
	// EnumEmmaRepository is the set of "en.emma.repository" entries
	// (EmmaRepository::ENTRY: every past or present source repository).
	EnumEmmaRepository = "EmmaRepository"
)

var searchEnums = []string{
	EnumDublinCoreFormat, EnumFormatFeature, EnumRights, EnumDcmiType,
	EnumA11yFeature, EnumA11yControl, EnumA11yHazard, EnumA11yAPI,
	EnumA11yAccessMode, EnumA11ySufficient, EnumSourceType,
	EnumRemediatedAspects, EnumTextQuality, EnumRemediationStatus,
	EnumSeriesType, EnumSearchSort, EnumSearchGroup,
}

// Enums holds the valid values of each enumerated type, read from the
// locale files at startup (EnumType::SEARCH_TYPES and EmmaRepository).
type Enums struct {
	values map[string][]string
}

// LoadEnums reads the enumerations from the locale store. Keys starting
// with "_" (such as "_default") are configuration, not values.
func LoadEnums(store *i18n.Store) (*Enums, error) {
	e := &Enums{values: map[string][]string{}}
	for _, name := range searchEnums {
		vals, err := sectionKeys(store, "emma.type.search."+name)
		if err != nil {
			return nil, err
		}
		e.values[name] = vals
	}
	repos, err := sectionKeys(store, "emma.repository")
	if err != nil {
		return nil, err
	}
	e.values[EnumEmmaRepository] = repos
	return e, nil
}

// ErrLocaleSection is returned when an enumeration section is missing from
// the locale files.
var ErrLocaleSection = errors.New("locale section missing")

func sectionKeys(store *i18n.Store, key string) ([]string, error) {
	v, ok := store.Lookup(key)
	m, isMap := v.(map[string]any)
	if !ok || !isMap {
		return nil, fmt.Errorf("%w: %q", ErrLocaleSection, key)
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		if !strings.HasPrefix(k, "_") {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	return keys, nil
}

// NewEnums builds an Enums from explicit value lists (used by tests).
func NewEnums(values map[string][]string) *Enums {
	return &Enums{values: values}
}

// Valid reports whether value is a member of the named enumeration.
func (e *Enums) Valid(name, value string) bool {
	return slices.Contains(e.values[name], value)
}

// Values returns the sorted members of the named enumeration.
func (e *Enums) Values(name string) []string {
	return slices.Clone(e.values[name])
}
