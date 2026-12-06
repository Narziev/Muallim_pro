VERSION ?= dev

.PHONY: deps run vet linux windows android clean

deps:
	go mod tidy

run:
	go run .

vet:
	go vet -tags ci ./...

linux:
	GOOS=linux GOARCH=amd64 go build -ldflags "-s -w" -o release/muallim-pro .

windows:
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -ldflags "-s -w" -o release/muallim-pro.exe .

android:
	fyne package -os android -appID com.muallim.pro -name muallim-pro -icon Icon.png

clean:
	rm -rf release
