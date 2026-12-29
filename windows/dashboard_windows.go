package main

import (
	"crypto/rand"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/danieljoos/wincred"
	wv "github.com/jchv/go-webview2"
	"golang.org/x/crypto/ssh"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

//go:embed ui/*
var assets embed.FS

func asset(s string) string { b, _ := assets.ReadFile("ui/" + s); return string(b) }

var view wv.WebView
var token = rand.Text()

func emit(kind, data string) {
	b, _ := json.Marshal([]string{kind, data})
	view.Dispatch(func() { view.Eval("window.receive" + token + "(..." + string(b) + ")") })
}

type output struct{}

func (output) Write(p []byte) (int, error) {
	emit("data", base64.StdEncoding.EncodeToString(p))
	return len(p), nil
}
func verify(addr string, _ net.Addr, k ssh.PublicKey) error {
	id := "UbuntuEssentials/host/" + addr
	fp := ssh.FingerprintSHA256(k)
	cred, e := wincred.GetGenericCredential(id)
	if e == nil {
		if string(cred.CredentialBlob) != fp {
			return errors.New("Host key changed. Connection blocked. Verify with the server administrator.")
		}
		return nil
	}
	if !errors.Is(e, wincred.ErrElementNotFound) {
		return e
	}
	msg, _ := syscall.UTF16PtrFromString("First connection to " + addr + "\n" + k.Type() + "\n" + fp + "\n\nVerify this fingerprint with the server administrator. Trust and save this key?")
	title, _ := syscall.UTF16PtrFromString("Verify SSH host")
	answer, _, _ := user.NewProc("MessageBoxW").Call(uintptr(view.Window()), uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(title)), 0x134)
	if answer != 6 {
		return errors.New("Host key declined")
	}
	cred = wincred.NewGenericCredential(id)
	cred.CredentialBlob = []byte(fp)
	return cred.Write()
}
func connect(l *link, r request) error {
	defer l.stop()
	pw := r.Password
	if pw == "" {
		cred, e := wincred.GetGenericCredential(r.account())
		if e == nil {
			pw = string(cred.CredentialBlob)
		} else if !errors.Is(e, wincred.ErrElementNotFound) {
			return e
		}
	}
	cfg := &ssh.ClientConfig{User: r.User, HostKeyCallback: verify}
	usedPassword := false
	if pw != "" {
		cfg.Auth = []ssh.AuthMethod{ssh.PasswordCallback(func() (string, error) { usedPassword = true; return pw, nil })}
	} else {
		home, _ := os.UserHomeDir()
		for _, n := range []string{"id_ed25519", "id_ecdsa", "id_rsa"} {
			if b, e := os.ReadFile(filepath.Join(home, ".ssh", n)); e == nil {
				if key, e := ssh.ParsePrivateKey(b); e == nil {
					cfg.Auth = append(cfg.Auth, ssh.PublicKeys(key))
				}
			}
		}
		if len(cfg.Auth) == 0 {
			return errors.New("Enter an SSH password or configure a default unencrypted SSH key")
		}
	}
	return l.run(r, cfg, output{}, func() {
		if r.Save {
			last, _ := json.Marshal([]string{r.Host, r.User, r.Port})
			os.MkdirAll(filepath.Dir(prefs()), 0700)
			os.WriteFile(filepath.Join(filepath.Dir(prefs()), "server.json"), last, 0600)
		}
		if usedPassword && r.Save && r.Password != "" {
			cred := wincred.NewGenericCredential(r.account())
			cred.UserName = r.User
			cred.CredentialBlob = []byte(pw)
			if e := cred.Write(); e != nil {
				emit("notice", "Password save failed: "+e.Error())
			} else {
				emit("notice", "Password saved in Windows Credential Manager")
			}
		}
		emit("ready", r.User+"@"+r.address())
	})
}

var active *link
var lock sync.Mutex

func rpc(secret, op string, r request) (any, error) {
	if secret != token {
		return nil, errors.New("Invalid page")
	}
	lock.Lock()
	defer lock.Unlock()
	switch op {
	case "preferences", "saveSettings", "checkUpdate", "install", "hasToken", "removeToken":
		return update(op, r.Settings)
	case "lastServer":
		var last []string
		b, _ := os.ReadFile(filepath.Join(filepath.Dir(prefs()), "server.json"))
		json.Unmarshal(b, &last)
		return last, nil
	case "catalog":
		items := [][4]string{}
		for _, c := range catalog {
			items = append(items, [4]string{c.group, c.file, c.name, c.desc})
		}
		return items, nil
	case "source":
		if r.Index >= 0 && r.Index < len(catalog) {
			b, e := fs.ReadFile("scripts/" + catalog[r.Index].file)
			return string(b), e
		}
	case "input":
		if active != nil {
			select {
			case active.input <- r.Data:
			default:
				return nil, errors.New("Terminal busy")
			}
		}
		return nil, nil
	case "resize":
		if active != nil {
			active.resize(r.Rows, r.Cols)
		}
		return nil, nil
	case "stop":
		if active != nil {
			active.stop()
		}
		return nil, nil
	}
	if !r.check() {
		return nil, errors.New("Check server address, username and port")
	}
	switch op {
	case "forget", "saved":
		c, e := wincred.GetGenericCredential(r.account())
		if errors.Is(e, wincred.ErrElementNotFound) {
			return false, nil
		}
		if e != nil {
			return nil, e
		}
		if op == "forget" {
			return true, c.Delete()
		}
		return true, nil
	case "start":
		if updating.Load() {
			return nil, errors.New("Wait for the update to finish")
		}
		if active != nil {
			return nil, errors.New("Disconnect the current session first")
		}
		l := &link{input: make(chan string, 512), done: make(chan struct{})}
		active = l
		go func() {
			e := connect(l, r)
			lock.Lock()
			active = nil
			lock.Unlock()
			msg := "Session closed"
			if e != nil {
				msg = fmt.Sprint(e)
			}
			emit("end", msg)
		}()
		return nil, nil
	}
	return nil, errors.New("Unknown action")
}
func dashboard() {
	view = wv.NewWithOptions(wv.WebViewOptions{WindowOptions: wv.WindowOptions{Title: "Ubuntu Essentials · Mohammed Haidar", Width: 1160, Height: 800, Center: true, IconId: 1}})
	if view == nil {
		return
	}
	defer view.Destroy()
	if e := view.Bind("nativeCall", rpc); e != nil {
		panic(e)
	}
	view.SetHtml(strings.NewReplacer("@CSS@", asset("xterm.css"), "@JS@", asset("xterm.js"), "@TOKEN@", token).Replace(asset("index.html")))
	view.Run()
}
