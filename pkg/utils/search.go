package utils

import "strings"

// SplitWords splits every value on whitespace, so a value like "json parser" becomes two words.
func SplitWords(values []string) []string {
	var words []string
	for _, v := range values {
		words = append(words, strings.Fields(v)...)
	}
	return words
}

// BuildSearchWhere returns a condition that holds only when EVERY word matches:
// name words in the title, description words in the description, tag words in the handle or in a keyword label.
// Keywords are checked with EXISTS, so a module never appears twice.
func BuildSearchWhere(nameWords, descrWords, tagWords []string) (string, []interface{}) {
	var conditions []string
	var args []interface{}
	for _, w := range nameWords {
		conditions = append(conditions, "modules.title LIKE ?")
		args = append(args, "%"+w+"%")
	}
	for _, w := range descrWords {
		conditions = append(conditions, "modules.description LIKE ?")
		args = append(args, "%"+w+"%")
	}
	for _, w := range tagWords {
		conditions = append(conditions, "(modules.repr LIKE ? OR EXISTS (SELECT 1 FROM module_keywords mk JOIN keywords k ON k.id = mk.keyword_id WHERE mk.module_id = modules.id AND k.label LIKE ?))")
		args = append(args, "%"+w+"%", "%"+w+"%")
	}
	return strings.Join(conditions, " AND "), args
}
