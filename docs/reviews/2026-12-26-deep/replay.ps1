# Run from the repository root. These opt-in assertions check desired behavior.
param([ValidateRange(1,3)][int]$Round=1, [switch]$Race, [ValidateRange(1,20)][int]$Repeat=1)
$ErrorActionPreference='Stop'
$map=@{}
[string[]]$packages=foreach ($file in Get-ChildItem -LiteralPath $PSScriptRoot -Filter "r$Round-*.go.txt") {
    $package=$file.Name -replace '^r\d+-|\.go\.txt$',''
    $relative=if ($package -eq "cli") { "cmd/bili-saver" } else { "internal/$package" }
    $dir=(Resolve-Path -LiteralPath $relative).Path
    $map[(Join-Path $dir "deep_review_r${Round}_test.go")]=$file.FullName
    "./$relative"
}
if (!$packages) { throw "No tests for round $Round" }
$overlay=New-TemporaryFile
try {
    @{Replace=$map} | ConvertTo-Json | Set-Content -LiteralPath $overlay.FullName -Encoding utf8
    $flags=@('-mod=readonly','-overlay',$overlay.FullName,"-count=$Repeat",'-timeout','5m','-v','-run',"^TestDeepR$Round")
    if ($Race) { $flags+='-race' }
    go test @flags @packages
    $code=$LASTEXITCODE
} finally {
    Remove-Item -LiteralPath $overlay.FullName
}
exit $code
