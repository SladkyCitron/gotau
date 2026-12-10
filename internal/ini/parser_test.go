package ini_test

import (
	"testing"

	"github.com/SladkyCitron/gotau/internal/ini"
	"github.com/stretchr/testify/assert"
)

func TestParseFullDocument(t *testing.T) {
	data := []byte(`
; This is a comment
  foo=42

[section]
bar  =39
baz=  hello world
quotes = "some \"quotes\""

[ unparseable ]
Some unparseable INI data
; Another comment
Without key-value pairs
`)
	want := &ini.Document{
		Sections: []ini.Section{
			{Name: "", Entries: []ini.Entry{
				{Key: "foo", Value: "42"},
			}, Raw: ""},
			{Name: "section", Entries: []ini.Entry{
				{Key: "bar", Value: "39"},
				{Key: "baz", Value: "hello world"},
				{Key: "quotes", Value: `some "quotes"`},
			}, Raw: ""},
			{Name: "unparseable", Raw: `Some unparseable INI data
Without key-value pairs
`},
		},
	}

	got, err := ini.Parse(data, ini.ParseOptions{
		CommentPrefix:             ";",
		UnparseableSections:       []string{"unparseable"},
		UnescapeValueDoubleQuotes: true,
	})
	assert.NoError(t, err)

	assert.Equal(t, want, got)
}

