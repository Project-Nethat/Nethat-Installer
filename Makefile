APP := readwire-installer
DIST := dist

.PHONY: all clean dist

all:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o $(APP) .

dist:
	rm -rf $(DIST) && mkdir -p $(DIST)
	CGO_ENABLED=0 GOOS=linux   GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o $(DIST)/$(APP)-linux-amd64 .
	CGO_ENABLED=0 GOOS=linux   GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o $(DIST)/$(APP)-linux-arm64 .
	CGO_ENABLED=0 GOOS=linux   GOARCH=386   go build -trimpath -ldflags="-s -w" -o $(DIST)/$(APP)-linux-386 .
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o $(DIST)/$(APP)-windows-amd64.exe .
	CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o $(DIST)/$(APP)-windows-arm64.exe .
	CGO_ENABLED=0 GOOS=darwin  GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o $(DIST)/$(APP)-darwin-amd64 .
	CGO_ENABLED=0 GOOS=darwin  GOARCH=arm64 go build -trimpath -ldflags="-s -w" -o $(DIST)/$(APP)-darwin-arm64 .
	cd $(DIST) && sha256sum $(APP)-* > SHA256SUMS

clean:
	rm -rf $(APP) $(DIST)
