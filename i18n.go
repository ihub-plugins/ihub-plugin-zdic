package main

import (
	"embed"
	"encoding/json"
	"strings"

	kit "ihub-plugin-zdic/kit"
)

//go:embed locales/en.json locales/zh-CN.json
var localeFS embed.FS

var catalogs = loadCatalogs()

func loadCatalogs() map[string]map[string]string {
	out := map[string]map[string]string{}
	for _, code := range []string{"en", "zh-CN"} {
		m := map[string]string{}
		if b, err := localeFS.ReadFile("locales/" + code + ".json"); err == nil {
			_ = json.Unmarshal(b, &m)
		}
		out[code] = m
	}
	return out
}

func tr(locale, key string, vars map[string]string) string {
	table := catalogs["en"]
	if kit.IsZh(locale) {
		table = catalogs["zh-CN"]
	}
	s, ok := table[key]
	if !ok {
		s, ok = catalogs["en"][key]
	}
	if !ok {
		s = key
	}
	for k, v := range vars {
		s = strings.ReplaceAll(s, "{"+k+"}", v)
	}
	return s
}
