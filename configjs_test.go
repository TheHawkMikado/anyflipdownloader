package main

import (
	"testing"
)

func TestGetPageCount(t *testing.T) {
	tests := []struct {
		name     string
		configjs string
		want     int
		wantErr  bool
	}{
		{name: "json style", configjs: `var bookConfig={"pageCount":"24","title":"x"}`, want: 24},
		{name: "assignment style", configjs: `bookConfig.totalPageCount=12;`, want: 12},
		{name: "missing", configjs: `var bookConfig={}`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := getPageCount(tt.configjs)
			if (err != nil) != tt.wantErr {
				t.Fatalf("getPageCount() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Errorf("getPageCount() = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestGetBookTitle(t *testing.T) {
	tests := []struct {
		name     string
		configjs string
		want     string
		wantErr  bool
	}{
		{name: "json style", configjs: `{"title":"My Great Book","pageCount":"3"}`, want: "My Great Book"},
		{name: "assignment style", configjs: `bookConfig.bookTitle="Another Book";`, want: "Another Book"},
		{name: "missing", configjs: `var bookConfig={}`, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := getBookTitle(tt.configjs)
			if (err != nil) != tt.wantErr {
				t.Fatalf("getBookTitle() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr && got != tt.want {
				t.Errorf("getBookTitle() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestGetPageFileNames(t *testing.T) {
	configjs := `{"fliphtml5_pages":[{"n":["../files/large/page1.jpg"]},{"n":["../files/large/page2.jpg"]}]}`
	got := getPageFileNames(configjs)
	want := []string{"../files/large/page1.jpg", "../files/large/page2.jpg"}
	if len(got) != len(want) {
		t.Fatalf("getPageFileNames() returned %d names, want %d: %v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("getPageFileNames()[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestGetPageFileNamesEmpty(t *testing.T) {
	if got := getPageFileNames(`var bookConfig={"pageCount":"3"}`); len(got) != 0 {
		t.Errorf("getPageFileNames() = %v, want empty", got)
	}
}
