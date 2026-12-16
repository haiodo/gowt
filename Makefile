export CGO_ENABLED := 0

SWT_REPO ?= $(HOME)/Develop/repos/eclipse.platform.swt
export SWT_REPO

# Platform port.sh translates: cocoa now, win32 and gtk are prepared slots.
PLATFORM ?= $(if $(filter linux,$(shell go env GOOS)),gtk,cocoa)
export PLATFORM

# Per-OS gate: tests/expected.txt is darwin's, tests/expected_<goos>.txt another OS's.
HOSTOS := $(shell go env GOOS)
EXPECTED ?= tests/expected$(if $(filter-out darwin,$(HOSTOS)),_$(HOSTOS)).txt

CMDS := $(notdir $(wildcard cmd/*))
BIN  := bin

.DEFAULT_GOAL := help

.PHONY: shot-check shot-sizes check-gui check-gui-toolbar check-gui-list docs-counts map-check docs-shots docs-shots-apps vm-docs-shots-windows vm-docs-shots-linux win-docs-shots linux-docs-shots gen-check webkit-gen test-webview-linux consumer-check app jfacetest test-jface test-jface-update gtk-gen winmanifest win-build win-testkit win-probe win-hello win-swttest win-swttest-update win-snap-check win-snap-update all gen build release release-sizes-update vet test check xcheck examples-check api-check qa-check licence-check race fuzz vuln clean test-swt test-swt-update snap-check snap-update run-% app-monitor examples help $(CMDS)

# Plain make lists the targets; a rule with "## text" gets that text in the list.
help:
	@awk 'BEGIN{FS=":.*## "} /^[A-Za-z0-9_.%-]+:.*## /{printf "  %-22s %s\n", $$1, $$2}' $(MAKEFILE_LIST)
	@echo
	@echo "All targets:"
	@{ awk -F: '/^[A-Za-z0-9_.%-]+:/{print $$1}' $(MAKEFILE_LIST); echo $(CMDS); } | sort -u | tr '\n' ' ' | fold -s -w 96
	@echo

all: check build ## everything: check and build

# Rebuilds the translator and regenerates swt/, internal/<PLATFORM>/, examples/ and tests/swttests/ from the SWT sources.
gen: ## regenerate the SWT port from the pinned sources
	bash tooling/port.sh

# The committed generated code must equal what make gen produces for cocoa, gtk and win32 (needs SWT_REPO and UI_REPO at tooling/source-pins.env).
gen-check: ## verify the generated code matches the generator
	bash tooling/gen-check.sh

build: $(CMDS) app-monitor ## build cmd tools and bin/app-monitor

$(CMDS):
	go build -o $(BIN)/$@ ./cmd/$@

# The monitor example is the one app run by hand from bin/.
app-monitor: ## build bin/app-monitor from examples/apps/monitor
	go build -o $(BIN)/app-monitor ./examples/apps/monitor

examples: ## open the examples launcher (examples/master)
	go run ./examples/master

# Stripped builds into bin/release/ with a size per binary (warns over +5% vs tooling/sizes.txt) (pclntab stays: stack traces).
release: ## stripped cmd builds into bin/release with sizes
	@mkdir -p $(BIN)/release
	@for c in $(CMDS); do \
		go build -trimpath -ldflags='-s -w' -o $(BIN)/release/$$c ./cmd/$$c || exit 1; \
	done
	@bash tooling/release-sizes.sh

# macOS app bundles of the release binaries, e.g. make app APPS="minibrowser webviewdemo".
APPS ?= minibrowser webviewdemo jfacedemo controlexample
app: release ## macOS app bundles, APPS="minibrowser ..."
	@for c in $(APPS); do bash tooling/darwin/mkapp.sh $(BIN)/release/$$c $(BIN)/release || exit 1; done

# Records the current bin/release sizes as the reference for the 5% growth warning.
release-sizes-update: release
	@bash tooling/release-sizes.sh -update

vet: ## go vet ./...
	go vet ./...

test: ## go test ./...
	go test ./...

check: vet test xcheck examples-check api-check qa-check licence-check docs-counts map-check ## all local gates

# README.md and docs/platforms.md test tables must equal the counts in tests/expected*.txt (prints the expected row).
docs-counts: ## check the test tables in README and docs
	go run ./tooling/doccounts

# docs/code-map.md repository paths, Markdown links and package coverage must hold (map rows and
# Packages: lists are curated by hand; the tool only checks them).
map-check: ## validate the feature-to-code map
	go run ./tooling/mapcheck

# Every example that opens a window (its main.go calls Run), every catalog sample and every app has
# a macOS, Windows and Linux picture in docs/img.
shot-check: ## check the example, catalog and app screenshots in docs/img
	go run ./tooling/shotcheck

# Every catalog sample and every app shot has the same image size on macOS, Windows and Linux (also part of go test with macOS left out).
shot-sizes:
	GOWT_SHOT_OS="macos windows linux" go test -count=1 -run 'TestShotSizes|TestAppShotSizes' ./examples/catalog ./examples/apps/internal/kit

# Every package with a GOWT_GUI_TEST test, on the display of the host (Linux: inside the stand, see CI). -p 1: packages run
# one after another, since parallel ones fight over focus on the one X screen.
# go list -e drops the directories with no file for the current GOOS (internal/fluent is Windows-only).
GUI_PKGS = $$(git ls-files '*_test.go' | xargs grep -l GOWT_GUI_TEST | xargs -n1 dirname | sort -u | sed 's|^|./|' | xargs go list -e -f '{{if or .GoFiles .CgoFiles .TestGoFiles .XTestGoFiles}}{{.ImportPath}}{{end}}')
GUI_COUNT ?= 1
check-gui-list:
	@echo $(GUI_PKGS)

check-gui-toolbar: ## look and rex GUI tests, repeat with GUI_COUNT=5
	GOWT_GUI_TEST=1 go test -count=$(GUI_COUNT) -p 1 -v ./look ./examples/rex

check-gui: ## GUI test packages, needs a desktop
	GOWT_GUI_TEST=1 go test -count=1 -p 1 $(GUI_PKGS)
	GOWT_GUI_TEST=1 go test -count=1 -tags gowtqa -run 'TestQATreeFocus' .
	GOWT_GUI_TEST=1 go test -count=1 -tags gowtqa -run '^(TestSidebarFocus|TestInspectorFocus)$$' ./look

# Platform-neutral code must build for every OS and must not import a platform's PI package; the
# platform-specific rest (swt, cmd, ...) builds only where that platform's port exists. jface is one source for every OS: it builds on all three.
XCHECK_PKGS := ./gfx ./gfx/cg ./gfx/cairo ./gfx/d2d ./gfx/offscreen ./gfx/pdf ./gfx/printing ./gfx/pen ./gfx/layout ./gfx/synth ./gfx/view ./internal/dbus ./internal/jrt ./internal/pdfcheck ./internal/junit ./internal/snapcmp ./cmd/snapcheck ./tooling/apidump ./tooling/assoc ./tooling/mksyso ./tooling/fieldreport ./examples/controlexample/res ./qa/qatest
xcheck: ## build and vet every GOOS/GOARCH
	@for os in windows linux; do GOOS=$$os go build $(XCHECK_PKGS) || exit 1; done
	@for os in darwin windows linux; do GOOS=$$os go build ./jface ./browser ./webview ./look ./icons ./rx || exit 1; done
	@bad=$$(grep -lE '"github.com/haiodo/gowt/internal/(cocoa|win32|gtk)"' $$(ls swt/*.go look/*.go icons/*.go jface/*.go browser/*.go examples/*/*.go tests/swttests/*.go cmd/*/*.go | grep -vE '_(darwin|windows|linux)(_test)?\.go$$') || true); \
	if [ -n "$$bad" ]; then echo "platform import in files without a GOOS suffix:"; echo "$$bad"; exit 1; fi

