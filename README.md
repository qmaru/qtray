# qtray

## Build

```shell
# go install github.com/josephspurrier/goversioninfo/cmd/goversioninfo
.\build.bat
```

## Use Env

`${onedrive}\\Documents`

## Config

The configuration file is `config.json`. qtray currently supports Windows only.

- `title`: Tray title and tooltip.
- `icon`: Optional `.ico` file path. The embedded icon is used when empty.
- `admin`: Whether administrator privileges are required.
- `commands`: Must contain the `check`, `start`, and `stop` command keys. Each command uses `name`, `path`, and `args`, which may be empty.
- `commands.check`: Exit code `0` means the service already exists, so qtray does not run `commands.start`. Any other exit code means the service is unavailable.
- `commands.start`: Process to start when the service is unavailable.
- `commands.stop`: Runs on exit only when the current qtray instance started `commands.start`.
- `menus.open`: The open menu is registered only when `target` is non-empty, preventing an empty menu item.

Command arguments support environment variable expansion.
