# Security policy

Report a vulnerability privately by email to gitstuff@infrarium.dev. A public
issue or a pull request is the wrong place to report one — either puts the
report in the open before there is a fix. A report sent to that address is
acknowledged.

## What counts as a security issue

try-go prints a shell snippet and the calling wrapper `eval`s it. Anything
that makes the snippet do something other than what it says is a security
bug. In practice that means:

- command construction and quoting — a directory name that is not quoted or
  escaped correctly, so it can inject into the emitted command;
- the delete path, which stages entries and removes them with `rm -rf --`. A
  bug that removes something outside the tries bucket, or that builds an `rm`
  argument out of an untrusted name, is a security bug;
- the generated shell wrapper (`try-go init`) for bash, zsh and fish.

## What is not a security issue

- Ordinary bugs. Wrong output, a broken selector, a flag parsed the wrong
  way — those are just issues.
- A problem caused by pasting the snippet somewhere it does not belong.
- Anything that already requires the user to have given up their own machine.

## Bounty and timelines

There is no bug bounty. There is no formal SLA and no guaranteed fix window.
