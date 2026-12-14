#!/bin/sh
set -eu

# Run from the backend directory in Railpack's build step.
export CGO_ENABLED=0
go build -tags timetzdata -o ./api ./cmd/api
GOBIN="$PWD" go install -tags postgres github.com/golang-migrate/migrate/v4/cmd/migrate@v4.18.3
