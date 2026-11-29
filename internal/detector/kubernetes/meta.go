package kubernetes

import (
	"strings"
)

type TypeMeta struct {
	APIVersion string
	Kind       string
}

func (t TypeMeta) ParseGroup() (group, version string) {
	parts := strings.SplitN(t.APIVersion, "/", 2)
	if len(parts) == 2 {
		return parts[0], parts[1]
	}
	return "", parts[0]
}

func (t TypeMeta) HasDottedGroup() bool {
	group, _ := t.ParseGroup()
	return strings.Contains(group, ".")
}

func ExtractAllTypeMeta(content string) []TypeMeta {
	docs := splitYAMLDocuments(content)
	var metas []TypeMeta
	for _, doc := range docs {
		if m, ok := extractTypeMeta(doc); ok {
			metas = append(metas, m)
		}
	}
	return metas
}

func splitYAMLDocuments(content string) []string {
	var docs []string
	var current strings.Builder

	for _, line := range strings.Split(content, "\n") {
		if strings.TrimSpace(line) == "---" {
			if current.Len() > 0 {
				docs = append(docs, current.String())
				current.Reset()
			}
			continue
		}
		current.WriteString(line)
		current.WriteByte('\n')
	}
	if current.Len() > 0 {
		docs = append(docs, current.String())
	}
	return docs
}

func extractTypeMeta(doc string) (TypeMeta, bool) {
	var meta TypeMeta
	for _, line := range strings.Split(doc, "\n") {
		trimmed := strings.TrimSpace(line)

		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if line != trimmed && strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			continue
		}

		if strings.HasPrefix(trimmed, "apiVersion:") {
			meta.APIVersion = strings.TrimSpace(strings.TrimPrefix(trimmed, "apiVersion:"))
			meta.APIVersion = unquote(meta.APIVersion)
		} else if strings.HasPrefix(trimmed, "kind:") {
			meta.Kind = strings.TrimSpace(strings.TrimPrefix(trimmed, "kind:"))
			meta.Kind = unquote(meta.Kind)
		}

		if meta.APIVersion != "" && meta.Kind != "" {
			return meta, true
		}
	}
	return meta, false
}

func unquote(s string) string {
	if len(s) >= 2 {
		if (s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'') {
			return s[1 : len(s)-1]
		}
	}
	return s
}

func HasModeline(content string) bool {
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "# yaml-language-server: $schema=") {
			return true
		}
	}
	return false
}
