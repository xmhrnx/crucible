# Builds the pinned stable-diffusion.cpp on Windows as one static library
# for cgo: third_party\build\lib\libsdcpp.a. No Python, no installers.
#
#   powershell -ExecutionPolicy Bypass -File scripts\build-sdcpp.ps1 [cpu|vulkan] [-Jobs N]
#
# Default: vulkan when an NVIDIA, AMD or Intel Arc GPU is present (the
# Vulkan SDK is fetched if missing), cpu otherwise.
#
# Go's cgo compiles with MinGW GCC on Windows, so the library is built with
# the same compiler: an MSVC build would not link. When CMake or GCC isn't
# on PATH, portable copies are downloaded into third_party\tools and checked
# against pinned SHA-256 sums. The script writes third_party\build\env.ps1;
# dot-source it in each new shell before go build or giode run.
param([string]$Backend = "", [int]$Jobs = 0)

$ErrorActionPreference = "Stop"
# Windows PowerShell's progress bar slows large downloads many times over.
$ProgressPreference = "SilentlyContinue"
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$root = Split-Path -Parent $PSScriptRoot
$src = Join-Path $root "third_party\stable-diffusion.cpp"
$tools = Join-Path $root "third_party\tools"

# The Vulkan SDK installer sets VULKAN_SDK only for shells started after
# it ran, so also read the saved value and look in its default folder.
if (-not $env:VULKAN_SDK) {
    $saved = [Environment]::GetEnvironmentVariable("VULKAN_SDK", "Machine")
    if (-not $saved) { $saved = [Environment]::GetEnvironmentVariable("VULKAN_SDK", "User") }
    if (-not $saved -and (Test-Path "C:\VulkanSDK")) {
        $saved = Get-ChildItem "C:\VulkanSDK" -Directory | Where-Object { Test-Path (Join-Path $_.FullName "Bin\glslc.exe") } |
            Sort-Object Name | Select-Object -Last 1 | ForEach-Object { $_.FullName }
    }
    if ($saved -and (Test-Path (Join-Path $saved "Bin\glslc.exe"))) { $env:VULKAN_SDK = $saved }
}

# A discrete or Arc GPU gets the Vulkan backend; without one, the CPU.
if ($Backend -eq "") {
    $gpus = (Get-CimInstance Win32_VideoController).Name -join "; "
    if ($env:VULKAN_SDK -or $gpus -cmatch "NVIDIA|GeForce|Radeon|AMD|\bArc\b") {
        $Backend = "vulkan"
        Write-Host "GPU found ($gpus): building the vulkan backend (pass cpu to build without it)"
    } else {
        $Backend = "cpu"
    }
}
# GCC's precompiled header for sd.cpp is huge and every parallel compiler
# loads it: with it on, a many-core machine runs out of memory.
$flags = @("-DSD_BUILD_EXAMPLES=OFF", "-DSD_WEBP=OFF", "-DSD_WEBM=OFF", "-DSD_BUILD_SHARED_LIBS=OFF", "-DSD_BUILD_PCH=OFF",
    "-DCMAKE_BUILD_TYPE=Release", "-DGGML_NATIVE=ON", "-DCMAKE_POSITION_INDEPENDENT_CODE=ON")
switch ($Backend) {
    "cpu" { }
    "vulkan" { $flags += "-DSD_VULKAN=ON" }
    "cuda" { throw "CUDA isn't available here: nvcc only works with MSVC on Windows, and Go's cgo links with MinGW GCC. Use vulkan for the GPU." }
    default { throw "unknown backend '$Backend' (cpu, vulkan)" }
}

if (-not (Test-Path (Join-Path $src "ggml\CMakeLists.txt"))) {
    git -C $root submodule update --init --recursive third_party/stable-diffusion.cpp
    if ($LASTEXITCODE -ne 0) { throw "git submodule update failed" }
}

