# SSH Links for Herdr App

Cmd-click (macOS) or Ctrl-click (Linux) a loopback HTTP(S) link in a **remote Herdr App terminal** to open it in your local browser. A URL like `http://localhost:3000/docs?tab=api#examples` keeps its port, path, query and fragment. Local terminals and ordinary web links behave as before. Just printing a link does not start a tunnel.

## Install with your agent

Paste this into an agent running on the computer where you use Herdr App:

```text
Read my Herdr App guide and install SSH Links from https://github.com/ovestokke/herdr-app-ssh-links#install-without-an-agent. Use the matching release archive and verify it against SHA256SUMS. Enable the handler in my current layout if it is editable, preserving everything else. Do not create or switch layouts, overwrite existing mods, or change SSH settings. Run herdr-app check on the installed mod.
```

The Gallery's **Tell your agent** prompt uses the same setup. The agent installs the prebuilt helper; there is no separate build step or machine list. If there isn't a release yet, you can [build a local archive](#build-and-test-from-a-checkout).

## Install without an agent

Requires Herdr App 0.1.18 or later, OpenSSH and a desktop browser. On Linux, install `xdg-open` if your desktop does not provide it. The release includes the native helper; users do not need Go or Python.

1. Download the `.tar.gz` for your OS and CPU and `SHA256SUMS` from the same [GitHub release](https://github.com/ovestokke/herdr-app-ssh-links/releases). Archives are available for macOS and Linux on ARM64 and x86-64. Verify the archive against its SHA-256 entry before extracting it.
2. Extract the archive, open a terminal in the extracted folder, and run `./install.sh`. It copies the mod into your Herdr App home, without `sudo` or overwriting an existing mod.
3. Stay in your current layout. On a personal layout, Herdr normally enables the handler the first time it sees the mod. If it doesn't, add `"herdr-app-ssh-links"` to the current layout's root `link_handlers` array without changing the rest of the file. No restart, new layout, or switch is needed for a personal layout. Herdr App 0.1.18 does not let mods add link handlers to its built-in layouts. If you are on one of those, the mod can be installed but its link handler cannot be enabled there on that version. The installer does not create or edit layouts.

Open the command palette with Cmd+Shift+P (macOS) or Ctrl+Shift+P (Linux) and search for **SSH Tunnels** to see active tunnels. **Stop** frees a port early; repeat clicks normally reuse an active tunnel. An SSH process that exits is removed automatically. Closing the browser or stopping the remote web server does not stop an otherwise healthy SSH tunnel.

The mod uses SSH targets already registered in Herdr Core and passes them to OpenSSH with your existing SSH configuration. No extra machine list or SSH edits are needed on a server that permits forwarding. A manual `ssh` inside a local terminal, and Herdr machines registered with a custom `--via` transport, are not handled. The mod runs `hc`, the bundled Go helper, `ssh`, and your system browser opener. It checks the SSH channel before opening the browser and never changes SSH policy.

## If the SSH server refuses forwarding

A working remote terminal does not mean SSH port forwarding is allowed. If Herdr reports `SSH channel refused`, or OpenSSH says `administratively prohibited`, check the remote SSH server's policy. `AllowTcpForwarding no`, `DisableForwarding yes`, or authorized-key restrictions can block a tunnel even when the web service works on the remote machine.

If the server administrator approves an exception, allow local forwarding for the account Herdr already uses. Restrict the destination addresses, not the ports, so development servers can use any port without a configuration change:

```sshconfig
Match User devuser
    AllowTcpForwarding local
    PermitOpen 127.0.0.1:* localhost:* [::1]:*
```

Replace `devuser` with your existing SSH username. This leaves the global SSH policy unchanged. It permits any TCP port on the listed destinations, including non-HTTP services. OpenSSH matches addresses literally: another loopback address such as `127.0.0.2` is not covered by `127.0.0.1:*`. This example does not override `DisableForwarding yes` or an authorized key that forbids forwarding. Validate with `sshd -t` and check the effective server settings for your account before reloading SSH.

## Build and test from a checkout

With Go 1.22 or later, run `./scripts/package.sh` to build the four release archives and `SHA256SUMS` in `dist/`. You can install from one of these archives even before a release is published.

```sh
go test ./...
node --test tests/link.test.mjs
herdr-app check mods/herdr-app-ssh-links
```

For a clean install test, run the archive's installer with `HERDR_APP_HOME` set to a new absolute directory. Launch Herdr with that same app home and an isolated Herdr Core session (`HC_SESSION` and `XDG_STATE_HOME`) to avoid sharing terminal state with your regular window. Use short paths and a short session name on macOS so the core's Unix socket fits. If you're launching from a Herdr terminal, unset `HC_SCOPE`, `HC_TERMINAL_SOCKET`, and `HC_TERMINAL_ID` for the test session.

Test from a personal layout. Confirm a local click does not start a tunnel, a remote click on an allowed port opens the page, and an occupied port or a denied forward leaves the browser closed. The isolated core needs its own machine registration before testing a remote link.

## Herdr App Gallery

The Gallery entry uses [`RECIPE.md`](RECIPE.md), `preview.png`, and [`mods/herdr-app-ssh-links/`](mods/herdr-app-ssh-links/). The Gallery provides the prompt; GitHub release archives provide the native helper. After testing, publish the archives and `SHA256SUMS` as release assets and add the `herdr-mod` topic to the public repository. The `herdr-plugin` topic is for Herdr TUI.

## License

[MIT](LICENSE)
