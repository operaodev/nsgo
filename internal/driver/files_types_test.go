package driver

import (
	"slices"
	"testing"
)

func TestMIMETypesWithExtensions(t *testing.T) {
	for _, test := range []struct {
		name  string
		types []string
		want  []string
		any   bool
	}{
		{name: "none", any: true},
		{name: "an extension", types: []string{".CSV"}, want: []string{"text/csv", ".csv"}},
		{name: "a media type", types: []string{"text/csv"}, want: []string{"text/csv", ".csv"}},
		{name: "one extension of a type", types: []string{".txt"}, want: []string{"text/plain", ".txt"}},
		{name: "a type with several", types: []string{"text/javascript"}, want: []string{"text/javascript", ".js", ".mjs"}},
		{name: "a family", types: []string{"image/*"}, want: []string{"image/*"}},
		{name: "a type without extensions", types: []string{"application/x-nsgo-own"}, want: []string{"application/x-nsgo-own"}},
		{name: "an extension without a type", types: []string{".csv", ".nsgo-own"}, any: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, any := FilesRequest{Types: test.types}.MIMETypesWithExtensions()
			if !slices.Equal(got, test.want) || any != test.any {
				t.Errorf("%v: got %v, %v, want %v, %v", test.types, got, any, test.want, test.any)
			}
		})
	}
}
