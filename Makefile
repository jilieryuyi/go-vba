.PHONY: test vet fmt check

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

check:
	go test ./...
	go vet ./...
