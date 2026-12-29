package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

var user = syscall.NewLazyDLL("user32.dll")
var kernel = syscall.NewLazyDLL("kernel32.dll")

func call(name string, a ...uintptr) uintptr {
	refs := pending
	pending = nil
	r, _, _ := user.NewProc(name).Call(a...)
	runtime.KeepAlive(refs)
	return r
}

var pending []*uint16
var msg [8]uintptr

func str(s string) uintptr {
	p := syscall.StringToUTF16Ptr(s)
	pending = append(pending, p)
	return uintptr(unsafe.Pointer(p))
}

var win, font, host, login, port, search, list, title, info, source uintptr
var indices []int

func control(kind, s string, style, x, y, w, h, id uintptr) uintptr {
	v := call("CreateWindowExW", 0, str(kind), str(s), 0x50000000|style, x, y, w, h, win, id, 0, 0)
	call("SendMessageW", v, 48, font, 1)
	return v
}
func label(s string, x, y, w, h uintptr) uintptr { return control("STATIC", s, 0x80, x, y, w, h, 0) }
func get(v uintptr) string {
	b := make([]uint16, 512)
	pending = append(pending, &b[0])
	call("GetWindowTextW", v, uintptr(unsafe.Pointer(&b[0])), 512)
	return strings.TrimSpace(syscall.UTF16ToString(b[:]))
}
func set(v uintptr, s string) { call("SetWindowTextW", v, str(s)) }
func selected() int {
	n := call("SendMessageW", list, 0x188, 0, 0)
	if n >= uintptr(len(indices)) {
		return -1
	}
	return indices[n]
}
func show() {
	i := selected()
	if i < 0 {
		set(title, "No matching tools")
		set(info, "")
		set(source, "")
		return
	}
	c := catalog[i]
	b, _ := fs.ReadFile("scripts/" + c.file)
	set(title, c.name+"   /   "+c.file)
	set(info, c.group+"   —   "+c.desc)
	set(source, strings.ReplaceAll(string(b), "\n", "\r\n"))
}
func filter() {
	q := strings.ToLower(get(search))
	indices = nil
	call("SendMessageW", list, 0x184, 0, 0)
	for i, c := range catalog {
		if strings.Contains(strings.ToLower(c.group+" "+c.name+" "+c.file+" "+c.desc), q) {
			indices = append(indices, i)
			call("SendMessageW", list, 0x180, 0, str(c.name))
		}
	}
	call("SendMessageW", list, 0x186, 0, 0)
	show()
}
func message(s string, flags uintptr) uintptr {
	return call("MessageBoxW", win, str(s), str("Ubuntu Essentials"), flags)
}
func sshPath() string {
	return filepath.Join(os.Getenv("SystemRoot"), "System32", "OpenSSH", "ssh.exe")
}
func launch(i int) {
	h, u, p := get(host), get(login), get(port)
	if !valid(h, u, p) {
		message("Enter a hostname or IP, SSH username and port (1–65535).", 48)
		return
	}
	if _, e := os.Stat(sshPath()); e != nil {
		message("Install OpenSSH Client in Windows Optional Features.", 48)
		return
	}
	if i >= 0 && message("Run "+catalog[i].file+" on "+u+"@"+h+" (port "+p+")?\n\nThis script may change system settings, delete data or interrupt SSH. Review the source and confirm you have recovery access.", 0x134) != 6 {
		return
	}
	exe, _ := os.Executable()
	cmd := exec.Command(exe, "session", h, u, p, strconv.Itoa(i))
	if e := cmd.Start(); e != nil {
		message(e.Error(), 16)
	} else {
		go cmd.Wait()
	}
}
func session() {
	a := os.Args
	if len(a) != 6 || !valid(a[2], a[3], a[4]) {
		return
	}
	i, e := strconv.Atoi(a[5])
	if e != nil || i < -1 || i >= len(catalog) {
		return
	}
	kernel.NewProc("AllocConsole").Call()
	in, _ := os.Open("CONIN$")
	out, _ := os.OpenFile("CONOUT$", os.O_WRONLY, 0)
	fmt.Fprintf(out, "Ubuntu Essentials | %s@%s | port %s\nVerify the server fingerprint before accepting a new host.\n", a[3], a[2], a[4])
	cmd := exec.Command(sshPath(), "-tt", "-o", "StrictHostKeyChecking=ask", "-o", "ForwardAgent=no", "-o", "ConnectTimeout=15", "-p", a[4], "-l", a[3], a[2], remote(i))
	cmd.Stdin = in
	cmd.Stdout = out
	cmd.Stderr = out
	if e := cmd.Run(); e != nil {
		fmt.Fprintln(out, "Session error:", e)
	} else {
		fmt.Fprintln(out, "Session finished (exit 0).")
	}
	fmt.Fprintln(out, "Press Enter to close.")
	bufio.NewReader(in).ReadString('\n')
}
func proc(h, m, w, l uintptr) uintptr {
	switch m {
	case 2:
		call("PostQuitMessage", 0)
		return 0
	case 273:
		switch w & 65535 {
		case 1:
			if w>>16 == 768 && list != 0 {
				filter()
			}
		case 2:
			if w>>16 == 1 {
				show()
			}
		case 3:
			launch(-1)
		case 4:
			if i := selected(); i >= 0 {
				launch(i)
			}
		}
		return 0
	}
	return call("DefWindowProcW", h, m, w, l)
}
func main() {
	runtime.LockOSThread()
	if len(os.Args) == 1 {
		dashboard()
		return
	}
	if os.Args[1] != "--openssh" {
		session()
		return
	}
	instance, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
	type windowClass struct {
		Style, Pad                                     uint32
		Callback                                       uintptr
		ClassExtra, WindowExtra                        int32
		Instance, Icon, Cursor, Background, Menu, Name uintptr
	}
	wc := &windowClass{Callback: syscall.NewCallback(proc), Instance: instance, Cursor: call("LoadCursorW", 0, 32512), Background: 16, Name: str("UbuntuDashboard")}
	if call("RegisterClassW", uintptr(unsafe.Pointer(wc))) == 0 {
		message("Window registration failed", 16)
		return
	}
	win = call("CreateWindowExW", 0, str("UbuntuDashboard"), str("Ubuntu Essentials   /   SSH Dashboard"), 0x02ca0000, 60, 40, 980, 670, 0, 0, instance, 0)
	if win == 0 {
		message("Window creation failed", 16)
		return
	}
	font, _, _ = syscall.NewLazyDLL("gdi32.dll").NewProc("CreateFontW").Call(^uintptr(16), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, str("Segoe UI"))
	label("Ubuntu server", 20, 16, 250, 22)
	label("SSH username", 353, 16, 190, 22)
	label("Port", 580, 16, 80, 22)
	host = control("EDIT", "", 0x810080, 20, 41, 315, 29, 0)
	login = control("EDIT", "ubuntu", 0x810080, 353, 41, 210, 29, 0)
	port = control("EDIT", "22", 0x812000, 580, 41, 85, 29, 0)
	control("BUTTON", "Test SSH connection", 0x10000, 685, 36, 255, 39, 3)
	label("Search 42 tools by name or category", 20, 96, 300, 25)
	search = control("EDIT", "", 0x810080, 20, 123, 292, 29, 1)
	list = control("LISTBOX", "", 0xa10101, 20, 163, 292, 444, 2)
	title = label("", 333, 96, 610, 25)
	info = label("", 333, 126, 610, 65)
	source = control("EDIT", "", 0xb108c4, 333, 195, 607, 350, 0)
	label("Authentication and prompts open in a separate SSH terminal.", 333, 562, 360, 55)
	control("BUTTON", "Run selected tool...", 0x10000, 708, 560, 232, 44, 4)
	filter()
	call("ShowWindow", win, 5)
	call("SetFocus", host)

	ptr := uintptr(unsafe.Pointer(&msg))
	for call("GetMessageW", ptr, 0, 0, 0) > 0 {
		if call("IsDialogMessageW", win, ptr) == 0 {
			call("TranslateMessage", ptr)
			call("DispatchMessageW", ptr)
		}
	}
}
