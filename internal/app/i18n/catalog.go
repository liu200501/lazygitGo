package i18n

import (
	"maps"
	"sync"
	"sync/atomic"
)

// catalogSet holds the localized catalogs while they are put together, keyed
// by language code and the English string the code writes. The English catalog
// is the code itself.
type catalogSet map[string]map[string]string

// catalogParts add the words of each file, in the order of the file names:
// a later file may correct, or keep, what an earlier one says.
var catalogParts []func(catalogSet)

// register adds a file's words. Call it from init, and build the words inside
// add: a map in a package variable would stay in memory for the whole run,
// in every language.
func register(add func(catalogSet)) { catalogParts = append(catalogParts, add) }

// loaded holds the catalogs asked for so far. The map in it is never written
// to, only replaced, so Tr reads it without a lock.
var (
	loading sync.Mutex
	loaded  atomic.Pointer[catalogSet]
)

// Catalog is every translation of one language, nil for English and unknown
// codes. It is put together the first time it is asked for, since a run rarely
// needs more than one of them. Do not change it.
func Catalog(lang string) map[string]string {
	if set := loaded.Load(); set != nil {
		if catalog, ok := (*set)[lang]; ok {
			return catalog
		}
	}
	if lang == DefaultLanguage || Normalize(lang) != lang {
		return nil
	}
	loading.Lock()
	defer loading.Unlock()
	if set := loaded.Load(); set != nil {
		if catalog, ok := (*set)[lang]; ok {
			return catalog
		}
	}
	// The other languages are garbage once this returns.
	catalog := buildCatalogs()[lang]
	storeCatalog(lang, catalog)
	return catalog
}

// buildCatalogs puts every language together.
func buildCatalogs() catalogSet {
	all := catalogSet{
		"zh-Hans": mergeStringMaps(zhHansPart1(), zhHansPart2(), zhHansPart3()),
		"zh-Hant": zhHant(),
		"ja":      japanese(),
		"ko":      {},
		"es":      spanish(),
		"fr":      french(),
	}
	for _, add := range catalogParts {
		add(all)
	}
	return all
}

// storeCatalog replaces the loaded set with one that has catalog in it, or
// lacks lang when catalog is nil. loading must be locked.
func storeCatalog(lang string, catalog map[string]string) {
	next := catalogSet{}
	if set := loaded.Load(); set != nil {
		next = maps.Clone(*set)
	}
	if catalog == nil {
		delete(next, lang)
	} else {
		next[lang] = catalog
	}
	loaded.Store(&next)
}

// StubCatalog gives tests a catalog of their own under lang until restore is
// called.
func StubCatalog(lang string, catalog map[string]string) (restore func()) {
	loading.Lock()
	defer loading.Unlock()
	var previous map[string]string
	if set := loaded.Load(); set != nil {
		previous = (*set)[lang]
	}
	storeCatalog(lang, catalog)
	return func() {
		loading.Lock()
		defer loading.Unlock()
		storeCatalog(lang, previous)
	}
}

func mergeStringMaps(parts ...map[string]string) map[string]string {
	merged := make(map[string]string)
	for _, part := range parts {
		maps.Copy(merged, part)
	}
	return merged
}
