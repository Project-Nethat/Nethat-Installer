# Nethat-Installer v1.0

Native, zero-dependency compiled TUI installer & manager for the **NetHat** ecosystem (`Bedrock`, `Bedcode`, `NetWeb`).

## Features

- **Native Static Binaries (`dist/`)**: Pre-built for `linux/amd64`, `linux/arm64`, `linux/386`, `windows/amd64`, `windows/arm64`, `darwin/amd64`, and `darwin/arm64`.
- **Interactive TUI & CLI**: Boxed live progress bars, streaming compiler output, OS/toolchain auto-detection, and non-interactive CLI subcommands.
- **Standalone Setup (`setup`)**: Clones `Bedrock`, `Bedcode`, and `NetWeb`, syncs `drivers/`, compiles `libbedrock.a`, `libbedcode.a`, `libbedpy.a`, `libnethat_server.a`, links `bin/nethat`, and optionally registers `$PATH`.
- **Remote Sync (`sync`)**: Pulls updates across all three repositories, syncs drivers, and rebuilds.
- **`.bedins` Library Manager (`bedins-add`, `bedins-download`)**: Recursively merges nested `.bedins` folders or remote Git/zip libraries while skipping duplicate `bedcode-id`s and protocol names.
- **Clean Uninstaller (`uninstall`)**: Removes `$PATH` entries, symlinks, build artifacts, and optional cache/install directories.

## Usage

```bash
# Interactive TUI
./nethat-installer-linux-amd64

# One-shot install into ~/NetHat and add to $PATH
./nethat-installer-linux-amd64 --dir ~/NetHat setup --path

# Manage .bedins libraries
./nethat-installer-linux-amd64 --dir ~/NetHat bedins-add /path/to/custom_bedins
./nethat-installer-linux-amd64 --dir ~/NetHat bedins-download https://github.com/org/bedins-pack.git
```

## Build Distributables

```bash
make dist
```
