# Security

go-nameplate reads a description of a program and finds the files of a release. A way to make it read,
write or name something outside what the caller named is a security problem, and we want to hear about it.

## Reporting a vulnerability

Please report it privately, through GitHub's private vulnerability reporting: open the
repository's **Security** tab and choose **Report a vulnerability**, or go straight to
<https://github.com/birdtable/go-nameplate/security/advisories/new>.

Please don't open a public issue or pull request for a vulnerability.

A helpful report says:

- the go-nameplate version or commit, the Go version and the system;
- what you did, what happened and what you expected;
- what must be true of the system or the caller for it to happen.

We'll answer in the advisory, work on a fix there with you, and credit you when it's published,
if you'd like.

## Supported versions

There is no release yet. From the first one, go-nameplate is at v0, and fixes go into the latest
minor version only.

## What is not a vulnerability

The package's docs say what it does not hold. That is documented, and not a vulnerability on its own.
If you find a way around a bound the docs say *is* held, that is one.
