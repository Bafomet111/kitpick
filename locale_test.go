package main

import (
	"slices"
	"strings"
	"testing"
)

func TestLanguageSelection(t *testing.T) {
	previous := russian
	t.Cleanup(func() { russian = previous })
	for _, tc := range []struct {
		all, messages, lang string
		flags               []string
		wantRU              bool
	}{
		{"", "", "", nil, false},
		{"", "", "ru_RU.UTF-8", nil, true},
		{"", "ru", "en_US", nil, true},
		{"C", "ru", "ru", nil, false},
		{"", "fr_FR", "ru", nil, false},
		{"ru-RU", "", "", []string{"--lang=en"}, false},
		{"en_US.UTF-8", "", "", []string{"--lang", "ru"}, true},
	} {
		t.Setenv("LC_ALL", tc.all)
		t.Setenv("LC_MESSAGES", tc.messages)
		t.Setenv("LANG", tc.lang)
		args, err := globalOptions(append([]string{"tui"}, tc.flags...))
		if err != nil || !slices.Equal(args, []string{"tui"}) || russian != tc.wantRU {
			t.Fatalf("%+v: %v %v %v", tc, args, err, russian)
		}
		menu := menu{width: 90, height: 20}
		_, err = parse([]string{"list", "--bad"})
		if err == nil || strings.Contains(err.Error(), "Недопустимый") != tc.wantRU || strings.Contains(helpText(), "управление") != tc.wantRU || strings.Contains(menu.View(), "Пакеты") != tc.wantRU {
			t.Fatalf("inconsistent language for %+v", tc)
		}
	}
}

func TestLanguageArguments(t *testing.T) {
	previous := russian
	t.Cleanup(func() { russian = previous })
	for _, args := range [][]string{{"--lang"}, {"--lang="}, {"list", "--lang", "fr"}} {
		if _, err := globalOptions(args); err == nil {
			t.Fatalf("accepted %v", args)
		}
	}
	args, err := globalOptions([]string{"--lang", "ru", "list", "--", "--lang=en"})
	if err != nil || !russian || !slices.Equal(args, []string{"list", "--", "--lang=en"}) {
		t.Fatal(args, err)
	}
}
