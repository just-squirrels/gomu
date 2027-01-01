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
  "highlights": [
    {
      "pattern": "^\\[Global\\]",
      "style": { "bold": true },
      "whole_line": true
    }
  ],
  "worlds": [
    {
      "name": "My MUD",
      "host": "mud.example.org:4000",
      "highlights": [
        { "pattern": "(?i)quest", "style": { "foreground": "yellow" } }
      ],
      "characters": [
        {
          "name": "Ada",
          "password": "secret",
          "highlights": [
            { "pattern": "\\bAda\\b", "style": { "bold": true, "foreground": "pink" } }
          ]
        },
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

## Highlights

Highlight rules can be set globally at the top level, on a world, or on a character. Rules are applied in that order. Character rules are active when the character is selected with `--name`.

Each rule contains:

- `pattern`: a Go regular expression matched against visible server text.
- `style`: optional `bold`, `italic`, and `underline` booleans, plus `foreground` and `background` colors. Colors can be names such as `pink`, hex values such as `#ff79c6`, or terminal color numbers.
- `whole_line`: when `true`, style the entire line if the pattern matches. The default is `false`, which styles every matching substring.

Use `/reload` to reload the file and apply its current rules to existing scrollback without reconnecting.

## Interactive use

Text is sent to the connected server when you press Enter. Prefix text with `//` to send a leading slash.

| Command | Action |
| --- | --- |
| `/connect HOST [--ssl]` | Connect to a server using `domain:port` |
| `/disconnect` | Close the current connection |
| `/reconnect` | Reconnect to the selected world |
| `/reload` | Reload the configuration without reconnecting |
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
