param(
    [ValidateSet('install', 'init', 'migrate', 'preview', 'run', 'fmt', 'check', 'test', 'integration', 'build')]
    [string]$Task = 'check'
)
$ErrorActionPreference = 'Stop'
Push-Location (Split-Path $PSScriptRoot -Parent)
try {
    switch ($Task) {
        'install' { go mod download }
        'init' { python -X utf8 scripts/init-local.py }
        'migrate' { go run ./cmd/dateme -migrate }
        'preview' { go run ./cmd/dateme -preview }
        'run' { go run ./cmd/dateme }
        'fmt' { go fmt ./... }
        'check' {
            $files = @(git ls-files --cached --others --exclude-standard -- '*.go')
            if ($LASTEXITCODE -ne 0) { throw 'Cannot enumerate Go files' }
            $unformatted = @(gofmt -l $files)
            if ($LASTEXITCODE -ne 0) { throw 'gofmt failed' }
            if ($unformatted.Count -gt 0) { throw "Run go fmt ./...: $unformatted" }
            go vet ./...
            if ($LASTEXITCODE -ne 0) { throw 'go vet failed' }
            go test ./...
        }
        'test' { go test ./... }
        'integration' {
            $previous = $env:DATEME_MYSQL_TEST
            try {
                $env:DATEME_MYSQL_TEST = '1'
                go test ./internal/database ./internal/service -run 'Test(MySQLIntegration|ApplicationMySQLIntegration)' -count=1 -v
            } finally { $env:DATEME_MYSQL_TEST = $previous }
        }
        'build' {
            New-Item -ItemType Directory -Force -Path bin | Out-Null
            go build -trimpath -o bin/dateme.exe ./cmd/dateme
        }
    }
    if ($LASTEXITCODE -ne 0) { throw "Task failed: $Task" }
} finally { Pop-Location }
