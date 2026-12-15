# Security Policy

## Supported versions

Only the latest release of dot! gets security fixes. The app tells you when
a new version is out, so please update before reporting.

| Version          | Supported          |
| ---------------- | ------------------ |
| Latest (0.17.x)  | :white_check_mark: |
| Older            | :x:                |

## What's in scope

- The dot! app (macOS, Windows, Linux, Android)
- The backend (`web-server/`): Google sign-in, Analytics sync, leaderboard
- Live rooms: room codes, the connection setup, and the direct WebRTC link

Notebooks never leave your computer except directly to people in a live
room, so reports about notebook content reaching anywhere else are
especially welcome.

## Reporting a vulnerability

Please **don't open a public issue**. Report it privately instead:
**Security → Report a vulnerability** on this repository.

Include what you found, how to reproduce it, and what an attacker could do.
You'll get a reply within 7 days. If it's confirmed, a fix ships in the next
release and you're credited in the release notes (unless you'd rather not
be).
