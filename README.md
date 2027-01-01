# gomu

`gomu` is a terminal client for MUCK, MUSH, MUD, and other MU* servers. It provides a full-screen interface built with Bubble Tea, with TLS connections, saved worlds and characters, command history, and scrollback.

## Requirements

- Go 1.27 or newer

## Build and run

```sh
go build -o gomu .
./gomu
```

You can also run it without building a separate binary:

```sh
go run .
```

Run `./gomu --help` for the complete command-line reference.

## Connect to a server

Start without arguments and connect interactively:

```text
/connect mud.example.org:4000
```

Or provide the connection on the command line:

```sh
./gomu --host mud.example.org:4000
./gomu --host mush.example.org:4201 --ssl
```

Hosts use `domain:port` syntax. For IPv6 addresses, enclose the address in brackets, such as `[2001:db8::1]:4000`.

Use `--world-name` to set the display name and `--timeout` to change the default 15-second connection timeout.

## Configuration file

Load one or more worlds from a JSON file:

```sh
./gomu --config worlds.json
./gomu --config worlds.json --world "My MUD"
./gomu --config worlds.json --world "My MUD" --name Ada
```

Example `worlds.json`:

```json
{
  "worlds": [
    {
      "name": "My MUD",
      "host": "mud.example.org:4000",
      "characters": [
        { "name": "Ada", "password": "secret" },
        { "name": "Grace", "password": "another-secret" }
      ]
    },
    {
      "name": "Secure MUSH",
      "host": "mush.example.org:4201",
      "ssl": true
    }
  ]
}
```

A single world can instead be placed directly at the top level:

```json
{
  "name": "My MUD",
  "host": "mud.example.org:4000",
  "characters": [
    { "name": "Ada", "password": "secret" }
  ]
}
```

Use `--name` to select a character from the chosen world. After connecting, gomu sends `connect NAME PASSWORD` as one line. Without `--name`, no login is sent.

Configuration files store passwords in plain text; keep local credential-bearing files private.

## Interactive use

Text is sent to the connected server when you press Enter. Prefix text with `//` to send a leading slash.

| Command | Action |
| --- | --- |
| `/connect HOST [--ssl]` | Connect to a server using `domain:port` |
| `/disconnect` | Close the current connection |
| `/reconnect` | Reconnect to the selected world |
| `/world [NAME]` | List or select configured worlds |
| `/clear` | Clear scrollback |
| `/help` | Show interactive help |
| `/quit` | Exit gomu |

| Key | Action |
| --- | --- |
| Up / Down | Browse command history |
| PgUp / PgDown or mouse wheel | Scroll output |
| Ctrl+L | Clear scrollback |
| F1 | Show help |
| Ctrl+C | Quit |
