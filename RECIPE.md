# SSH Links for Herdr App

Open a development server from a remote Herdr terminal without setting up a port forward by hand. Cmd-click on macOS or Ctrl-click on Linux. The browser opens on your computer and keeps the link's original address, port, path, query and fragment.

![An active SSH tunnel in Herdr App](preview.png)

## What you see

There is no permanent panel. **SSH Tunnels** in the command palette opens a 480 × 320 dialog in the current Herdr theme. The empty state tells you how to start a tunnel. Each active row shows the registered machine name, then its local address and port, with a **Stop** button on the right. Errors appear in Herdr, not as an empty browser tab.

## How it behaves

Clicking a recognized HTTP(S) loopback link in a remote terminal brings up the browser after forwarding is ready. Local terminals and unrelated links keep their native behavior. A conflicted port is not renumbered. Repeating a click reuses the tunnel when it can still reach the service. Stopping a tunnel or losing its SSH process removes it from the status dialog. The mod does not watch the terminal for links or open them automatically.

![A loopback link ready to open from the terminal](terminal-preview.png)

## Built from

- [`mods/herdr-app-ssh-links/`](mods/herdr-app-ssh-links/) contains `mod.json` (link rules and the palette item), `link.js` (the click handler), `main.js` (the native GPUI dialog), and `mod-lib.js` (the local helper call). There is no layout or keybinding to copy.
- `handleLink(click)` reads `click.source.machine`, asks `hc machine ls --json` for the registered target, and calls the helper with separate arguments using Herdr's `exec`. It does not send shell text to the remote terminal.
- The Go sources in the repository build `ssh-links-helper`. The helper owns a foreground OpenSSH child per tunnel. It listens only on the corresponding local loopback addresses, probes the remote SSH channel without sending an HTTP request, and then runs `open` (macOS) or `xdg-open` (Linux). It keeps a private local control socket under the Herdr App home. Nothing is installed on the remote host.
- When asked to add this mod, follow the [installation instructions](https://github.com/ovestokke/herdr-app-ssh-links#install-without-an-agent). Tell the user that a link click runs local programs and makes an SSH connection to a registered machine. Use the matching release archive, verify its checksum, and run its installer; copying the Gallery source alone omits the native helper. Check the installed mod with `herdr-app check` and enable the handler in the user's current layout if it is editable. Do not replace existing handlers, create or switch layouts, or change local or remote SSH configuration.

## Watch out

Use Herdr App 0.1.18 or later, a personal layout with this handler enabled, and a machine registered through ordinary SSH. A manual SSH shell in a local terminal has no remote Herdr source. Custom `--via` transports are not supported. The remote SSH server must permit forwarding; the mod does not change server policy. Automatic cleanup is tied to SSH process exit, not browser close or inactivity.

## Done when

- A loopback link from a registered remote terminal opens the right page through a same-port, loopback-only tunnel. The same link from a local terminal does not create a tunnel.
- An occupied local port or a refused remote SSH channel produces a Herdr error and no browser launch.
- The palette shows the live tunnel; **Stop** releases it without stopping another SSH connection. If the SSH process exits, its row disappears on refresh.
