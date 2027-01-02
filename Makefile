GO ?= go
NPM ?= npm
VERSION := $(shell cat VERSION)

.PHONY: setup frontend check build windows mac mac-package packages resources

setup:
	$(NPM) --prefix frontend ci --ignore-scripts
	$(GO) mod download
	cd tools && $(GO) mod download

frontend:
	$(NPM) --prefix frontend run build

check: frontend
	$(NPM) --prefix frontend run check -- --fail-on-warnings
	test -z "$$(gofmt -l *.go internal packaging)"
	$(GO) vet ./...
	$(GO) test ./...
	$(GO) test -race ./internal/...

# The linker flags make the tables of the program read-only before it starts.
build: frontend
	$(GO) build -trimpath -buildmode=pie -tags desktop,production,webkit2_41 -ldflags='-extldflags "-Wl,-z,relro,-z,now"' -o bin/scuro-desktop .

windows: frontend
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 $(GO) build -trimpath -tags desktop,production -ldflags="-H windowsgui" -o bin/scuro-desktop.exe .

# This needs a Mac with Apple silicon and the command line tools of Xcode.
mac: frontend
	MACOSX_DEPLOYMENT_TARGET=14.0 CGO_LDFLAGS="-framework UniformTypeIdentifiers" \
		$(GO) build -trimpath -tags desktop,production -o bin/scuro-desktop .
	sh packaging/mac/bundle.sh

mac-package: mac
	sh packaging/mac/package.sh "$(or $(OUT),bin/release)"

# This needs a clean checkout. OUT must not exist.
packages:
	sh packaging/build.sh "$(or $(OUT),bin/release)"

# Run this after a change of VERSION, icon/icon.ico or icon/winres.json, and
# commit the result. The icon group 3 is the one that Wails gives to the window.
resources:
	$(GO) build -C tools -o ../bin/go-winres github.com/tc-hib/go-winres
	bin/go-winres make --in icon/winres.json --out rsrc --arch amd64 \
		--product-version "$(VERSION)" --file-version "$(VERSION)"
