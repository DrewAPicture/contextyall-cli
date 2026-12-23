# cyall profile

List, show, switch, rename and remove profiles. The [Profiles](profiles.md) guide explains how they work.

## ls

List your profiles. The current one is marked with `*`.

<!-- usage profile ls -->

## show

Show the settings a command would use, and where each one comes from. Name a profile to see that one's settings instead.

<!-- usage profile show -->

## use

Make a profile the current one.

<!-- usage profile use -->

## rename

<!-- usage profile rename -->

The saved key moves with the profile. A `.cyall.toml` that names the old profile doesn't change, so update it yourself.

## rm

Remove a profile and its saved key from this machine. This doesn't revoke the key on the server.

<!-- usage profile rm -->

<!-- flags profile rm -->
