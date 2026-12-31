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
- `commands.check`: Optional, repeatable status command. Exit `0` means running, nonzero means stopped. qtray leaves an already-running task alone. During startup and shutdown it checks immediately and retries for up to ten seconds, not continuously. An unconfirmed startup does not kill the process.
- `commands.start`: Starts a task or launcher. With `check`, startup success requires a positive check. Without it, qtray reports command launch and completion, not service readiness. Exit `0` is normal and does not imply a detached task has stopped.
- `commands.stop`: Optional shutdown command for a task started by this instance. Configure it for launchers that exit while their task continues. qtray can directly terminate only the original child. With `check`, shutdown success requires a stopped status.
- `menus.open`: The open menu is registered only when `target` is non-empty, preventing an empty menu item.

`check` and `stop` each have a ten-second command timeout. Command arguments support environment variable expansion.
