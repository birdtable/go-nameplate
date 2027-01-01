package nameplate_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/go-nameplate"
)

const whole = `{
  "parts": [
    {"name": "demo", "title": "Demo", "identifier": "com.example.demo"},
    {"name": "demo-engine", "title": "Demo Engine", "identifier": "com.example.demo.engine"}
  ],
  "drawing": "mark/demo.svg",
  "windows": {"company": "Example Company", "copyright": "(c) Example Company", "picture": true},
  "linux": {"comment": "Shows a demo", "categories": ["Utility"]}
}`

func TestParseReadsEveryField(t *testing.T) {
	t.Parallel()
	got, err := nameplate.Parse([]byte(whole))
	want := nameplate.Nameplate{
		Parts: []nameplate.Part{
			{Name: "demo", Title: "Demo", Identifier: "com.example.demo"},
			{Name: "demo-engine", Title: "Demo Engine", Identifier: "com.example.demo.engine"},
		},
		Drawing: "mark/demo.svg",
		Linux:   nameplate.Linux{Comment: "Shows a demo", Categories: []string{"Utility"}},
		Windows: nameplate.Windows{Company: "Example Company", Copyright: "(c) Example Company", Picture: true},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Parse = %+v, %v, want %+v", got, err, want)
	}
}

// What it costs when this fails: a build packs files under names that are no
// file names, or two parts overwrite each other.
func TestParseRefusesWhatCannotBePacked(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]struct{ old, new, says string }{
		"an unknown field":            {`"drawing"`, `"window": 1, "drawing"`, "unknown field"},
		"more after the object":       {`["Utility"]}` + "\n}", `["Utility"]}` + "\n} {}", "more after"},
		"no part":                     {whole, `{"parts": [], "drawing": "a.svg"}`, "there is none"},
		"no name":                     {`"name": "demo",`, ``, "name to type"},
		"a name with a slash":         {`"name": "demo",`, `"name": "a/demo",`, "name to type"},
		"a name that starts with '-'": {`"name": "demo",`, `"name": "-demo",`, "name to type"},
		"a name that ends in '.'":     {`"name": "demo",`, `"name": "demo.",`, "name to type"},
		"a name that ends in .exe":    {`"name": "demo",`, `"name": "demo.EXE",`, "name to type"},
		"a name Windows reserves":     {`"name": "demo",`, `"name": "con",`, "name to type"},
		"a name too long":             {`"name": "demo",`, `"name": "` + strings.Repeat("a", 201) + `",`, "name to type"},
		"a title Windows reserves":    {`"title": "Demo",`, `"title": "Lpt1.txt",`, "file's name"},
		"a title with a superscript":  {`"title": "Demo",`, `"title": "COM¹",`, "file's name"},
		"no title":                    {`"title": "Demo",`, ``, "file's name"},
		"a title that climbs":         {`"title": "Demo",`, `"title": "..",`, "file's name"},
		"a title with a slash":        {`"title": "Demo",`, `"title": "a/Demo",`, "file's name"},
		"a title with a line break":   {`"title": "Demo",`, `"title": "De\nmo",`, "file's name"},
		"a title too long":            {`"title": "Demo",`, `"title": "` + strings.Repeat("a", 201) + `",`, "file's name"},
		"a bare identifier":           {`"com.example.demo"`, `"demo"`, "com.example.program"},
		"a shared name":               {`"demo-engine"`, `"DEMO"`, "another part has the name"},
		"a shared title":              {`"Demo Engine"`, `"demo"`, "another part has the title"},
		"a shared identifier":         {`"com.example.demo.engine"`, `"com.example.demo"`, "another part has the identifier"},
		"no drawing":                  {`"mark/demo.svg"`, `""`, "drawing"},
		"a drawing outside":           {`"mark/demo.svg"`, `"../demo.svg"`, "drawing"},
		"a drawing from the root":     {`"mark/demo.svg"`, `"/demo.svg"`, "drawing"},
		"a drawing with a drive":      {`"mark/demo.svg"`, `"C:/demo.svg"`, "drawing"},
		"a comment of two lines":      {`"Shows a demo"`, `"Shows\nExec=x"`, "linux.comment"},
		"a category with ';'":         {`["Utility"]`, `["Utility;Game"]`, "linux.categories"},
		"a company of two lines":      {`"Example Company",`, `"Example\nCompany",`, "windows.company"},
		"a copyright too long":        {`"(c) Example Company"`, `"` + strings.Repeat("a", 257) + `"`, "windows.copyright"},
	} {
		data := strings.Replace(whole, change.old, change.new, 1)
		if data == whole {
			t.Errorf("%s: the change did not apply", name)
			continue
		}
		got, err := nameplate.Parse([]byte(data))
		if err == nil || !strings.Contains(err.Error(), change.says) || !reflect.DeepEqual(got, nameplate.Nameplate{}) {
			t.Errorf("%s: Parse = %+v, %v, want an error that says %q", name, got, err, change.says)
		}
	}
}
