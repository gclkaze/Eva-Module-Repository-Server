package utils

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	SortRelevance = "relevance"
	SortNewest    = "newest"
	SortMostUsed  = "most_used"

	DefaultPageSize = 20
	MaxPageSize     = 100
)

// SplitWords splits every value on whitespace, so a value like "json parser" becomes two words.
func SplitWords(values []string) []string {
	var words []string
	for _, v := range values {
		words = append(words, strings.Fields(v)...)
	}
	return words
}

const (
	matchTitle       = "modules.title LIKE ?"
	matchDescription = "modules.description LIKE ?"
	// a tag is the handle or a keyword label; EXISTS keeps a module from appearing twice
	matchTag = "(modules.repr LIKE ? OR EXISTS (SELECT 1 FROM module_keywords mk JOIN keywords k ON k.id = mk.keyword_id WHERE mk.module_id = modules.id AND k.label LIKE ?))"
)

// BuildSearchWhere returns a condition that holds only when EVERY word matches:
// name words in the title, description words in the description, tag words in the handle or in a keyword label,
// and free-text (q) words in any of these.
func BuildSearchWhere(nameWords, descrWords, tagWords, qWords []string) (string, []interface{}) {
	var conditions []string
	var args []interface{}
	for _, w := range qWords {
		conditions = append(conditions, "("+matchTitle+" OR "+matchTag+" OR "+matchDescription+")")
		args = append(args, "%"+w+"%", "%"+w+"%", "%"+w+"%", "%"+w+"%")
	}
	for _, w := range nameWords {
		conditions = append(conditions, matchTitle)
		args = append(args, "%"+w+"%")
	}
	for _, w := range descrWords {
		conditions = append(conditions, matchDescription)
		args = append(args, "%"+w+"%")
	}
	for _, w := range tagWords {
		conditions = append(conditions, matchTag)
		args = append(args, "%"+w+"%", "%"+w+"%")
	}
	return strings.Join(conditions, " AND "), args
}

// BuildSearchOrder returns the ORDER BY for a sort name from ParseSearchSort.
// relevance: title hits rank above tag hits, which rank above description hits (weights 100, 10, 1 per word).
// newest: the latest accepted release date. most_used: total downloads of all releases.
func BuildSearchOrder(sort string, words []string, acceptedStatusID uint) (string, []interface{}) {
	switch sort {
	case SortNewest:
		return fmt.Sprintf("(SELECT MAX(mr.released_at) FROM module_releases mr WHERE mr.module_id = modules.id AND mr.status_id = %d) DESC, modules.id DESC", acceptedStatusID), nil
	case SortMostUsed:
		return "(SELECT COALESCE(SUM(rs.download_count), 0) FROM release_statistics rs JOIN module_releases mr ON mr.id = rs.release_id WHERE mr.module_id = modules.id) DESC, modules.title ASC, modules.id ASC", nil
	}
	// per word: a title hit weighs 100, a tag hit (handle or keyword) 10, a description hit 1
	var hits []string
	var args []interface{}
	for _, w := range words {
		hits = append(hits, "(100 * ("+matchTitle+") + 10 * ("+matchTag+") + ("+matchDescription+"))")
		args = append(args, "%"+w+"%", "%"+w+"%", "%"+w+"%", "%"+w+"%")
	}
	if len(hits) == 0 {
		return "modules.title ASC, modules.id ASC", nil
	}
	return "(" + strings.Join(hits, " + ") + ") DESC, modules.title ASC, modules.id ASC", args
}

// ParseSearchSort answers the sort name; empty means relevance.
func ParseSearchSort(s string) (string, error) {
	switch s {
	case "", SortRelevance:
		return SortRelevance, nil
	case SortNewest, SortMostUsed:
		return s, nil
	}
	return "", fmt.Errorf("sort must be %s, %s or %s", SortRelevance, SortNewest, SortMostUsed)
}

// ParsePaging answers page (1-based, default 1) and pageSize (default 20, at most 100).
func ParsePaging(page, pageSize string) (int, int, error) {
	p, size := 1, DefaultPageSize
	if page != "" {
		n, err := strconv.Atoi(page)
		if err != nil || n < 1 {
			return 0, 0, fmt.Errorf("page must be a number, 1 or more")
		}
		p = n
	}
	if pageSize != "" {
		n, err := strconv.Atoi(pageSize)
		if err != nil || n < 1 || n > MaxPageSize {
			return 0, 0, fmt.Errorf("pageSize must be a number from 1 to %d", MaxPageSize)
		}
		size = n
	}
	return p, size, nil
}
