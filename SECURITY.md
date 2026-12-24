# Security

Mercury holds the way into people's servers, so security problems matter a lot.

## Reporting a problem

Please **don't open a public issue** for a security problem. Instead, use GitHub's private
reporting: the **Security** tab of this repository › **Report a vulnerability**. Say what you
found, how to make it happen, and which version (at the bottom of Mercury's settings).

You'll get an answer as soon as possible. This is a small volunteer project, so please allow a few
days. Once a fix is released, you're welcome to write about what you found, and you'll be thanked in
the release notes unless you'd rather not be.

## Supported versions

Only the newest release gets fixes. Mercury tells you when there's a new one.

## How Mercury protects things

- **Passwords** are only saved if you tick "Remember it on this PC". They're then encrypted by
  Windows (DPAPI) for your Windows account, so another account or another PC can't read them.
- **Key files** stay where they are. Mercury only remembers where to find them.
- **The server's fingerprint** is shown the first time and remembered. If it changes, Mercury stops
  and warns you.
- **The window** is a page served by Mercury itself. It answers only on this computer (127.0.0.1),
  and only to its own window, which gets in with a ticket that works once. Other web pages are
  refused.
- **Updates** come from this project's releases. Mercury only installs a program whose signature and
  checksum match the key built into it, and goes back to the old version if the new one doesn't start.
- **Nothing else is sent anywhere.** Mercury has no accounts and collects nothing.
