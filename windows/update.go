package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const version = "2.0.0"

type settings struct {
	Repo, Branch, Token string
	Save                bool
}
type manifest struct {
	Version, SHA256 string
	Size            int64
}

func (s settings) repo() string {
	return strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(s.Repo), "https://github.com/"), "/"), ".git")
}
func (s settings) valid() bool {
	return regexp.MustCompile(`^[A-Za-z0-9_-]+/[A-Za-z0-9_-][A-Za-z0-9_.-]*$`).MatchString(s.repo()) && regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_/.-]*$`).MatchString(s.Branch) && !strings.Contains(s.Branch, "..")
}
func (s settings) get(file string) (*http.Response, error) {
	if !s.valid() {
		return nil, errors.New("Use a github.com repository URL and branch name")
	}
	u := "https://api.github.com/repos/" + s.repo() + "/contents/windows/" + file + "?ref=" + url.QueryEscape(s.Branch)
	req, e := http.NewRequest("GET", u, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("Accept", "application/vnd.github.raw+json")
	if s.Token != "" {
		req.Header.Set("Authorization", "Bearer "+s.Token)
	}
	c := http.Client{Timeout: 3 * time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }}
	resp, e := c.Do(req)
	if e != nil {
		return nil, e
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("GitHub %s — check repository, branch, update files and token access", resp.Status)
	}
	return resp, nil
}
func (s settings) check() (m manifest, e error) {
	resp, e := s.get("update.json")
	if e != nil {
		return m, e
	}
	defer resp.Body.Close()
	e = json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&m)
	if e != nil || !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`).MatchString(m.Version) || m.Size < 1 || m.Size > 100<<20 || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(m.SHA256) {
		return m, errors.New("Invalid update manifest")
	}
	return m, nil
}
func stream(r io.Reader, w io.Writer, m manifest, progress func(int)) error {
	hash := sha256.New()
	dest := io.MultiWriter(w, hash)
	buf := make([]byte, 65536)
	var total int64
	last := -1
	for {
		n, e := r.Read(buf)
		total += int64(n)
		if total > m.Size {
			return errors.New("Unexpected download size")
		}
		if _, err := dest.Write(buf[:n]); err != nil {
			return err
		}
		pct := int(total * 99 / m.Size)
		if pct != last {
			progress(pct)
			last = pct
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
	}
	if total != m.Size || hex.EncodeToString(hash.Sum(nil)) != m.SHA256 {
		return errors.New("Download verification failed. Check for updates again.")
	}
	progress(100)
	return nil
}
func (s settings) download(m manifest, progress func(int)) (string, error) {
	resp, e := s.get("UbuntuEssentials.exe")
	if e != nil {
		return "", e
	}
	defer resp.Body.Close()
	exe, e := os.Executable()
	dir := filepath.Dir(exe)
	if e != nil {
		return "", e
	}
	f, e := os.CreateTemp(dir, "UbuntuEssentials-"+m.Version+"-*.exe")
	if e != nil {
		return "", e
	}
	e = stream(resp.Body, f, m, progress)
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		os.Remove(f.Name())
		return "", e
	}
	return f.Name(), nil
}
