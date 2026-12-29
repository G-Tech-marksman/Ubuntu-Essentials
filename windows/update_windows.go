package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/danieljoos/wincred"
	"golang.org/x/mod/semver"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
)

var updating atomic.Bool
var offer manifest
var origin settings

func prefs() string {
	dir, _ := os.UserConfigDir()
	return filepath.Join(dir, "UbuntuEssentials", "updates.json")
}
func update(op string, s settings) (any, error) {
	if op == "preferences" {
		p := settings{Repo: "https://github.com/G-Tech-marksman/Ubuntu-Essentials", Branch: "main"}
		b, _ := os.ReadFile(prefs())
		json.Unmarshal(b, &p)
		p.Token = ""
		return []any{p, version}, nil
	}
	if !s.valid() {
		return nil, errors.New("Enter a GitHub URL and branch")
	}
	if !updating.CompareAndSwap(false, true) {
		return nil, errors.New("Update already in progress")
	}
	deferUnlock := true
	defer func() {
		if deferUnlock {
			updating.Store(false)
		}
	}()
	id := "UbuntuEssentials/github/" + strings.ToLower(s.repo())
	c, e := wincred.GetGenericCredential(id)
	if e != nil && !errors.Is(e, wincred.ErrElementNotFound) {
		return nil, e
	}
	if op == "removeToken" {
		if c != nil {
			return nil, c.Delete()
		}
		return nil, nil
	}
	if op == "hasToken" {
		return c != nil, nil
	}
	if s.Token == "" && c != nil {
		s.Token = string(c.CredentialBlob)
	}
	plain := s
	plain.Token = ""
	plain.Save = false
	if op == "saveSettings" {
		if s.Save && s.Token != "" {
			c = wincred.NewGenericCredential(id)
			c.CredentialBlob = []byte(s.Token)
			if e = c.Write(); e != nil {
				return nil, e
			}
		}
		b, _ := json.Marshal(plain)
		if e = os.MkdirAll(filepath.Dir(prefs()), 0700); e != nil {
			return nil, e
		}
		return nil, os.WriteFile(prefs(), b, 0600)
	}
	if op == "install" && (active != nil || origin != plain || offer.Version == "") {
		return nil, errors.New("Disconnect SSH and check for updates first")
	}
	deferUnlock = false
	go func() {
		defer updating.Store(false)
		if op == "checkUpdate" {
			offer = manifest{}
			m, e := s.check()
			if e != nil {
				emit("updateError", e.Error())
				return
			}
			if semver.Compare("v"+m.Version, "v"+version) <= 0 {
				emit("current", "Up to date · "+version)
				return
			}
			offer = m
			origin = plain
			emit("available", m.Version)
			return
		}
		exe, e := os.Executable()
		if e != nil {
			emit("updateError", e.Error())
			return
		}
		next, e := s.download(offer, func(i int) { emit("progress", strconv.Itoa(i)) })
		if e != nil {
			emit("updateError", e.Error())
			return
		}
		backup := next + ".previous"
		if e = os.Rename(exe, backup); e != nil {
			os.Remove(next)
			emit("updateError", "Move the app to a writable folder and retry: "+e.Error())
			return
		}
		if e = os.Rename(next, exe); e == nil {
			e = exec.Command(exe).Start()
			if e != nil {
				os.Rename(exe, next)
			}
		}
		if e != nil {
			restore := os.Rename(backup, exe)
			emit("updateError", fmt.Sprintf("Install failed: %v. Restore result: %v", e, restore))
			return
		}
		os.Exit(0)
	}()
	return nil, nil
}
