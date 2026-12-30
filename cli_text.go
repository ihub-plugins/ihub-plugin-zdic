package main

import (
	"fmt"
	"strings"
)

// cli_text.go renders a compact human-readable view alongside the HTTP JSON contract.

var zdicSkipMetaLabels = map[string]bool{
	"拼音": true, "注音": true, // already shown in the headline
	"统一码": true, "Unicode": true, "笔顺": true, "五笔": true, "仓颉": true,
	"郑码": true, "四角号码": true, "四角": true, "编码": true, "电码": true,
}

func zdicResultText(res *result, locale string) string {
	if res == nil {
		return ""
	}
	if !res.Found {
		lines := []string{tr(locale, "cli.not_found", map[string]string{"word": res.Word})}
		if len(res.Suggestions) > 0 {
			n := len(res.Suggestions)
			if n > 5 {
				n = 5
			}
			lines = append(lines, tr(locale, "cli.search_results", map[string]string{"items": strings.Join(res.Suggestions[:n], "、")}))
		}
		if res.URL != "" {
			lines = append(lines, tr(locale, "cli.try", map[string]string{"url": res.URL}))
		}
		return strings.Join(lines, "\n")
	}

	var b strings.Builder
	// Headline: 汉  hàn  ㄏㄢˋ
	head := []string{strings.TrimSpace(res.Word)}
	if p := strings.TrimSpace(res.Pinyin); p != "" && p != strings.TrimSpace(res.Word) {
		head = append(head, p)
	}
	if z := strings.TrimSpace(res.Zhuyin); z != "" && !strings.Contains(res.Pinyin, z) {
		head = append(head, z)
	}
	b.WriteString(strings.Join(head, "  ") + "\n")

	// Compact meta line (skip pinyin/zhuyin already in headline and encoding-only trivia).
	metaParts := []string{}
	for _, pair := range res.Meta {
		k, v := strings.TrimSpace(pair[0]), strings.TrimSpace(pair[1])
		if k == "" || v == "" || zdicSkipMetaLabels[k] {
			continue
		}
		metaParts = append(metaParts, k+" "+v)
		if len(metaParts) >= 5 {
			break
		}
	}
	if len(metaParts) > 0 {
		b.WriteString(strings.Join(metaParts, " · ") + "\n")
	}

	// Definitions: up to 6 concise numbered items, full list remains in --json.
	maxDefs := 6
	if len(res.Definitions) > 0 {
		heading := strings.TrimSpace(tr(locale, "cli.definitions", nil))
		if strings.HasSuffix(heading, ":") || strings.HasSuffix(heading, "：") {
			b.WriteString("\n" + heading + "\n")
		} else {
			b.WriteString("\n" + heading + "：\n")
		}
		n := len(res.Definitions)
		shown := n
		if shown > maxDefs {
			shown = maxDefs
		}
		for i := 0; i < shown; i++ {
			clean := strings.Join(strings.Fields(res.Definitions[i]), " ")
			b.WriteString(fmt.Sprintf("%d. %s\n", i+1, clean))
		}
		if n > shown {
			b.WriteString(tr(locale, "cli.text.more_defs", map[string]string{"count": fmt.Sprint(n)}) + "\n")
		}
	}

	if en := strings.TrimSpace(res.English); en != "" {
		b.WriteString(tr(locale, "cli.english", map[string]string{"text": strings.Join(strings.Fields(en), " ")}) + "\n")
	}
	if res.URL != "" {
		b.WriteString("\n" + res.URL + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}
