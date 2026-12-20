# Web Page and Web Terminal (AXiS/3K)

The telnet port does more than telnet. When a browser opens it, AXiS/3K
answers with a small public web page: an 80-column ANSI screen showing who
is online and how to call in. On the live AXiS/JMSCNC board that is
[http://axis3k.hopto.org:2322/](http://axis3k.hopto.org:2322/), the same
address and port callers telnet to (`axis3k.hopto.org:2322`).

A telnet client on the same port still gets the BBS. The board tells the two
apart by what the connection sends first; a connection that sends nothing is
treated as a telnet caller after a short wait.

## What the page shows

- **Who's online:** logged-in callers only. The page never shows caller
  addresses, invisible callers, or connections that have not logged in yet.
- **How to call in:** the telnet address and port. SSH is not advertised on
  the public page.
- **A logo:** one of the AXiS/3K logos, picked at random.
- **A visitor counter:** the total is kept in
  `data/webstatus/visitors.txt`. Repeat loads from the same address within
  30 minutes, such as the page's own refresh, are not counted again.
- **Tabs:** the status page, a weather tab (`/weather`) when a
  [WEATHER login step](reference/menu-commands.md#login-sequence-steps) gives
  the board a place, and **LOG IN** (`/login`), the web terminal.

## The web terminal

The **LOG IN** tab is a browser terminal (xterm.js) that calls the board
over the telnet port, so a visitor can log in without a telnet client. Each
web caller runs through the normal telnet session and takes a node like any
other caller. To turn the tab off, set `webTerminalOff` to `true` in
`config.json`.

## Settings

| Key | Default | Meaning |
|-----|---------|---------|
| `telnetEnabled` | `true` in the shipped config | The telnet port, which also serves the web page. A `config.json` without the key leaves telnet off |
| `telnetPort` | `2323` shipped; `2322` on the live board | Port for telnet, the web page and the web terminal |
| `publicHost` | empty | The name callers dial, shown on the web page, for example `axis3k.hopto.org`. Empty shows the address the browser used |
| `webTerminalOff` | `false` | `true` removes the LOG IN tab |
| `tlsCertFile`, `tlsKeyFile` | empty | PEM certificate and key. Set both and the telnet port also answers TLS: `https://` for the web page, an encrypted web terminal (`wss://`), and telnet over TLS. Plain telnet and `http://` keep working on the same port |

~~~json
"telnetEnabled": true,
"telnetPort": 2322,
"publicHost": "axis3k.hopto.org"
~~~

Relative certificate paths are from the board folder. The files are checked
every minute, so a renewed certificate is used without a restart. A pair
that fails to load at startup leaves the port plain and logs why.

If your public address changes, the built-in
[No-IP updater](networking/dynamic-dns.md) keeps `axis3k.hopto.org` and any
other hostnames pointed at the board.

See also [Telnet Server](networking/telnet.md) and
[Configuration](configuration/configuration.md#configjson).
