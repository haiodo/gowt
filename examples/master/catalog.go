package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"unicode"

	"golang.org/x/image/draw"

	"github.com/haiodo/gowt"
)

const (
	thumbWidth  = 316
	thumbHeight = 190
	descLimit   = 120
)

type entry struct {
	num      int
	name     string
	relDir   string
	desc     string
	cardDesc string
	app      bool
}

func (e entry) title() string {
	return fmt.Sprintf("%d. %s", e.num, e.name)
}

func breadcrumb(e entry) string {
	return "gowt examples / " + e.title()
}

func findRoot(start string) (string, error) {
	dir, err := filepath.Abs(start)
	if err != nil {
		return "", err
	}
	for {
		if isDir(filepath.Join(dir, "examples")) && isFile(filepath.Join(dir, "go.mod")) {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("gowt examples: no directory with go.mod and examples above the working directory")
		}
		dir = parent
	}
}

func discover(root string) ([]entry, error) {
	var list []entry
	for _, group := range []struct {
		dir string
		app bool
	}{
		{filepath.Join(root, "examples"), false},
		{filepath.Join(root, "examples", "apps"), true},
	} {
		info, err := os.ReadDir(group.dir)
		if err != nil {
			if group.app && os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		var names []string
		for _, d := range info {
			name := d.Name()
			if !d.IsDir() || name == "master" {
				continue
			}
			if !isFile(filepath.Join(group.dir, name, "main.go")) {
				continue
			}
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			rel := "./examples/" + name
			if group.app {
				rel = "./examples/apps/" + name
			}
			src, err := os.ReadFile(filepath.Join(group.dir, name, "main.go"))
			if err != nil {
				return nil, err
			}
			desc := parseDescription(string(src), name)
			list = append(list, entry{
				num:      len(list) + 1,
				name:     name,
				relDir:   rel,
				desc:     desc,
				cardDesc: truncate(desc, descLimit),
				app:      group.app,
			})
		}
	}
	return list, nil
}

func parseDescription(src, name string) string {
	lines := strings.Split(src, "\n")
	marker := "// Command " + name
	var parts []string
	started := false
	for _, line := range lines {
		line = strings.TrimRight(line, "\r")
		if !started {
			if line == marker || strings.HasPrefix(line, marker+" ") {
				started = true
				rest := strings.TrimSpace(strings.TrimPrefix(line, marker))
				if rest != "" {
					parts = append(parts, rest)
				}
				continue
			}
			if !strings.HasPrefix(line, "//") {
				break
			}
			continue
		}
		if !strings.HasPrefix(line, "//") {
			break
		}
		rest := strings.TrimSpace(strings.TrimPrefix(line, "//"))
		if rest != "" {
			parts = append(parts, rest)
		}
	}
	text := strings.Join(parts, " ")
	if text == "" {
		return "No description."
	}
	if strings.HasPrefix(text, "is ") {
		text = strings.TrimPrefix(text, "is ")
	}
	if text != "" {
		r := []rune(text)
		r[0] = unicode.ToUpper(r[0])
		text = string(r)
	}
	return text
}

func truncate(s string, limit int) string {
	r := []rune(s)
	if len(r) <= limit {
		return s
	}
	cut := limit
	for i := limit; i > 0; i-- {
		if r[i] == ' ' {
			cut = i
			break
		}
	}
	return strings.TrimSpace(string(r[:cut])) + "..."
}

func loadSource(dir string) (string, error) {
	info, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var names []string
	for _, d := range info {
		name := d.Name()
		if d.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) == 0 {
		return "", fmt.Errorf("no Go source files in %s", dir)
	}
	var b strings.Builder
	for i, name := range names {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return "", err
		}
		if len(names) > 1 {
			if i > 0 && !strings.HasSuffix(b.String(), "\n") {
				b.WriteByte('\n')
			}
			b.WriteString("// --- " + name + " ---\n")
		}
		b.Write(data)
		if len(names) > 1 && !strings.HasSuffix(string(data), "\n") {
			b.WriteByte('\n')
		}
	}
	return b.String(), nil
}

func osLabels(goos string) []string {
	cur := goos
	switch goos {
	case "darwin":
		cur = "macos"
	case "windows":
		cur = "windows"
	case "linux":
		cur = "linux"
	default:
		cur = "macos"
	}
	order := []string{cur}
	for _, l := range []string{"macos", "windows", "linux"} {
		if l != cur {
			order = append(order, l)
		}
	}
	return order
}

func screenshotCandidates(root, name string, app bool, goos string) []string {
	prefix := "example-"
	if app {
		prefix = "app-"
	}
	var out []string
	for _, label := range osLabels(goos) {
		out = append(out, filepath.Join(root, "docs", "img", prefix+name+"-"+label+".png"))
	}
	return out
}

func screenshotPath(root, name string, app bool, goos string) (string, bool) {
	for _, p := range screenshotCandidates(root, name, app, goos) {
		if isFile(p) {
			return p, true
		}
	}
	return "", false
}

func thumbnailPNG(r io.Reader) ([]byte, error) {
	src, err := png.Decode(r)
	if err != nil {
		return nil, err
	}
	b := src.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return nil, errors.New("empty image")
	}
	scale := min(float64(thumbWidth)/float64(b.Dx()), float64(thumbHeight)/float64(b.Dy()))
	dw := max(1, int(float64(b.Dx())*scale+0.5))
	dh := max(1, int(float64(b.Dy())*scale+0.5))
	dx := (thumbWidth - dw) / 2
	dy := (thumbHeight - dh) / 2
	dst := image.NewRGBA(image.Rect(0, 0, thumbWidth, thumbHeight))
	draw.CatmullRom.Scale(dst, image.Rect(dx, dy, dx+dw, dy+dh), src, b, draw.Over, nil)
	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func runCommand(root, relDir string) *exec.Cmd {
	cmd := exec.Command("go", "run", relDir)
	cmd.Dir = root
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd
}

func launch(root, relDir string) {
	cmd := runCommand(root, relDir)
	if err := cmd.Start(); err != nil {
		logf("run %s: %v", relDir, err)
		return
	}
	go func() {
		if err := cmd.Wait(); err != nil {
			logf("run %s: %v", relDir, err)
		}
	}()
}

func loadThumb(app *gowt.App, path string) *gowt.Image {
	f, err := os.Open(path)
	if err != nil {
		logf("screenshot %s: %v", path, err)
		return nil
	}
	defer f.Close()
	data, err := thumbnailPNG(f)
	if err != nil {
		logf("screenshot %s: %v", path, err)
		return nil
	}
	img, err := app.ImageFrom(bytes.NewReader(data))
	if err != nil {
		logf("screenshot %s: %v", path, err)
		return nil
	}
	return img
}

func isFile(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

func isDir(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}
