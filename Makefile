.PHONY: build test testacc docs

build:
	go build -o build/terraform-provider-gen0sec .

test:
	go vet ./...
	go test ./...

testacc:
	TF_ACC=1 go test ./internal/provider -v -count=1

# Regenerates docs/ for the Registry (TF=terraform to use Terraform instead
# of OpenTofu for the schema export).
docs:
	scripts/docs.sh