function Get-Portable([string]$Name, [string]$Url, [string]$Sha256) {
    $dir = Join-Path $tools $Name
    if (Test-Path $dir) { return $dir }
    New-Item -ItemType Directory -Force -Path $tools | Out-Null
    $zip = Join-Path $tools "$Name.zip"
    Write-Host "downloading $Name into third_party\tools"
    Invoke-WebRequest -UseBasicParsing -Uri $Url -OutFile $zip
    $got = (Get-FileHash -Algorithm SHA256 $zip).Hash.ToLower()
    if ($got -ne $Sha256) {
        Remove-Item $zip
        throw "$Name download checksum mismatch ($got)"
    }
    $tmp = Join-Path $tools "$Name.tmp"
    if (Test-Path $tmp) { Remove-Item -Recurse -Force $tmp }
    Expand-Archive -Path $zip -DestinationPath $tmp
    Remove-Item $zip
    Move-Item $tmp $dir
    return $dir
}

# The Vulkan SDK (headers, import library and the glslc shader compiler)
# only ships as an installer. Run a pinned, checksummed copy unattended
# into third_party\tools; Windows may ask for permission once.
function Get-VulkanSDK {
    $v = "1.4.363.1"
    $dir = Join-Path $tools "VulkanSDK-$v"
    if (-not (Test-Path (Join-Path $dir "Bin\glslc.exe"))) {
        New-Item -ItemType Directory -Force -Path $tools | Out-Null
        $exe = Join-Path $tools "vulkansdk-$v.exe"
        Write-Host "downloading the Vulkan SDK $v (300 MB) into third_party\tools"
        Invoke-WebRequest -UseBasicParsing -Uri "https://sdk.lunarg.com/sdk/download/$v/windows/vulkansdk-windows-X64-$v.exe" -OutFile $exe
        $got = (Get-FileHash -Algorithm SHA256 $exe).Hash.ToLower()
        if ($got -ne "c02932bd9a968b22d404536108adaacac908c081cd6b0113f5bfefc523dd0a6a") {
            Remove-Item $exe
            throw "Vulkan SDK download checksum mismatch ($got)"
        }
        Write-Host "installing the Vulkan SDK into $dir"
        $p = Start-Process -FilePath $exe -Wait -PassThru -ArgumentList @(
            "--root", "`"$dir`"", "--accept-licenses", "--default-answer", "--confirm-command", "install")
        Remove-Item $exe
        if ($p.ExitCode -ne 0 -or -not (Test-Path (Join-Path $dir "Bin\glslc.exe"))) {
            throw "Vulkan SDK install failed (exit $($p.ExitCode)); install it from https://vulkan.lunarg.com and run this again"
        }
    }
    return $dir
}
if ($Backend -eq "vulkan") {
    if (-not $env:VULKAN_SDK) { $env:VULKAN_SDK = Get-VulkanSDK }
    if (-not (Test-Path (Join-Path $env:VULKAN_SDK "Bin\glslc.exe"))) {
        throw "the Vulkan SDK at $env:VULKAN_SDK has no Bin\glslc.exe; reinstall it from https://vulkan.lunarg.com"
    }
    # ggml's Vulkan backend also needs the SDK's SPIRV-Headers package.
    $spirv = Join-Path $env:VULKAN_SDK "Lib\cmake\SPIRV-Headers"
    if (Test-Path $spirv) { $flags += "-DSPIRV-Headers_DIR=$spirv" }
    Write-Host "using the Vulkan SDK at $env:VULKAN_SDK"
}

$paths = @()
if (-not (Get-Command cmake -ErrorAction SilentlyContinue)) {
    $v = "3.31.6"
    $dir = Get-Portable "cmake-$v" "https://github.com/Kitware/CMake/releases/download/v$v/cmake-$v-windows-x86_64.zip" `
        "d163cd3ab4959b0a53fa8988f2ddbd2e6c501658201e6a154386bad9dbe4f836"
    $paths += Join-Path $dir "cmake-$v-windows-x86_64\bin"
}
if (-not (Get-Command gcc -ErrorAction SilentlyContinue)) {
    $dir = Get-Portable "winlibs-gcc-14.2.0" `
        "https://github.com/brechtsanders/winlibs_mingw/releases/download/14.2.0posix-12.0.0-ucrt-r3/winlibs-x86_64-posix-seh-gcc-14.2.0-mingw-w64ucrt-12.0.0-r3.zip" `
        "88868d745b807f083a117ff69348d8bc021ad7389aa503379dbed1866efcaeb9"
    $paths += Join-Path $dir "mingw64\bin"
}
if ($paths.Count -gt 0) { $env:Path = ($paths -join ";") + ";" + $env:Path }
$env:CC = "gcc"
$env:CXX = "g++"

if (Get-Command ninja -ErrorAction SilentlyContinue) { $generator = "Ninja" } else { $generator = "MinGW Makefiles" }
$build = Join-Path $root "third_party\build\$Backend"
cmake -S $src -B $build -G $generator @flags
if ($LASTEXITCODE -ne 0) { throw "cmake configure failed" }
# One compiler per CPU thread runs out of memory on sd.cpp's large C++
# files: allow one per ~3 GB of RAM, at most one per thread.
if ($Jobs -le 0) {
    $ramGB = [math]::Floor((Get-CimInstance Win32_ComputerSystem).TotalPhysicalMemory / 1GB)
    $Jobs = [math]::Max(1, [math]::Min([int]$env:NUMBER_OF_PROCESSORS, [math]::Floor($ramGB / 3)))
}
Write-Host "building with $Jobs parallel jobs (override with -Jobs N)"
cmake --build $build --config Release -j $Jobs
if ($LASTEXITCODE -ne 0) { throw "build failed" }

# Merge every static library into one archive so Go links a single -lsdcpp.
$out = Join-Path $root "third_party\build\lib"
New-Item -ItemType Directory -Force -Path $out | Out-Null
$lib = Join-Path $out "libsdcpp.a"
if (Test-Path $lib) { Remove-Item $lib }
$libs = Get-ChildItem -Path $build -Recurse -Filter *.a | Where-Object { $_.Name -ne "libsdcpp.a" } | Sort-Object FullName
$script = @("CREATE " + ($lib -replace '\\', '/'))
foreach ($l in $libs) { $script += "ADDLIB " + ($l.FullName -replace '\\', '/') }
$script += "SAVE", "END"
$script -join "`n" | ar -M
if ($LASTEXITCODE -ne 0) { throw "ar failed" }
Set-Content -Path (Join-Path $out "backend") -Value $Backend
git -C $src rev-parse --short=12 HEAD | Set-Content -Path (Join-Path $out "commit")

# The link flags for this backend go into a generated Go file, so go build
# and giode build link it without build tags or environment variables.
$gen = @("// Code generated by scripts/build-sdcpp.ps1; DO NOT EDIT.", "", "package sdcpp", "")
if ($Backend -eq "vulkan") {
    # The import library sits next to libsdcpp.a, which cgo already links
    # from, so a space in the SDK's path can't break the link line.
    Copy-Item (Join-Path $env:VULKAN_SDK "Lib\vulkan-1.lib") (Join-Path $out "vulkan-1.lib") -Force
    $gen += "// #cgo LDFLAGS: -lvulkan-1"
    $gen += 'import "C"'
    $gen += ""
}
$gen += "func init() { builtBackend = `"$Backend`" }"
Set-Content -Path (Join-Path $root "internal\engine\sdcpp\zz_backend_gen.go") -Value $gen

# env.ps1 puts the same compiler in front of Go.
$envFile = Join-Path $root "third_party\build\env.ps1"
$lines = @("`$env:CGO_ENABLED = '1'", "`$env:CC = 'gcc'", "`$env:CXX = 'g++'")
if ($paths.Count -gt 0) { $lines += "`$env:Path = '" + ($paths -join ";") + ";' + `$env:Path" }
Set-Content -Path $envFile -Value $lines

Write-Host "built $lib ($Backend) from $($libs.Count) libraries"
if ($Backend -eq "cpu") { Write-Host "NOTE: this is the CPU-only build; pass vulkan to use the GPU" }
Write-Host "In each new PowerShell window, before go build or giode run:"
Write-Host "  . .\third_party\build\env.ps1"
