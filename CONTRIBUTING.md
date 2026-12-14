# Contributing to Jujutsu UI

Thank you for your interest in contributing to `jjui`! 

We welcome contributions from the community and appreciate your help in making this project better.

## Getting Started

### Prerequisites

- The Go version declared by `go.mod` or later
- [Jujutsu version control system](https://github.com/jj-vcs/jj) v0.48 or later

### Setting up the Development Environment

1. Fork the repository on GitHub
2. Clone your fork locally:
   ```shell
   git clone https://github.com/YOUR_USERNAME/jjui.git
   cd jjui
   ```
3. Build the project:
   ```shell
   go build ./cmd/jjui
   ```

## Contribution Guidelines

### Bug Fixes

**Bug fix pull requests are always welcome!** If you've found a bug and have a fix for it, feel free to submit a pull request directly. Please include:

- A clear description of the bug you're fixing
- Steps to reproduce the issue (if applicable)
- Your solution and why it fixes the problem

### New Features

For new features, we prefer a discussion-first approach:

1. **Open an issue first** to discuss the feature and potential implementations
2. Wait for feedback from maintainers and the community
3. Implement the agreed-upon design
4. Submit a pull request with the implementation

This process helps ensure that:
- The feature aligns with the project's goals
- We avoid duplicate work
- The implementation follows the project's patterns and conventions

### Pull Request Process

1. Ensure your code builds successfully: `go run ./cmd/jjui`
2. If you changed Go dependencies, run `go mod tidy` and `nix run .#update-vendor-hash`, then include the resulting `go.mod`, `go.sum`, and `nix/vendor-hash` changes.
3. (Optional) Submit your pull request with screenshots (if applicable)

### Code Style and Standards

- Follow standard Go conventions and formatting
- Use `go fmt` to format your code
- Ensure compatibility with the minimum supported `jj` version (v0.48+)

### Code Generation

If you add or modify intent types with `//jjui:bind` annotations in `internal/ui/intents/`, you must regenerate the action catalog:

```shell
go run ./cmd/genactions
```

This produces `catalog_gen.go` and `builtins_gen.go`. A staleness test will fail if generated code is out of sync with annotations.

### Testing

- Test your changes with different scenarios and configurations.
- Run the unit tests with `go test ./...`, and `task check` to run formatting, `go mod tidy`, unit and end-to-end checks together.
- If adding new features, consider adding test cases. UI-level scenarios go in the end-to-end suite; see [`e2e/README.md`](e2e/README.md).

## Development Tips

- The main entry point is in `cmd/jjui/main.go`
- UI components are organized in the `internal/ui/` directory
- jj integration logic is in the `internal/jj/` directory
- Configuration handling is in the `internal/config/` directory
- Default configuration and key bindings are in the `internal/config/default` directory
- Operations (rebase, squash, abandon, etc.) are implemented in the `internal/ui/operations/` directory
- Set `JJUI_DEBUG=1` environment variable for printing debug messages to `debug.log` file

## Contributing Documentation

If you contribute a feature or if you find something that can be documented better, feel free to send a PR against the [`docs`](https://github.com/idursun/jjui/tree/docs) branch. 

The site is built with [starlight](https://starlight.astro.build/), you can run the local server with:

```shell
pnpm install
pnpm run dev
```

## Getting Help

- Check the [documentation website](https://idursun.github.io/jjui) for detailed documentation
- Look at existing issues for similar problems or questions
- Feel free to ask questions in new issues

---

Thank you for contributing to `jjui`! 
