package main

import (
	"bytes"
	"os/exec"
	"strings"
	"testing"
)

func TestAll(t *testing.T) {
	if len(catalog) != 42 || !valid("example.org", "ubuntu", "22") || valid("-oProxyCommand", "root", "22") || valid("host", "x;id", "22") {
		t.Fatal()
	}
	for i, c := range catalog {
		s := remote(i)
		if len(s) > 29000 {
			t.Fatal(c.file)
		}
		data, e := exec.Command("bash", "-c", strings.Replace(s, `&& bash "$f"`, `&& cat "$f"`, 1)).Output()
		orig, _ := fs.ReadFile("scripts/" + c.file)
		if e != nil || !bytes.Equal(data, orig) {
			t.Fatal(c.file, e)
		}
		if c.file == "disk-show.sh" {
			if err := exec.Command("bash", "-c", s).Run(); err != nil {
				t.Fatal(err)
			}
		}
	}
}
