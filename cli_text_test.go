package main

import (
	"strings"
	"testing"
)

func TestZdicResultTextReadable(t *testing.T) {
	res := &result{
		Word: "汉", Found: true, URL: "https://zdic.net/hans/汉", Pinyin: "hàn", Zhuyin: "ㄏㄢˋ",
		Meta:        []metaPair{{"拼音", "hàn"}, {"部首", "氵"}, {"总笔画", "5"}, {"五笔", "icy"}},
		Definitions: []string{"第一条释义", "第二条", "第三条", "第四条", "第五条", "第六条", "第七条"},
	}
	s := zdicResultText(res, "zh-CN")
	if !strings.HasPrefix(s, "汉  hàn  ㄏㄢˋ") || !strings.Contains(s, "部首 氵") {
		t.Fatalf("unexpected header/meta: %s", s)
	}
	if strings.Contains(s, "五笔") {
		t.Fatalf("encoding trivia should be omitted from default text: %s", s)
	}
	if strings.Contains(s, "7. 第七条") || !strings.Contains(s, "共 7 条释义") {
		t.Fatalf("expected max 6 definitions + count line: %s", s)
	}
	if strings.Count(s, "https://zdic.net/hans/") != 1 || strings.Count(s, "1. 第一条释义") != 1 {
		t.Fatalf("content duplicated or missing: %s", s)
	}

	nf := zdicResultText(&result{Word: "xyz", Found: false, URL: "https://zdic.net/x", Suggestions: []string{"汉"}}, "zh-CN")
	if !strings.Contains(nf, "xyz") || strings.Contains(nf, "https://zdic.net/x\nhttps") {
		t.Fatalf("not-found text broken: %s", nf)
	}
}
