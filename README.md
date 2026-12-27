[![Build & Test](https://github.com/idursun/jjui/actions/workflows/go.yml/badge.svg)](https://github.com/idursun/jjui/actions/workflows/go.yml)

# Jujutsu UI

`jjui` is a terminal user interface for the [Jujutsu version control system](https://github.com/jj-vcs/jj). It is a convenience layer on top of the `jj` command line: the built-in features of `jjui` get their data from `jj` commands and make their changes by running `jj` commands. When an action runs, `jjui` shows the `jj` command it used and its output.

I have built it according to my own needs and will keep adding new features as I need them. I am open to feature requests and contributions.

> [!IMPORTANT]
> `main` is now **v0.11**, which is not released yet and has breaking changes. The
> latest release is **v0.10.14**, and it no longer matches `main` or this README.
>
> - The package managers and `@latest` install a released version (v0.10.x). The
>   [documentation](https://idursun.github.io/jjui/) also describes the latest release.
> - `@HEAD`, the flake in this repo and building from source install v0.11, which is
>   described in the [v0.11 documentation](https://idursun.github.io/jjui/next/). Expect
>   to update your custom key bindings and Lua scripts.
>
> The main changes in v0.11 are text objects, the remotes line replacing the git menu,
> the removal of the bookmark pane, and changes to the Lua API and key bindings. See
> [Migrating to v0.11](https://idursun.github.io/jjui/next/migrating/v0_11/) for details.

## Overview

### The log
`jjui` shows the output of `jj log`, drawn with your own `jj` templates and colours. It treats the parts of each revision, such as the change id, author, description, bookmarks and tags, as objects you can select, similar to text objects in vim.

![GIF](https://raw.github.com/idursun/jjui/docs-next/public/gifs/v0.11/log.gif)

### Moving around
`jjui` is keyboard centric. `j` / `k` move between revisions and `h` / `l` move between the objects of the selected revision. `i` followed by a letter jumps to an object kind, for example `ib` to a bookmark. You can also click on revisions and objects.

![GIF](https://raw.github.com/idursun/jjui/docs-next/public/gifs/v0.11/pointing.gif)

### Acting on the selection
The available keys depend on what is selected and are listed in the status bar. `space` checks the selected item, so that the next action applies to all checked items.

### Revset
You can change the revset with `L`, with auto-complete and signature help.

![GIF](https://raw.github.com/idursun/jjui/docs-next/public/gifs/v0.11/revset.gif)

`*` adds the selected object to the revset, for example to see only the revisions of an author or a bookmark's branch.

![GIF](https://raw.github.com/idursun/jjui/docs-next/public/gifs/v0.11/focus.gif)

## Features

### Rebase
You can rebase a revision, its branch or its descendants onto, before or after another revision.

![GIF](https://raw.github.com/idursun/jjui/docs-next/public/gifs/v0.11/rebase.gif)

See [Rebase](https://idursun.github.io/jjui/next/revisions/rebase/) for detailed information.

### Squash
You can squash a revision into another by pressing `S`.

![GIF](https://raw.github.com/idursun/jjui/docs-next/public/gifs/v0.11/squash.gif)

### Revision details
The changed files of a revision are listed under it. You can restore, split, squash and diff the selected files.

![GIF](https://raw.github.com/idursun/jjui/docs-next/public/gifs/v0.11/details.gif)

For detailed information, see [Details](https://idursun.github.io/jjui/next/details/) page.

### Bookmarks
You can set, rename, move, track, push and delete bookmarks. `b` shows the revisions with bookmarks, and can be narrowed down to a single remote.

![GIF](https://raw.github.com/idursun/jjui/docs-next/public/gifs/v0.11/bookmarks.gif)

### Remotes
`g` selects the remotes. You can fetch from and push to the selected remote.

![GIF](https://raw.github.com/idursun/jjui/docs-next/public/gifs/v0.11/remotes.gif)

### File view
`ctrl+t` shows a file annotated with the revision and author of each line. You can step back and forth through the history of a line.

![GIF](https://raw.github.com/idursun/jjui/docs-next/public/gifs/v0.11/file_view.gif)

### Review
`C` opens the changes of a revision for review. You can comment on lines and copy the comments to the clipboard.

![GIF](https://raw.github.com/idursun/jjui/docs-next/public/gifs/v0.11/annotation.gif)

### Op log
You can switch to the op log by pressing `o`, and restore or revert operations. For more information, see [Op log](https://idursun.github.io/jjui/next/oplog/) page.

![Op log](https://raw.github.com/idursun/jjui/docs-next/public/images/v0.11/oplog.png)

### Preview
`p` opens the preview of the selected item. For example, the diff of a revision, the branch of a bookmark or the bookmarks of a remote.

For detailed information, see [Preview](https://idursun.github.io/jjui/next/preview/) page.

### Other actions
* Diff with `d`, or between two revisions with `alt+d`
* Describe with `D`, or inline with `enter`
* New revision with `n`, or between two revisions with `alt+n`
* Split with `s`
* Abandon with `a`
* Absorb with `A`
* Edit with `e`
* Duplicate with `y`
* Revert with `R`
* Change parents with `M`
* Set a tag with `T`
* Workspaces with `w`
* Evolog with `v`
* Undo with `u`, redo with `U`
* Run a `jj` command with `:`
* Help with `f1`

### Lua scripting
You can add new actions or override the built-in ones with Lua scripts. See [Lua Scripting](https://idursun.github.io/jjui/next/customization/lua-scripting/) for the API.

## Configuration

See [configuration](https://idursun.github.io/jjui/next/customization/config-toml/) section in the documentation.

## Installation

### Windows

Use [WinGet](https://learn.microsoft.com/windows/package-manager/winget/):

```shell
winget install IbrahimDursun.jjui
```

Use [Scoop](https://scoop.sh/):

```shell
scoop bucket add extras
scoop install jjui
```


### Homebrew

The latest release of `jjui` is available on Homebrew core:

```shell
brew install jjui
```

### Archlinux (maintained by [@TeddyHuang-00](https://github.com/TeddyHuang-00) and [@alerque](https://github.com/alerque))

The built `jjui` binary from latest release is available on the AUR:

```shell
paru -S jjui-bin
# OR
yay -S jjui-bin
```

Or you can choose to build from scratch, also available on the AUR:

```shell
paru -S jjui
# OR
yay -S jjui
```

### Nix

Available in nixpkgs (maintained by [@Adda0](https://github.com/Adda0)):
```shell
nix run nixpkgs#jjui
```

This repo also provides a flake (maintained by [@vic](https://github.com/vic) and [@doprz](https://github.com/doprz)) with [flake-compat](https://github.com/NixOS/flake-compat) and an overlay:
```shell
nix run github:idursun/jjui
```

For development:
```shell
nix develop github:idursun/jjui
```

### From go install

To install the latest released version:

```shell
go install github.com/idursun/jjui/cmd/jjui@latest
```

To install the latest commit from `main`:

```shell
go install github.com/idursun/jjui/cmd/jjui@HEAD
```
To install the latest commit from `main` bypassing the local cache:

```shell
GOPROXY=direct go install github.com/idursun/jjui/cmd/jjui@HEAD
```

### From source

You can build `jjui` from source.

```shell
git clone https://github.com/idursun/jjui.git
cd jjui
go install ./...
```


### From pre-built binaries
You can download pre-built binaries from the [releases](https://github.com/idursun/jjui/releases) page.

## Compatibility

Minimum supported `jj` version is **v0.48**+.

## Contributing

Feel free to submit a pull request.

You can compile `jjui` by running `go build ./cmd/jjui` in the root of the repo.

## License

This project is licensed under the [MIT License](./LICENSE).
