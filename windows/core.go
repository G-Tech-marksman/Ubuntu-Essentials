package main

import (
	"bytes"
	"compress/gzip"
	"embed"
	"encoding/base64"
	"regexp"
	"strconv"
	"strings"
)

//go:embed scripts/*.sh
var fs embed.FS

type item struct{ group, file, name, desc string }

var catalog []item

func init() {
	b, _ := fs.ReadFile("scripts/ubuntu-assistant.sh")
	for _, m := range regexp.MustCompile(`(?m)^  "(.+?\.sh\|.*)"`).FindAllStringSubmatch(string(b), -1) {
		p := strings.SplitN(m[1], "|", 4)
		catalog = append(catalog, item{p[0], p[1], p[2], p[3]})
	}
}
func valid(h, u, p string) bool {
	n, e := strconv.Atoi(p)
	return e == nil && n > 0 && n <= 65535 && regexp.MustCompile(`^[0-9]{1,5}$`).MatchString(p) && regexp.MustCompile(`^[a-zA-Z0-9:][a-zA-Z0-9._:-]{0,252}$`).MatchString(h) && regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]{0,63}$`).MatchString(u)
}
func remote(i int) string {
	if i == -1 {
		return "hostname && id && uname -sr"
	}
	b, e := fs.ReadFile("scripts/" + catalog[i].file)
	if e != nil {
		panic(e)
	}
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	w.Write(b)
	w.Close()
	return `f=$(mktemp) || exit 1; trap 'rm -f "$f"' EXIT; printf %s '` + base64.StdEncoding.EncodeToString(buf.Bytes()) + `' | base64 -d | gzip -dc > "$f" && bash "$f"`
}
