# Run from the repository root. These are desired-behavior assertions outside the normal gate.
$ErrorActionPreference = 'Stop'
$mapping = @{}
$packages = foreach ($package in 'app','server','store','collector','biliapi','downloader') {
    $root = Resolve-Path -LiteralPath "internal/$package"
    $previous = "docs/reviews/evidence/2026-11-15/${package}_review.go.txt"
    # Three prior probes now run directly from the maintained packages.
    $promoted = @{server='library_revision_test.go';store='embedding_provenance_test.go';biliapi='buvid_retry_test.go'}
    $installed = $promoted.ContainsKey($package) -and (Test-Path -LiteralPath (Join-Path $root $promoted[$package]))
    if (!$installed -and (Test-Path -LiteralPath $previous)) {
        $mapping[(Join-Path $root 'previous_review_test.go')] = (Resolve-Path $previous).Path
    }
    $file = Join-Path $PSScriptRoot "$package.go.txt"
    if (Test-Path -LiteralPath $file) {
        $mapping[(Join-Path $root 'feature_review_test.go')] = $file
    }
    "./internal/$package"
}
$overlay = New-TemporaryFile
try {
    @{Replace=$mapping} | ConvertTo-Json | Set-Content -LiteralPath $overlay.FullName -Encoding utf8
    go test -mod=readonly -overlay $overlay.FullName -count=1 -v -run '^Test(FeatureReview|IndependentReview)' @packages
    $result = $LASTEXITCODE
} finally {
    Remove-Item -LiteralPath $overlay.FullName
}
exit $result
