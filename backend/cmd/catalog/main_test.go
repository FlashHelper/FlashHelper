package main

import (
	"os"
	"strings"
	"testing"
)

func TestDecodeCatalog(t *testing.T) {
	valid := `{"code":"H2","campus":"donghoa","name":"Tòa H2","latitude":10.880698,"longitude":106.805107,"active":false}`
	entries, err := decodeCatalog(strings.NewReader(`{"locations":[` + valid + `]}`))
	if err != nil || len(entries) != 1 || entries[0].Active || entries[0].Position.Latitude != 10.880698 {
		t.Fatalf("decode: %+v %v", entries, err)
	}
	for _, body := range []string{
		`null`, `{}`, `{"locations":[]}`, `{"locations":[{}]}`, `{"locations":[` + valid + `,` + valid + `]}`,
		`{"locations":[` + strings.Replace(valid, `"latitude":10.880698,`, "", 1) + `]}`,
		`{"locations":[` + strings.Replace(valid, `"active":false`, `"active":null`, 1) + `]}`,
		`{"locations":[` + strings.Replace(valid, `"donghoa"`, `"ly_thuong_kiet"`, 1) + `]}`,
		`{"locations":[` + strings.Replace(valid, `"active":false`, `"active":true,"id":1`, 1) + `]}`,
		`{"locations":[` + valid + `]} {}`,
	} {
		if _, err := decodeCatalog(strings.NewReader(body)); err == nil {
			t.Fatalf("accepted invalid catalog %s", body)
		}
	}
	f, err := os.Open("../../data/locations.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	entries, err = decodeCatalog(f)
	if err != nil || len(entries) == 0 {
		t.Fatalf("repository catalog: %v", err)
	}
}