# The documented examples (docs/*.md) and the look-check apps (examples/apps, docs/look-check.md) build and vet for every OS; controlexample is the translated SWT one and is not a doc example.
EXAMPLES := $(filter-out controlexample apps,$(notdir $(wildcard examples/*)))
APPS := $(filter-out internal,$(notdir $(wildcard examples/apps/*)))
examples-check: ## vet every example for darwin, windows and linux
	@for os in darwin windows linux; do for e in $(EXAMPLES); do GOOS=$$os go vet ./examples/$$e || exit 1; done; for a in $(APPS); do GOOS=$$os go vet ./examples/apps/$$a || exit 1; done; done

# The gowt facade API must not lose or change a symbol against tooling/apidump/facade-api.txt (-facade -update to accept).
# Exported swt API of the platforms in tooling/apidump/platforms.txt must agree (platform-only.txt lists the exceptions).
api-check: ## exported API against the golden files
	go run ./tooling/apidump -check
	go run ./tooling/apidump -facade

# The QA server is in a -tags gowtqa build and in no other; qa/qatest links no toolkit (tooling/qa-check.sh).
qa-check: ## the QA server only in -tags gowtqa builds
	bash tooling/qa-check.sh

# The race detector needs cgo, which the export above turns off; the build itself needs none of it.
# checkptr is off for the whole run: C addresses live as Java-style int64 and come back as pointers
# through unsafe.Add(unsafe.Pointer(nil), p) (internal/gtk/glue_mem.go, generated cocoa_os_*), which
# checkptr calls invalid; only the generator could make it accept that, so the check goes.
race: ## go test -race of every package, needs cgo and gcc
	CGO_ENABLED=1 go test -race -gcflags=all=-d=checkptr=0 -count=1 -timeout 30m ./...

# Corpus lives in $GOCACHE/fuzz and grows with testdata/fuzz, so the time here is the only fixed part.
fuzz: ## 20s of fuzzing on the qa protocol decoders
	go test -run '^$$' -fuzz '^FuzzNewArgs$$' -fuzztime 20s ./qa
	go test -run '^$$' -tags gowtqa -fuzz '^FuzzRequestDecode$$' -fuzztime 20s ./qa

# @latest on purpose: govulncheck is a tool, not a dependency of the module, and the advisory database
# it reads is remote anyway; a pin here would only age. Keep it out of go.mod/go.sum.
# A stdlib finding means the local Go predates the fix (net/http, http2: go1.27.2/go1.27.4; crypto/x509: go1.27.3):
# the `go` line of go.mod asks for 1.27.5, so build with a Go at least that new.
vuln: ## govulncheck the module against the vulnerability database
	go run golang.org/x/vuln/cmd/govulncheck@latest ./...

# Translated SWT JUnit tests on the main thread (cmd/swttest), gated by tests/expected.txt: fails on a
# regression or an undescribed failure. SWTTEST_FLAGS e.g. -run GC (the gate then checks only those).
test-swt: swttest ## run the SWT test suite
	./$(BIN)/swttest -expected $(EXPECTED) $(SWTTEST_FLAGS)

# JFace's translated JUnit tests (tests/jfacetests): the same runner built with -tags jface, gated by tests/expected_jface[_os].txt.
JEXPECTED ?= tests/expected_jface$(if $(filter-out darwin,$(HOSTOS)),_$(HOSTOS)).txt
jfacetest:
	go build -tags jface -o $(BIN)/jfacetest ./cmd/swttest

test-jface: jfacetest
	./$(BIN)/jfacetest -expected $(JEXPECTED) $(SWTTEST_FLAGS)

test-jface-update: jfacetest
	./$(BIN)/jfacetest -update $(JEXPECTED) $(SWTTEST_FLAGS)

# Rewrites the expected file from a full run; a new failure comes out as UNDESCRIBED until its cause is written.
test-swt-update: swttest
	./$(BIN)/swttest -update $(EXPECTED) $(SWTTEST_FLAGS)

# Per-OS references: tests/snapshots is darwin's, tests/snapshots_<goos> another OS's.
SNAPDIR ?= tests/snapshots$(if $(filter-out darwin,$(HOSTOS)),_$(HOSTOS))

# ControlExample tab snapshots against $(SNAPDIR) (cmd/snapcheck: per-pixel threshold + allowed
# fraction). Skips with a message when the environment (meta.txt: scale, OS and GTK version, ...) differs from the references.
# Failures leave diff images in bin/snap/diff.
snap-check: controlexample snapcheck ## compare the control example snapshots
	@rm -rf $(BIN)/snap && mkdir -p $(BIN)/snap
	./$(BIN)/controlexample -snap $(BIN)/snap/got > $(BIN)/snap/run.log
	./$(BIN)/snapcheck -ref $(SNAPDIR) -got $(BIN)/snap/got -diff $(BIN)/snap/diff

# Rewrites $(SNAPDIR) (PNGs + meta.txt) from a fresh run.
snap-update: controlexample snapcheck
	@rm -rf $(BIN)/snap && mkdir -p $(BIN)/snap
	./$(BIN)/controlexample -snap $(BIN)/snap/got > $(BIN)/snap/run.log
	./$(BIN)/snapcheck -update -ref $(SNAPDIR) -got $(BIN)/snap/got

run-%: %
	./$(BIN)/$*

clean: ## remove bin/ and the translator build
	rm -rf $(BIN) tooling/j2go/target

# Windows port (CrossOver bottle "gowt"): cross-build the exes, run them under Wine. win-probe opens no window;
# the others do. Paths are absolute (Wine reads the host file system as drive Z:).
WINE ?= /Applications/CrossOver.app/Contents/SharedSupport/CrossOver/bin/wine
WINBOTTLE ?= gowt
WINBIN := $(BIN)/windows
WINCMDS := hello swttest controlexample winprobe jfacedemo

# winmanifest/*.syso is app.manifest (comctl32 v6, per-monitor DPI v2) as a COFF resource; cmd/* get it by importing
# winmanifest. tooling/mksyso writes the objects itself, no windres needed. Rebuild after editing the manifest.
winmanifest:
	@for a in amd64 arm64; do go run ./tooling/mksyso -arch $$a -manifest winmanifest/app.manifest -o winmanifest/manifest_windows_$$a.syso || exit 1; done

# A module outside the repository (replace -> this checkout) builds for darwin, windows and linux.
consumer-check:
	bash tooling/consumer-check.sh

win-build:
	@mkdir -p $(WINBIN)
	@for c in $(WINCMDS); do GOOS=windows GOARCH=amd64 go build -o $(WINBIN)/$$c.exe ./cmd/$$c || exit 1; done

# A zip for a tester on a real Windows machine: swttest, winprobe and controlexample for amd64 and arm64, the gate file, run.cmd, README.txt.
# Compare the returned file: go run ./cmd/swttest -expected tests/expected_windows.txt -compare result-swttest-*.txt
KITDIR := $(BIN)/win-testkit
win-testkit:
	@rm -rf $(KITDIR) && mkdir -p $(KITDIR)
	@for a in amd64 arm64; do for c in swttest winprobe controlexample; do GOOS=windows GOARCH=$$a go build -o $(KITDIR)/$$a/$$c.exe ./cmd/$$c || exit 1; done; done
	@cp tests/expected_windows.txt $(KITDIR)/
	@sed 's/$$/\r/' tooling/win-testkit/run.cmd > $(KITDIR)/run.cmd
	@(printf '\357\273\277'; sed 's/$$/\r/' tooling/win-testkit/README.txt) > $(KITDIR)/README.txt
	@mkdir -p dist && rm -f dist/gowt-win-testkit.zip && cd $(KITDIR) && zip -qr ../../dist/gowt-win-testkit.zip .
	@echo dist/gowt-win-testkit.zip

win-probe: win-build
	$(WINE) --bottle $(WINBOTTLE) $(abspath $(WINBIN))/winprobe.exe

win-hello: win-build
	$(WINE) --bottle $(WINBOTTLE) $(abspath $(WINBIN))/hello.exe

# The translated SWT JUnit tests against tests/expected_windows.txt (win-swttest-update writes it from a full run).
win-swttest: win-build
	$(WINE) --bottle $(WINBOTTLE) $(abspath $(WINBIN))/swttest.exe -expected tests/expected_windows.txt $(SWTTEST_FLAGS)

win-swttest-update: win-build
	$(WINE) --bottle $(WINBOTTLE) $(abspath $(WINBIN))/swttest.exe -update tests/expected_windows.txt $(SWTTEST_FLAGS)

# Snapshots of the Windows port: the exe runs in the bottle (Z: is the host file system), snapcheck on the host.
# References are tests/snapshots_windows; meta.txt (Wine version, DPI, theme, screen) makes snap-check SKIP elsewhere.
WINSNAPDIR := tests/snapshots_windows
# The exe stops itself 20 s into a stuck step; the alarm is the backstop (no coreutils timeout on macOS).
WINSNAPRUN = GOWT_TRACE_DISPATCH=1 perl -e 'alarm 120; exec @ARGV' $(WINE) --bottle $(WINBOTTLE) $(abspath $(WINBIN))/controlexample.exe -snap Z:$(abspath $(BIN)/snap/got) > $(BIN)/snap/run.log || { echo "controlexample.exe failed or stalled (see above and $(BIN)/snap/run.log)"; pkill -f controlexample.exe; exit 1; }

win-snap-check: win-build snapcheck
	@rm -rf $(BIN)/snap && mkdir -p $(BIN)/snap
	$(WINSNAPRUN)
	./$(BIN)/snapcheck -ref $(WINSNAPDIR) -got $(BIN)/snap/got -diff $(BIN)/snap/diff

win-snap-update: win-build snapcheck
	@rm -rf $(BIN)/snap && mkdir -p $(BIN)/snap
	$(WINSNAPRUN)
	./$(BIN)/snapcheck -update -ref $(WINSNAPDIR) -got $(BIN)/snap/got

# Screenshots for docs/ (GOWT_SNAP, docs/screenshots.md): docs/img/<widget>-<os>.png from examples/catalog and
# docs/img/example-<name>-<os>.png from the other examples. macOS opens real windows; the Windows run needs the
# CrossOver bottle; the Linux run needs the stand (LINUX_CTR and LINUX_PORT can be overridden).
docs-shots: ## regenerate the docs screenshots
	tooling/docs-shots.sh macos

# Only docs/img/app-<name>-macos.png of the seven apps; opens a window per app.
docs-shots-apps: ## regenerate the docs app screenshots
	ONLY=apps tooling/docs-shots.sh macos

# The pictures of docs/img come from these two: real Windows 11 and Ubuntu GNOME VMs (tooling/docs-shots-vm.sh), not Wine or Xvfb.
vm-docs-shots-windows:
	tooling/docs-shots-vm.sh windows

vm-docs-shots-linux:
	tooling/docs-shots-vm.sh linux

win-docs-shots:
	GOOS=windows GOARCH=amd64 EXT=.exe RUN="$(WINE) --bottle $(WINBOTTLE)" PATHPFX=Z: tooling/docs-shots.sh windows

linux-docs-shots: linux-vnc
	docker exec $(LINUX_CTR) sh -c 'cd /src && tooling/docs-shots.sh linux'

# Linux GUI stand (Docker + Xvfb + noVNC), see docs/internals.md "Linux stand".
LINUX_IMG = gowt-linux
LINUX_CTR = gowt-linux
LINUX_PORT = 6080

linux-image:
	docker build -t $(LINUX_IMG) tooling/linux

# Idempotent: starts the stand container and prints the noVNC URL.
linux-vnc:
	@docker ps -q -f name=^$(LINUX_CTR)$$ | grep -q . || { docker rm -f $(LINUX_CTR) >/dev/null 2>&1; \
	  docker run -d --name $(LINUX_CTR) -p $(LINUX_PORT):6080 -v $(CURDIR):/src -v gowt-gocache:/gocache -v gowt-gomod:/gomod $(LINUX_IMG) >/dev/null; sleep 2; }
	@echo http://localhost:$(LINUX_PORT)/vnc.html

# Regenerates internal/gtk from the GIR files in the stand (tooling/girgen) and checks the generated
# struct layouts against the C compiler.
gtk-gen: linux-vnc
	docker exec $(LINUX_CTR) sh -c 'cd /src && go run ./tooling/girgen && sh tooling/girgen/verify.sh'

# Regenerates internal/webkit/gen_funcs.go from the WebKitGTK 4.1 GIR files in the stand.
webkit-gen: linux-vnc
	docker exec $(LINUX_CTR) sh -c 'cd /src && go run ./tooling/webkitgen'

test-webview-linux: linux-vnc
	docker exec $(LINUX_CTR) sh -c 'cd /src && GOWT_GUI_TEST=1 go test -count=1 ./webview'

linux-shell: linux-vnc
	docker exec -it $(LINUX_CTR) bash

linux-run: linux-vnc
	docker exec $(LINUX_CTR) sh -c '$(CMD)'

# Translated files keep the original Copyright and licence lines (tooling/licence-check.sh).
licence-check: ## licence and notice checks
	bash tooling/licence-check.sh
