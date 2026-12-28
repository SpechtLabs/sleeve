---
title: Commands
icon: mdi:console
order: 1
createTime: 2026/10/05 12:00:00
permalink: /reference/commands/
---

Every command takes `--help`, and the [folders](settings.md#folders) as flags or variables.

In a container, `docker compose run --rm sleeve <command>` runs one of them. Stop the service first: two of them can't share a database.

## `sleeve serve`

Runs the web page and works on what arrives. The container starts it.

| Flag | Default | Meaning |
| ---- | ------- | ------- |
| `--listen` | `127.0.0.1:8337`, in the image `0.0.0.0:8337` | Address of the web page |
| `--workers` | Half of the processors | Files to check at the same time |
| `--offline` | | Use remembered answers only and send nothing over the network |

## `sleeve import [folder or file]...`

Copies music and sorts it in. The source is only read. Whatever isn't certain waits in the inbox. An import that was interrupted continues first; without a folder, that's all it does.

```text
$ sleeve import ~/Downloads/some-album
some-album: 14 in the library
```

Takes `--workers` and `--offline` too.

## `sleeve scan`

Reads every file in the library and rebuilds the index from the tags. Run it after you changed files by hand.

## `sleeve version`

Prints version, commit and platform.

## `sleeve completion [shell]`

Prints a completion script for bash, zsh, fish or PowerShell.

## Exit status

| Status | Meaning |
| ------ | ------- |
| 0 | The command succeeded |
| 1 | It failed, after printing why and what to try |
