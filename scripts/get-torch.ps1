# Sets up the PyTorch backend on Windows: Python and PyTorch in a private
# virtualenv, plus ComfyUI's engine and ComfyUI-GGUF at pinned commits, all
# under third_party\torch. Crucible runs them headless (no ComfyUI server
# or UI) for manifests with "backend": "torch".
#
#   powershell -ExecutionPolicy Bypass -File scripts\get-torch.ps1
#
# NVIDIA GPUs get PyTorch's CUDA 13.0 build (driver 580 or newer), other
# machines the CPU build. Needs git.
$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$root = Split-Path -Parent $PSScriptRoot
$dir = Join-Path $root "third_party\torch"
$tools = Join-Path $root "third_party\tools"

# Pinned versions. ComfyUI and ComfyUI-GGUF are fetched by commit, which
# fixes their content.
$uvVersion = "0.11.32"
$uvSha256 = "acfde570451cfdb8689fa159a138ee805ba4e241c466432750302c86254b0984"
$torchVersion = "2.14.1"
$comfyRepo = "https://github.com/Comfy-Org/ComfyUI.git"
$comfyCommit = "d9e719ead762b978bab04d22b25b089e5ba03dbb"
$ggufRepo = "https://github.com/city96/ComfyUI-GGUF.git"
$ggufCommit = "6ea2651e7df66d7585f6ffee804b20e92fb38b8a"

# Runs a program, failing only on its exit code: Windows PowerShell treats
# anything a program writes to stderr (git and uv progress) as an error.
function Run {
    $ErrorActionPreference = "Continue"
    $exe, $rest = $args
    & $exe @rest
    if ($LASTEXITCODE -ne 0) { throw "$exe $($rest -join ' ') failed (exit $LASTEXITCODE)" }
}

if (-not (Get-Command git -ErrorAction SilentlyContinue)) { throw "git isn't on PATH; install Git for Windows and run this again" }

# uv installs Python and the packages.
$uvDir = Join-Path $tools "uv-$uvVersion"
$uv = Join-Path $uvDir "uv.exe"
if (-not (Test-Path $uv)) {
    New-Item -ItemType Directory -Force -Path $uvDir | Out-Null
    $zip = Join-Path $tools "uv-$uvVersion.zip"
    Write-Host "downloading uv $uvVersion"
    Invoke-WebRequest -UseBasicParsing -Uri "https://github.com/astral-sh/uv/releases/download/$uvVersion/uv-x86_64-pc-windows-msvc.zip" -OutFile $zip
    $got = (Get-FileHash -Algorithm SHA256 $zip).Hash.ToLower()
    if ($got -ne $uvSha256) { Remove-Item $zip; throw "uv download checksum mismatch ($got)" }
    Expand-Archive -Path $zip -DestinationPath $uvDir -Force
    Remove-Item $zip
}
$env:UV_CACHE_DIR = Join-Path $tools "uv-cache"
$env:UV_PYTHON_INSTALL_DIR = Join-Path $tools "python"

function Get-Commit([string]$Repo, [string]$Commit, [string]$Dest) {
    if ((Test-Path (Join-Path $Dest ".git")) -and ((Run git -C $Dest rev-parse HEAD) -eq $Commit)) { return }
    if (Test-Path $Dest) { Remove-Item -Recurse -Force $Dest }
    New-Item -ItemType Directory -Force -Path $Dest | Out-Null
    Run git -C $Dest init -q
    Run git -C $Dest fetch -q --depth 1 $Repo $Commit
    Run git -C $Dest checkout -q FETCH_HEAD
}
$src = Join-Path $dir "src"
New-Item -ItemType Directory -Force -Path $src | Out-Null
Write-Host "fetching ComfyUI $($comfyCommit.Substring(0,10)) and ComfyUI-GGUF $($ggufCommit.Substring(0,10))"
Get-Commit $comfyRepo $comfyCommit (Join-Path $src "ComfyUI")
Get-Commit $ggufRepo $ggufCommit (Join-Path $src "comfyui_gguf")

$venv = Join-Path $dir "venv"
$python = Join-Path $venv "Scripts\python.exe"
if (-not (Test-Path $python)) {
    Run $uv venv -q --python 3.12 $venv
}
$env:VIRTUAL_ENV = $venv

$index = "https://download.pytorch.org/whl/cpu"
$smi = Get-Command nvidia-smi -ErrorAction SilentlyContinue
if ($smi) {
    # Quoted: unquoted, PowerShell splits csv,noheader into two arguments.
    $driver = "$(Run nvidia-smi "--query-gpu=driver_version" "--format=csv,noheader" | Select-Object -First 1)".Trim()
    if ($driver -match '^(\d+)\.') {
        if ([int]$Matches[1] -lt 580) {
            throw "NVIDIA driver $driver is too old for PyTorch's CUDA 13.0 build (needs 580 or newer); update it and run this again"
        }
        Write-Host "NVIDIA driver $driver"
    } else {
        Write-Warning "couldn't read the NVIDIA driver version ($driver); PyTorch's CUDA 13.0 build needs 580 or newer"
    }
    $index = "https://download.pytorch.org/whl/cu130"
}
Write-Host "installing PyTorch $torchVersion from $index"
Run $uv pip install -q "torch==$torchVersion" torchvision --index-url $index

# ComfyUI's own requirements, without its web frontend packages.
$req = Join-Path $dir "requirements.txt"
Get-Content (Join-Path $src "ComfyUI\requirements.txt") |
    Where-Object { $_ -notmatch '^(comfyui-frontend-package|comfyui-workflow-templates|comfyui-embedded-docs|PyOpenGL|comfy-angle)' } |
    Set-Content $req
Add-Content $req "gguf>=0.13.0"
Write-Host "installing ComfyUI's engine dependencies"
Run $uv pip install -q -r $req

$device = (Run $python -c "import torch; print(torch.cuda.get_device_name(0) if torch.cuda.is_available() else 'cpu')" | Select-Object -Last 1).Trim()
$version = "ComfyUI $($comfyCommit.Substring(0,10)) · PyTorch $torchVersion"
Set-Content -Path (Join-Path $dir "version") -Value $version -Encoding UTF8

# A generated Go file tells the app where the environment is.
$d = $dir -replace '\\', '/'
$w = (Join-Path $root "pyworker") -replace '\\', '/'
Set-Content -Path (Join-Path $root "internal\engine\torchenv\zz_torch_gen.go") -Encoding UTF8 -Value @(
    "// Code generated by scripts/get-torch.ps1; DO NOT EDIT.", "", "package torchenv", "",
    "func init() {", "`tenvDir = `"$d`"", "`tworkerDir = `"$w`"", "`tversion = `"$version`"", "}")
Write-Host "installed the PyTorch backend in $dir (device: $device)"
Write-Host "Rebuild the app (giode run) so it finds it."
