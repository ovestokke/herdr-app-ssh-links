# Herdr App SSH Links

Cmd-click (macOS) or Ctrl-click (Linux) a loopback HTTP(S) link in a remote Herdr App terminal to open it in your local browser. For example, `http://localhost:3000/docs?tab=api#examples` opens through an SSH tunnel to the machine where you clicked it. A link merely appearing in a terminal does nothing.

The mod looks up the SSH target in Herdr Core's machine list. There is no separate machine configuration. Local terminals, ordinary web links, and machines registered with a custom `--via` transport keep Herdr's normal behavior. A manual `ssh` inside a local terminal does not make it a remote Herdr terminal.

The tunnel binds only to loopback and keeps the port in the URL. Before opening the browser, the mod checks that SSH can open a TCP connection to the remote service. If the port is occupied or the SSH check fails, you see an error instead of a browser tab. Repeat clicks reuse the tunnel, but still check the remote connection. When the SSH process exits, it releases the port and disappears from **SSH Tunnels** in the command palette. Use **Stop** there if you need to release a port sooner. Closing the browser or stopping the remote web server does not stop an otherwise healthy SSH tunnel.

## Try from a checkout

You need [Herdr App](https://github.com/herdrdev/herdr-app) 0.1.18, OpenSSH, and a desktop browser. Linux also needs `xdg-open` on Herdr's `PATH`. The mod uses your local SSH configuration, including host aliases and identities, but does not inherit other forwards. The SSH server must already be trusted and accept non-interactive authentication and local forwarding.

Go 1.22 or later is needed to build the helper, not to run it:

```sh
CGO_ENABLED=0 go build -o ssh-links-helper .
herdr-app check .

app_home=${HERDR_APP_HOME:-${XDG_CONFIG_HOME:-$HOME/.config}/herdr-app}
mod_dir="$app_home/mods/herdr-app-ssh-links"
mkdir -p "$mod_dir"
cp mod.json main.js link.js mod-lib.js ssh-links-helper "$mod_dir/"
```

Herdr can add the handler when it first sees the mod in a personal layout. If needed, add `"herdr-app-ssh-links"` to that layout's root `link_handlers` array without removing other entries. Open **SSH Tunnels** in the command palette to see whether a tunnel is active.

## If the SSH server refuses forwarding

A working remote terminal does not mean SSH port forwarding is allowed. If Herdr reports `SSH channel refused`, or OpenSSH says `administratively prohibited`, check the remote SSH server's policy. Settings such as `AllowTcpForwarding no`, `DisableForwarding yes`, or restrictions on the authorized key can block a tunnel even when the web service works on the remote machine.

If your SSH administrator approves an exception, keep the global policy and allow only local forwarding for the intended account and destination. For example, to allow `http://127.0.0.1:3000/` for `devuser`:

```sshconfig
Match User devuser
    AllowTcpForwarding local
    PermitOpen 127.0.0.1:3000
```

`PermitOpen` matches the destination as written: `localhost:3000`, `127.0.0.1:3000`, and `[::1]:3000` are different entries. Add only the addresses and ports you intend to allow. This example does not override `DisableForwarding yes` or an authorized key that forbids forwarding. Validate the configuration with `sshd -t` and check the effective settings for that account before reloading SSH.

## Tests

Run `go test ./...`, `node --test tests/link.test.mjs`, and `herdr-app check .` from the checkout. A desktop smoke test should cover a loopback link from an existing remote service, the same link from a local terminal, a busy port, and automatic removal when the SSH process exits.

## License

[MIT](LICENSE)
