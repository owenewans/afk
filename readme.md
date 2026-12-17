<div align="center">

<img src="asset/logo.svg" alt="afk logo" width="80">

</div>

## install

requires go 1.27 or newer, and webkit2gtk 4.1 for the gui:

```sh
go tool mage -d build
```

## usage

```sh
./bin/afk
./bin/afk gui
./bin/afk web
./bin/afk acp
./bin/afk -p "fix the failing test"
```

desktop icon and `afk` in PATH: `go tool mage -d build install`

android: [afk.apk](https://github.com/owenewans/afk/releases/latest/download/afk.apk)

see [man](man) for more

## license

[the unlicense](license)