func TestParse(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		opts ini.ParseOptions
		want *ini.Document
	}{
		{
			name: "empty input creates the default section",
			want: &ini.Document{Sections: []ini.Section{{Name: "", Entries: []ini.Entry{}, Raw: ""}}},
		},
		{
			name: "values may be empty or contain equals signs",
			data: []byte("empty=\nexpression=a=b=c"),
			want: &ini.Document{
				Sections: []ini.Section{{
					Name: "",
					Entries: []ini.Entry{
						{Key: "empty", Value: ""},
						{Key: "expression", Value: "a=b=c"},
					},
				}},
			},
		},
		{
			name: "whitespace and comments are ignored",
			data: []byte(" \t ; comment\r\n\t[ section ] \r\n key \t = \t value \r\n"),
			opts: ini.ParseOptions{CommentPrefix: ";"},
			want: &ini.Document{
				Sections: []ini.Section{
					{Name: "", Entries: []ini.Entry{}},
					{Name: "section", Entries: []ini.Entry{{Key: "key", Value: "value"}}},
				},
			},
		},
		{
			name: "comment prefix can be changed",
			data: []byte("# comment\nkey=value"),
			opts: ini.ParseOptions{CommentPrefix: "#"},
			want: &ini.Document{
				Sections: []ini.Section{{
					Name:    "",
					Entries: []ini.Entry{{Key: "key", Value: "value"}},
				}},
			},
		},
		{
			name: "quoted values retain escapes when unescaping is disabled",
			data: []byte(`value = "a \"quoted\" value"`),
			want: &ini.Document{
				Sections: []ini.Section{{
					Name:    "",
					Entries: []ini.Entry{{Key: "value", Value: `a \"quoted\" value`}},
				}},
			},
		},
		{
			name: "unparseable section preserves non-entry lines",
			data: []byte("[raw]\r\n first line \r\nsecond line\r\n"),
			opts: ini.ParseOptions{UnparseableSections: []string{"raw"}},
			want: &ini.Document{
				Sections: []ini.Section{
					{Name: "", Entries: []ini.Entry{}},
					{Name: "raw", Raw: " first line \nsecond line\n"},
				},
			},
		},
		{
			name: "quoted values are preserved when requested",
			data: []byte(`value = "quoted value"`),
			opts: ini.ParseOptions{PreserveQuotes: true},
			want: &ini.Document{
				Sections: []ini.Section{{
					Name:    "",
					Entries: []ini.Entry{{Key: "value", Value: `"quoted value"`}},
				}},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ini.Parse(tt.data, tt.opts)
			assert.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestParseDefaultOptions(t *testing.T) {
	got, err := ini.Parse([]byte("; comment\nkey=value"))
	assert.NoError(t, err)
	assert.Equal(t, []ini.Entry{{Key: "key", Value: "value"}}, got.GetDefaultSection().Entries)
}

func TestParsePreserveValueWhitespace(t *testing.T) {
	got, err := ini.Parse([]byte("key =  value  \nquoted = \"  text  \""), ini.ParseOptions{
		PreserveValueWhitespace: true,
	})

	assert.NoError(t, err)
	assert.Equal(t, []ini.Entry{
		{Key: "key", Value: "  value"},
		{Key: "quoted", Value: "  text  "},
	}, got.GetDefaultSection().Entries)
}

func TestParsePanicsWithMultipleOptions(t *testing.T) {
	assert.PanicsWithValue(t, "ini.Parse: only one ParseOptions argument is allowed", func() {
		_, _ = ini.Parse(nil, ini.ParseOptions{}, ini.ParseOptions{})
	})
}

func TestParseErrors(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		opts ini.ParseOptions
		want string
	}{
		{
			name: "invalid entry format",
			data: []byte("not an entry"),
			want: "1:1: invalid entry format",
		},
		{
			name: "unterminated section",
			data: []byte("[section"),
			want: "1:1: unterminated section declaration",
		},
		{
			name: "empty section name",
			data: []byte("[]"),
			want: "1:2: empty section name",
		},
		{
			name: "invalid section name",
			data: []byte("[nested[section]]"),
			want: "1:1: invalid section name",
		},
		{
			name: "empty key",
			data: []byte("=value"),
			want: "1:1: empty key",
		},
		{
			name: "unterminated quoted value",
			data: []byte(`key = "value`),
			want: "1:7: unterminated quoted value",
		},
		{
			name: "invalid quoted string",
			data: []byte(`key = "\q"`),
			opts: ini.ParseOptions{UnescapeValueDoubleQuotes: true},
			want: `1:7: invalid quoted string: invalid syntax`,
		},
		{
			name: "line and column are reported after skipped lines",
			data: []byte("; comment\n\nbroken"),
			opts: ini.ParseOptions{CommentPrefix: ";"},
			want: "3:1: invalid entry format",
		},
		{
			name: "empty comment prefix disables comments",
			data: []byte("; comment"),
			opts: ini.ParseOptions{},
			want: "1:1: invalid entry format",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := ini.Parse(tt.data, tt.opts)
			if assert.Error(t, err) {
				assert.Equal(t, tt.want, err.Error())
			}
		})
	}
}

func TestDocument_HasSection(t *testing.T) {
	doc := &ini.Document{Sections: []ini.Section{
		{Name: "section1"},
		{Name: "section2"},
	},
	}

	assert.True(t, doc.HasSection("section1"))
	assert.True(t, doc.HasSection("section2"))
	assert.False(t, doc.HasSection("nonexistent"))
}

func TestDocument_GetSection(t *testing.T) {
	doc := &ini.Document{Sections: []ini.Section{
		{Name: "section1"},
		{Name: "section2"},
	},
	}

	assert.NotNil(t, doc.GetSection("section1"))
	assert.NotNil(t, doc.GetSection("section2"))
	assert.Nil(t, doc.GetSection("nonexistent"))
}

func TestDocument_GetDefaultSection(t *testing.T) {
	doc := &ini.Document{Sections: []ini.Section{
		{Name: ""},
		{Name: "section1"},
	},
	}

	defaultSection := doc.GetDefaultSection()
	assert.NotNil(t, defaultSection)
	assert.Equal(t, "", defaultSection.Name)
}

func TestSection_Get(t *testing.T) {
	section := &ini.Section{Name: "section1", Entries: []ini.Entry{
		{Key: "key1", Value: "value1"},
		{Key: "key2", Value: "value2"},
	}}

	entry := section.Get("key1")
	assert.NotNil(t, entry)
	assert.Equal(t, "value1", entry.Value)

	entry = section.Get("key2")
	assert.NotNil(t, entry)
	assert.Equal(t, "value2", entry.Value)

	entry = section.Get("nonexistent")
	assert.Nil(t, entry)
}

func TestSection_Has(t *testing.T) {
	section := &ini.Section{Name: "section1", Entries: []ini.Entry{
		{Key: "key1", Value: "value1"},
		{Key: "key2", Value: "value2"},
	}}

	assert.True(t, section.Has("key1"))
	assert.True(t, section.Has("key2"))
	assert.False(t, section.Has("nonexistent"))
}

func FuzzParse(f *testing.F) {
	for _, seed := range []string{
		"",
		"key=value",
		"[section]\nkey=value\n",
		"; comment\nkey = \"value\"\n",
		"[raw]\r\n first line \r\nsecond line\r\n",
		"[section",
		"[]",
		"[nested[section]]",
		"=value",
		"key = \"unterminated",
		"key = \"\\q\"",
	} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, data string) {
		doc, err := ini.Parse([]byte(data), ini.ParseOptions{
			CommentPrefix:             ";",
			UnparseableSections:       []string{"raw"},
			UnescapeValueDoubleQuotes: true,
		})
		if err != nil {
			return
		}

		if doc == nil {
			t.Fatal("Parse returned a nil document without an error")
		}
		if len(doc.Sections) == 0 {
			t.Fatal("Parse returned a document without a default section")
		}
		if doc.GetDefaultSection() == nil {
			t.Fatal("Parse returned a document without a default section")
		}
	})
}

func BenchmarkParse(b *testing.B) {
	data := []byte(`
; This is a comment
  foo=42

[section]
bar  =39
baz=  hello world
quotes = "some \"quotes\""

[ unparseable ]
Some unparseable INI data
; Another comment
Without key-value pairs
`)
	opts := ini.ParseOptions{
		CommentPrefix:             ";",
		UnparseableSections:       []string{"unparseable"},
		UnescapeValueDoubleQuotes: true,
	}

	b.ReportAllocs()
	b.SetBytes(int64(len(data)))
	b.ResetTimer()

	for b.Loop() {
		_, err := ini.Parse(data, opts)
		if err != nil {
			b.Fatal(err)
		}
	}
}
